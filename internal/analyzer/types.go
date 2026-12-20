package analyzer

import (
	"fmt"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/tools/go/packages"

	"github.com/alex-cos/gogenzod/internal/model"
)

// wellKnown maps types whose JSON form cannot be deduced from their definition.
var wellKnown = map[string]model.Kind{
	"time.Time":                             model.DateTime,
	"time.Duration":                         model.Int,
	"encoding/json.RawMessage":              model.Unknown,
	"encoding/json.Number":                  model.Number,
	"math/big.Int":                          model.Number,
	"github.com/google/uuid.UUID":           model.GUID,
	"github.com/gofrs/uuid.UUID":            model.GUID,
	"github.com/gofrs/uuid/v5.UUID":         model.GUID,
	"github.com/shopspring/decimal.Decimal": model.String,
}

type analyzer struct {
	pkgs     map[string]*packages.Package
	docs     map[string]map[token.Pos]string
	decls    map[string]*model.Decl
	warnings map[string]bool
	inlining map[types.Type]bool // Local types and marshalers being described, to end recursions.
	excluded *typePatterns
	mapped   *mappings

	noValidate bool
}

func newAnalyzer(pkgs map[string]*packages.Package) *analyzer {
	return &analyzer{
		pkgs:     pkgs,
		docs:     map[string]map[token.Pos]string{},
		decls:    map[string]*model.Decl{},
		warnings: map[string]bool{},
		inlining: map[types.Type]bool{},
	}
}

func (a *analyzer) warnf(format string, args ...any) {
	a.warnings[fmt.Sprintf(format, args...)] = true
}

func (a *analyzer) result() *Result {
	res := &Result{}
	for _, d := range a.decls {
		res.Decls = append(res.Decls, d)
	}
	slices.SortFunc(res.Decls, func(x, y *model.Decl) int { return strings.Compare(x.ID, y.ID) })
	for w := range a.warnings {
		res.Warnings = append(res.Warnings, w)
	}
	slices.Sort(res.Warnings)
	return res
}

// typeOf describes the JSON form of t. It returns nil when encoding/json cannot encode t;
// where is used to report it.
func (a *analyzer) typeOf(t types.Type, where string) *model.Type {
	switch t := types.Unalias(t).(type) {
	case *types.Named:
		return a.namedType(t, where)
	case *types.Basic:
		return a.basicType(t, where)
	case *types.Pointer:
		elem := a.typeOf(t.Elem(), where)
		if elem != nil {
			elem.Nullable = true
		}
		return elem
	case *types.Slice:
		if isByte(t.Elem()) {
			return &model.Type{Kind: model.Base64, Nullable: true}
		}
		elem := a.typeOf(t.Elem(), where)
		if elem == nil {
			return nil
		}
		return &model.Type{Kind: model.Array, Elem: elem, Nullable: true}
	case *types.Array:
		elem := a.typeOf(t.Elem(), where)
		if elem == nil {
			return nil
		}
		return &model.Type{Kind: model.Array, Elem: elem, Fixed: true, Len: int(t.Len())}
	case *types.Map:
		return a.mapType(t, where)
	case *types.Interface:
		return &model.Type{Kind: model.Unknown}
	case *types.Struct:
		if custom := a.marshalerType(t, where); custom != nil {
			return custom
		}
		return &model.Type{Kind: model.Object, Fields: a.fields(t, where)}
	default:
		a.warnf("%s: type %s cannot be encoded in JSON, skipped", where, t)
		return nil
	}
}

func (a *analyzer) basicType(t *types.Basic, where string) *model.Type {
	info := t.Info()
	switch {
	case info&types.IsBoolean != 0:
		return &model.Type{Kind: model.Bool}
	case info&types.IsUnsigned != 0:
		return &model.Type{Kind: model.Uint}
	case info&types.IsInteger != 0:
		return &model.Type{Kind: model.Int}
	case info&types.IsFloat != 0:
		return &model.Type{Kind: model.Number}
	case info&types.IsString != 0:
		return &model.Type{Kind: model.String}
	default:
		a.warnf("%s: type %s cannot be encoded in JSON, skipped", where, t)
		return nil
	}
}

