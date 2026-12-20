package generator

import (
	"strings"

	"github.com/alex-cos/gogenzod/internal/model"
)

// TypeScript cannot always infer the type of a recursive schema: Zod 4 then needs the return
// type of the getters to be written out. These functions render that type.

var primitiveTypes = map[model.Kind]string{
	model.Unknown:  "z.ZodUnknown",
	model.String:   "z.ZodString",
	model.Bool:     "z.ZodBoolean",
	model.Int:      "z.ZodInt",
	model.Uint:     "z.ZodInt",
	model.Number:   "z.ZodNumber",
	model.DateTime: "z.ZodISODateTime",
	model.Base64:   "z.ZodBase64",
	model.GUID:     "z.ZodGUID",
}

// typeExpr renders the type of the schema of t, found in the declaration from.
// seen holds the declarations being expanded.
func (r *renderer) typeExpr(t *model.Type, from *entry, seen map[*entry]bool) string {
	var res string
	switch t.Kind {
	case model.String:
		res = primitiveTypes[t.Kind]
		if f, ok := formats[t.Format]; ok {
			res = f.typ
		}
	case model.Union:
		members := make([]string, len(t.Alternatives))
		for i, a := range t.Alternatives {
			members[i] = r.typeExpr(a, from, seen)
		}
		res = unionType(members)
	case model.Enum:
		members := make([]string, len(t.Values))
		for i, v := range t.Values {
			members[i] = quote(v) + ": " + quote(v)
		}
		res = "z.ZodEnum<{ " + strings.Join(members, "; ") + " }>"
	case model.Literal:
		res = "z.ZodLiteral<" + strings.Join(t.Values, " | ") + ">"
	case model.Array:
		res = "z.ZodArray<" + r.typeExpr(t.Elem, from, seen) + ">"
	case model.Record:
		key := r.typeExpr(t.Key, from, seen)
		if r.isPartial(t) {
			key += " & z.core.$partial"
		}
		res = "z.ZodRecord<" + key + ", " + r.typeExpr(t.Elem, from, seen) + ">"
	case model.Object:
		res = r.objectType(t, from, seen)
	case model.Ref:
		res = r.refType(r.plan.entries[t.Ref], from, seen)
	default:
		res = primitiveTypes[t.Kind]
	}

	if t.Zero != "" {
		res = unionType([]string{"z.ZodLiteral<" + t.Zero + ">", res})
	}
	if t.Nullable && t.Kind != model.Unknown {
		res = "z.ZodNullable<" + res + ">"
	}
	return res
}

// refType names the schema of objects, and expands the others when they take part in the same cycle
// as from, as their own type would depend on the one being written.
func (r *renderer) refType(target, from *entry, seen map[*entry]bool) string {
	if target.isObject() || target.cycle != from.cycle {
		return "typeof " + r.localName(target)
	}
	if seen[target] {
		return "z.ZodUnknown"
	}
	seen[target] = true
	defer delete(seen, target)
	return r.typeExpr(target.decl.Type, from, seen)
}

func (r *renderer) objectType(t *model.Type, from *entry, seen map[*entry]bool) string {
	fields := make([]string, len(t.Fields))
	for i := range t.Fields {
		f := &t.Fields[i]
		typ := r.typeExpr(f.Type, from, seen)
		if f.Optional {
			typ = "z.ZodOptional<" + typ + ">"
		}
		fields[i] = propertyName(f.Name) + ": " + typ
	}
	return "z.ZodObject<{ " + strings.Join(fields, "; ") + " }, z.core.$strip>"
}

func propertyName(name string) string {
	if identifier.MatchString(name) {
		return name
	}
	return quote(name)
}

func literalList(values []string, pad string) string {
	if len(values) == 1 {
		return values[0]
	}
	return list(values, pad)
}
