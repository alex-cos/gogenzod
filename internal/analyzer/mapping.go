package analyzer

import (
	"fmt"
	"go/types"
	"maps"
	"slices"
	"strings"

	"github.com/alex-cos/gogenzod/internal/model"
)

// mappings are the types on which the user imposes a schema.
type mappings struct {
	patterns    *typePatterns
	expressions map[string]string // By pattern.
}

func newMappings(expressions map[string]string) (*mappings, error) {
	for pattern, expr := range expressions {
		if strings.TrimSpace(expr) == "" {
			return nil, fmt.Errorf("mapping %q has no schema", pattern)
		}
	}
	patterns, err := newTypePatterns("mapping", slices.Sorted(maps.Keys(expressions)))
	if err != nil {
		return nil, err
	}
	return &mappings{patterns: patterns, expressions: expressions}, nil
}

// match returns the schema imposed on t.
func (m *mappings) match(t *types.Named) (string, bool) {
	pattern, ok := m.patterns.match(t)
	if !ok {
		return "", false
	}
	return strings.TrimSpace(m.expressions[pattern]), true
}

// mappedRef declares a type with the schema imposed by the user, whatever its definition.
func (a *analyzer) mappedRef(t *types.Named, expr string) *model.Type {
	id := types.TypeString(t, nil)
	if _, ok := a.decls[id]; !ok {
		obj := t.Obj()
		a.decls[id] = &model.Decl{
			ID:       id,
			PkgPath:  obj.Pkg().Path(),
			PkgName:  obj.Pkg().Name(),
			Name:     typeName(t),
			Exported: obj.Exported(),
			Doc:      a.doc(obj.Pkg().Path(), obj.Pos()),
			Type:     &model.Type{Kind: model.Custom, Expr: expr},
		}
	}

	// A nil slice or map is written as null, unless the type writes its own JSON.
	nillable := false
	switch t.Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map:
		nillable = !hasMarshaler(t, "MarshalJSON") && !hasMarshaler(t, "MarshalText")
	}
	return &model.Type{Kind: model.Ref, Ref: id, Nullable: nillable}
}