func (a *analyzer) mapType(t *types.Map, where string) *model.Type {
	var key *model.Type
	keyType := types.Unalias(t.Key())
	basic, isBasic := keyType.Underlying().(*types.Basic)
	switch {
	case isBasic && basic.Info()&types.IsString != 0:
		// encoding/json uses string keys as they are, whatever their methods.
		key = &model.Type{Kind: model.String}
		if named, ok := keyType.(*types.Named); ok && a.describesKey(named) {
			key = a.typeOf(named, where)
		}
	case isBasic && basic.Info()&types.IsInteger != 0, hasMarshaler(keyType, "MarshalText"):
		key = &model.Type{Kind: model.String}
	default:
		a.warnf("%s: map key %s cannot be encoded in JSON, skipped", where, keyType)
		return nil
	}

	elem := a.typeOf(t.Elem(), where)
	if elem == nil {
		return nil
	}
	return &model.Type{Kind: model.Record, Key: key, Elem: elem, Nullable: true}
}

// describesKey reports whether a string type used as a map key keeps its schema, imposed or not.
// An excluded type is described as unknown, which a key cannot be: it is then z.string().
func (a *analyzer) describesKey(t *types.Named) bool {
	_, excluded := a.excluded.match(t)
	_, mapped := a.mapped.match(t)
	return (mapped || !excluded) && !hasMarshaler(t, "MarshalJSON") && !hasMarshaler(t, "MarshalText")
}

func (a *analyzer) namedType(t *types.Named, where string) *model.Type {
	obj := t.Obj()
	if obj.Pkg() == nil { // Predeclared types such as error and comparable.
		return &model.Type{Kind: model.Unknown}
	}
	_, excluded := a.excluded.match(t)
	if expr, ok := a.mapped.match(t); ok {
		return a.mappedRef(t, expr)
	}
	if excluded {
		return &model.Type{Kind: model.Unknown}
	}
	if kind, ok := wellKnown[obj.Pkg().Path()+"."+obj.Name()]; ok {
		return &model.Type{Kind: kind}
	}
	if hasMarshaler(t, "MarshalJSON") {
		if shape := a.marshaledType(t); shape != nil {
			return a.marshaledRef(t, shape, where)
		}
	}
	if custom := a.marshalerType(t, where); custom != nil {
		return custom
	}
	if isLocal(t) { // Such as the "type alias T" of a MarshalJSON method: it cannot be declared.
		return a.inline(t, t.Underlying(), where)
	}

	nillable := false
	switch t.Underlying().(type) {
	case *types.Interface:
		return &model.Type{Kind: model.Unknown}
	case *types.Signature, *types.Chan:
		a.warnf("%s: type %s cannot be encoded in JSON, skipped", where, t)
		return nil
	case *types.Pointer, *types.Slice, *types.Map:
		nillable = true
	}

	id := a.declare(t, nil)
	if id == "" {
		return nil
	}
	return &model.Type{Kind: model.Ref, Ref: id, Nullable: nillable}
}

// marshaledRef declares a type after what its MarshalJSON method writes.
func (a *analyzer) marshaledRef(t *types.Named, shape types.Type, where string) *model.Type {
	if hasPointerReceiver(t) {
		a.warnf("%s: MarshalJSON has a pointer receiver, so encoding/json ignores it for values which are "+
			"not addressable, such as json.Marshal(v) or map values; the schema assumes it is called", t)
	}
	id := a.declare(t, shape)
	if id == "" {
		a.warnf("%s: %s has a custom MarshalJSON method, generated as z.unknown()", where, t)
		return &model.Type{Kind: model.Unknown}
	}
	return &model.Type{Kind: model.Ref, Ref: id}
}

// inline describes t as the type it stands for, unless that leads back to t.
func (a *analyzer) inline(t, stands types.Type, where string) *model.Type {
	if a.inlining[t] {
		return &model.Type{Kind: model.Unknown}
	}
	a.inlining[t] = true
	defer delete(a.inlining, t)
	return a.typeOf(stands, where)
}

// marshalerType describes types which choose their own JSON form, and returns nil for the others.
func (a *analyzer) marshalerType(t types.Type, where string) *model.Type {
	switch {
	case hasMarshaler(t, "MarshalJSON"):
		// A struct embedding a marshaler gets its method.
		if shape := a.marshaledType(t); shape != nil && !a.inlining[t] {
			return a.inline(t, shape, where)
		}
		a.warnf("%s: %s has a custom MarshalJSON method, generated as z.unknown()", where, t)
		return &model.Type{Kind: model.Unknown}
	case hasMarshaler(t, "MarshalText"):
		return &model.Type{Kind: model.String}
	default:
		return nil
	}
}

