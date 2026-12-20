package analyzer

import (
	"go/types"
	"reflect"
	"slices"
	"strings"
	"unicode"

	"github.com/alex-cos/gogenzod/internal/model"
)

// jsonField is a struct field candidate to JSON encoding.
type jsonField struct {
	v       *types.Var
	name    string
	options []string
	tagged  bool
	index   []int // Path of the field through embedded structs.
	viaPtr  bool  // Reached through an embedded pointer, which may be nil.
	rules   string
}

type embedded struct {
	st     *types.Struct
	index  []int
	viaPtr bool
}

// fields describes the properties of a struct.
func (a *analyzer) fields(st *types.Struct, where string) []model.Field {
	var res []model.Field
	for _, f := range jsonFields(st) {
		if field, ok := a.field(f, where+"."+f.v.Name()); ok {
			res = append(res, field)
		}
	}
	return res
}

func (a *analyzer) field(f *jsonField, where string) (model.Field, bool) {
	t := a.typeOf(f.v.Type(), where)
	if t == nil {
		return model.Field{}, false
	}
	res := model.Field{Name: f.name, Type: t, Optional: f.viaPtr}
	if f.v.Pkg() != nil {
		res.Doc = a.doc(f.v.Pkg().Path(), f.v.Origin().Pos())
	}

	ptr, isPtr := f.v.Type().Underlying().(*types.Pointer)
	if slices.Contains(f.options, "string") {
		base := f.v.Type()
		if isPtr {
			base = ptr.Elem()
		}
		if isScalar(base) && !hasMarshaler(base, "MarshalJSON") && !hasMarshaler(base, "MarshalText") {
			res.Type = &model.Type{Kind: model.String, Nullable: isPtr}
		}
	}

	omitZero := slices.Contains(f.options, "omitzero")
	omitEmpty := slices.Contains(f.options, "omitempty") && canBeEmpty(f.v.Type())
	if omitZero || omitEmpty {
		res.Optional = true
		// A nil value is omitted, so it is never written as null.
		switch {
		case isPtr:
			switch ptr.Elem().Underlying().(type) {
			case *types.Pointer, *types.Slice, *types.Map:
			default:
				res.Type.Nullable = false
			}
		default:
			res.Type.Nullable = false
		}
	}

	// A value which validation refuses when missing is not optional.
	validated := !a.noValidate && f.rules != "" && f.rules != "-"
	if validated && a.constrain(res.Type, f.v.Type(), parseRules(f.rules), where) && !f.viaPtr {
		res.Optional = false
	}
	return res, true
}

func isScalar(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&(types.IsBoolean|types.IsInteger|types.IsFloat|types.IsString) != 0
}

// canBeEmpty reports whether "omitempty" has an effect on a value of type t.
func canBeEmpty(t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Basic, *types.Pointer, *types.Interface, *types.Slice, *types.Map:
		return true
	case *types.Array:
		return u.Len() == 0
	default:
		return false
	}
}

// jsonFields lists the fields of a struct as encoding/json sees them,
// including those promoted from embedded structs.
func jsonFields(st *types.Struct) []*jsonField {
	var candidates []*jsonField
	visited := map[*types.Struct]bool{}
	level := []embedded{{st: st}}

	for len(level) > 0 {
		var next []embedded
		// A struct embedded twice at the same depth makes its fields ambiguous.
		count := map[*types.Struct]int{}
		for _, e := range level {
			count[e.st]++
		}
		for _, e := range level {
			if visited[e.st] {
				continue
			}
			visited[e.st] = true
			found, nested := scanStruct(e)
			next = append(next, nested...)
			candidates = append(candidates, found...)
			if count[e.st] > 1 {
				candidates = append(candidates, found...)
			}
		}
		level = next
	}
	return dominantFields(candidates)
}

// scanStruct separates the direct fields of a struct from the embedded structs to explore.
func scanStruct(e embedded) ([]*jsonField, []embedded) {
	var fields []*jsonField
	var nested []embedded

	for i := range e.st.NumFields() {
		v := e.st.Field(i)
		tag := reflect.StructTag(e.st.Tag(i)).Get("json")
		if tag == "-" {
			continue
		}
		name, rest, _ := strings.Cut(tag, ",")
		if !isValidTagName(name) {
			name = ""
		}
		index := append(slices.Clone(e.index), i)

		if v.Embedded() {
			t := types.Unalias(v.Type())
			viaPtr := e.viaPtr
			if ptr, ok := t.(*types.Pointer); ok {
				t = types.Unalias(ptr.Elem())
				// An embedded pointer to a local type is the "*alias" of a MarshalJSON method, never nil.
				viaPtr = viaPtr || !isLocal(t)
			}
			sub, isStruct := t.Underlying().(*types.Struct)
			if !v.Exported() && !isStruct {
				continue
			}
			if isStruct && name == "" {
				nested = append(nested, embedded{st: sub, index: index, viaPtr: viaPtr})
				continue
			}
		} else if !v.Exported() {
			continue
		}

		f := &jsonField{
			v:       v,
			name:    name,
			options: strings.Split(rest, ","),
			tagged:  name != "",
			index:   index,
			viaPtr:  e.viaPtr,
			rules:   reflect.StructTag(e.st.Tag(i)).Get("validate"),
		}
		if f.name == "" {
			f.name = v.Name()
		}
		fields = append(fields, f)
	}
	return fields, nested
}

// dominantFields keeps, for each JSON name, the least nested field, preferring a tagged one.
// Names which remain ambiguous are dropped.
func dominantFields(candidates []*jsonField) []*jsonField {
	byName := map[string][]*jsonField{}
	for _, f := range candidates {
		byName[f.name] = append(byName[f.name], f)
	}

	var res []*jsonField
	for _, group := range byName {
		slices.SortStableFunc(group, compareDominance)
		if len(group) == 1 || compareDominance(group[0], group[1]) != 0 {
			res = append(res, group[0])
		}
	}
	slices.SortFunc(res, func(a, b *jsonField) int { return slices.Compare(a.index, b.index) })
	return res
}

func compareDominance(a, b *jsonField) int {
	switch {
	case len(a.index) != len(b.index):
		return len(a.index) - len(b.index)
	case a.tagged == b.tagged:
		return 0
	case a.tagged:
		return -1
	default:
		return 1
	}
}

// isValidTagName applies the rules of encoding/json to a name given in a tag.
func isValidTagName(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", c) && !unicode.IsLetter(c) && !unicode.IsDigit(c) {
			return false
		}
	}
	return true
}
