package analyzer

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/types/typeutil"
)

// jsonEncoders are the packages whose Marshal functions follow the rules of encoding/json.
var jsonEncoders = map[string]bool{
	"encoding/json":               true,
	"github.com/goccy/go-json":    true,
	"github.com/json-iterator/go": true,
}

// marshaledType returns the type of the value which the MarshalJSON method of t hands to
// json.Marshal. It returns nil when the code does not tell what the method writes.
func (a *analyzer) marshaledType(t types.Type) types.Type {
	sel := types.NewMethodSet(types.NewPointer(t)).Lookup(nil, "MarshalJSON")
	if sel == nil {
		return nil
	}
	fn, ok := sel.Obj().(*types.Func)
	if !ok || fn.Pkg() == nil || isGenericMethod(fn) {
		return nil
	}
	pkg := a.pkgs[fn.Pkg().Path()]
	if pkg == nil || pkg.TypesInfo == nil {
		return nil
	}
	for _, file := range pkg.Syntax {
		for _, d := range file.Decls {
			if decl, ok := d.(*ast.FuncDecl); ok && decl.Name.Pos() == fn.Pos() && decl.Body != nil {
				return returnedType(pkg.TypesInfo, decl.Body)
			}
		}
	}
	return nil // Method of an embedded interface.
}

func isGenericMethod(fn *types.Func) bool {
	sig, ok := fn.Origin().Type().(*types.Signature)
	return !ok || sig.RecvTypeParams().Len() > 0
}

// marshalReturns gathers what the return statements of a method write.
type marshalReturns struct {
	info     *types.Info
	assigned map[types.Object]types.Type // Variables holding the result of json.Marshal.
	spoiled  map[types.Object]bool       // Variables also assigned something else.
	returned []types.Object
	types    []types.Type
	unclear  bool
}

// returnedType returns the single type encoded by every successful return of the body.
func returnedType(info *types.Info, body *ast.BlockStmt) types.Type {
	r := &marshalReturns{info: info, assigned: map[types.Object]types.Type{}, spoiled: map[types.Object]bool{}}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false // Its returns are not those of the method.
		case *ast.AssignStmt:
			r.assign(n)
		case *ast.ReturnStmt:
			r.collect(n)
		}
		return true
	})

	for _, obj := range r.returned {
		t := r.assigned[obj]
		if t == nil || r.spoiled[obj] {
			return nil
		}
		r.types = append(r.types, t)
	}
	if r.unclear || len(r.types) == 0 {
		return nil
	}
	for _, t := range r.types[1:] {
		if !types.Identical(t, r.types[0]) {
			return nil
		}
	}
	return r.types[0]
}

// assign follows "data, err := json.Marshal(v)".
func (r *marshalReturns) assign(stmt *ast.AssignStmt) {
	id, ok := stmt.Lhs[0].(*ast.Ident)
	if !ok {
		return
	}
	obj := r.info.ObjectOf(id)
	var t types.Type
	if len(stmt.Rhs) == 1 {
		t = r.argument(stmt.Rhs[0])
	}
	if prev := r.assigned[obj]; t == nil || (prev != nil && !types.Identical(prev, t)) {
		r.spoiled[obj] = true
		return
	}
	r.assigned[obj] = t
}

func (r *marshalReturns) collect(stmt *ast.ReturnStmt) {
	switch len(stmt.Results) {
	case 1: // return json.Marshal(v)
		if t := r.argument(stmt.Results[0]); t != nil {
			r.types = append(r.types, t)
			return
		}
	case 2:
		if r.info.Types[stmt.Results[0]].IsNil() {
			return // Failure.
		}
		if id, ok := stmt.Results[0].(*ast.Ident); ok {
			r.returned = append(r.returned, r.info.ObjectOf(id))
			return
		}
	}
	r.unclear = true
}

// argument returns the type of v in "json.Marshal(v)", or nil if expr is not such a call.
func (r *marshalReturns) argument(expr ast.Expr) types.Type {
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		return nil
	}
	fn, ok := typeutil.Callee(r.info, call).(*types.Func)
	if !ok || fn.Pkg() == nil || !jsonEncoders[fn.Pkg().Path()] {
		return nil
	}
	if fn.Name() != "Marshal" && fn.Name() != "MarshalIndent" {
		return nil
	}
	t := r.info.TypeOf(call.Args[0])
	if t == nil || t == types.Typ[types.UntypedNil] {
		return nil
	}
	// A pointer given to json.Marshal by the method itself is not expected to be nil.
	if ptr, ok := t.Underlying().(*types.Pointer); ok {
		t = ptr.Elem()
	}
	return types.Default(t)
}

// isLocal reports whether t is declared inside a function.
func isLocal(t types.Type) bool {
	named, ok := t.(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Pkg() != nil && obj.Parent() != nil && obj.Parent() != obj.Pkg().Scope()
}

// hasPointerReceiver reports whether MarshalJSON is declared on *t itself.
func hasPointerReceiver(t types.Type) bool {
	return types.NewMethodSet(t).Lookup(nil, "MarshalJSON") == nil
}