// declare registers the declaration of a named type and returns its ID,
// or an empty string when the type cannot be encoded.
// shape, if not nil, is the type which the MarshalJSON method of t writes.
func (a *analyzer) declare(t *types.Named, shape types.Type) string {
	id := types.TypeString(t, nil)
	if _, ok := a.decls[id]; ok {
		return id
	}

	obj := t.Obj()
	decl := &model.Decl{
		ID:       id,
		PkgPath:  obj.Pkg().Path(),
		PkgName:  obj.Pkg().Name(),
		Name:     typeName(t),
		Exported: obj.Exported(),
		Doc:      a.doc(obj.Pkg().Path(), obj.Pos()),
	}
	a.decls[id] = decl // Registered first, so that recursive types terminate.

	if shape != nil {
		decl.Type = a.typeOf(shape, id)
	} else {
		decl.Type = a.definition(t, id)
	}

	if decl.Type == nil {
		delete(a.decls, id)
		return ""
	}
	return id
}

// definition describes a named type from its underlying type.
func (a *analyzer) definition(t *types.Named, id string) *model.Type {
	switch under := t.Underlying().(type) {
	case *types.Struct:
		return &model.Type{Kind: model.Object, Fields: a.fields(under, id)}
	case *types.Basic:
		if res := constantsType(t, under); res != nil {
			return res
		}
		return a.basicType(under, id)
	default:
		// The declaration describes the value: whether it can be null depends on where it is used.
		res := a.typeOf(under, id)
		if res != nil {
			res.Nullable = false
		}
		return res
	}
}

// constantsType returns the list of the exported constants declared with type t, if any.
func constantsType(t *types.Named, under *types.Basic) *model.Type {
	kind := model.Literal
	switch {
	case under.Info()&types.IsString != 0:
		kind = model.Enum
	case under.Info()&(types.IsInteger|types.IsFloat) == 0:
		return nil
	}

	scope := t.Obj().Pkg().Scope()
	var consts []*types.Const
	for _, name := range scope.Names() {
		c, ok := scope.Lookup(name).(*types.Const)
		if ok && c.Exported() && types.Identical(c.Type(), t) {
			consts = append(consts, c)
		}
	}
	if len(consts) == 0 {
		return nil
	}
	slices.SortFunc(consts, func(x, y *types.Const) int { return int(x.Pos() - y.Pos()) })

	res := &model.Type{Kind: kind}
	for _, c := range consts {
		var value string
		switch {
		case kind == model.Enum:
			value = constant.StringVal(c.Val())
		case under.Info()&types.IsInteger != 0:
			value = c.Val().ExactString()
		default:
			f, _ := constant.Float64Val(c.Val())
			value = strconv.FormatFloat(f, 'g', -1, 64)
		}
		if !slices.Contains(res.Values, value) {
			res.Values = append(res.Values, value)
		}
	}
	return res
}

// hasMarshaler reports whether t or *t has the method "name() ([]byte, error)".
func hasMarshaler(t types.Type, name string) bool {
	if _, ok := t.Underlying().(*types.Interface); ok {
		return false
	}
	sel := types.NewMethodSet(types.NewPointer(t)).Lookup(nil, name)
	if sel == nil {
		return false
	}
	sig, ok := sel.Type().(*types.Signature)
	return ok && sig.Params().Len() == 0 && sig.Results().Len() == 2 && isByteSlice(sig.Results().At(0).Type())
}

func isByteSlice(t types.Type) bool {
	s, ok := t.Underlying().(*types.Slice)
	return ok && isByte(s.Elem())
}

// isByte reports whether a slice of t is encoded as a base64 string.
func isByte(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Kind() == types.Uint8 && !hasMarshaler(t, "MarshalJSON") && !hasMarshaler(t, "MarshalText")
}

// typeName returns the name of t, followed by the names of its type arguments: Page[User] is PageUser.
func typeName(t types.Type) string {
	switch t := types.Unalias(t).(type) {
	case *types.Named:
		var name strings.Builder
		name.WriteString(t.Obj().Name())
		for arg := range t.TypeArgs().Types() {
			name.WriteString(capitalize(typeName(arg)))
		}
		return name.String()
	case *types.Basic:
		return t.Name()
	case *types.Pointer:
		return typeName(t.Elem())
	case *types.Slice:
		return typeName(t.Elem()) + "List"
	case *types.Array:
		return typeName(t.Elem()) + "Array"
	case *types.Map:
		return typeName(t.Elem()) + "Map"
	default:
		return "Any"
	}
}

func capitalize(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}
