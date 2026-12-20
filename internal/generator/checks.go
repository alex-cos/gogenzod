package generator

import (
	"slices"
	"strconv"
	"strings"

	"github.com/alex-cos/gogenzod/internal/model"
)

// format is a Zod string format: the expression building it, and its TypeScript type.
type format struct{ expr, typ string }

// checkNames are the functions whose name differs from the method of the same constraint.
var checkNames = map[model.Op]string{
	model.MinLen: "minLength",
	model.MaxLen: "maxLength",
	model.Min:    "gte",
	model.Max:    "lte",
}

var formats = map[string]format{
	"email":     {"z.email()", "z.ZodEmail"},
	"url":       {"z.url()", "z.ZodURL"},
	"http_url":  {"z.url({ protocol: /^https?$/ })", "z.ZodURL"},
	"guid":      {"z.guid()", "z.ZodGUID"},
	"uuid4":     {"z.uuidv4()", "z.ZodUUID"},
	"ipv4":      {"z.ipv4()", "z.ZodIPv4"},
	"ipv6":      {"z.ipv6()", "z.ZodIPv6"},
	"cidrv4":    {"z.cidrv4()", "z.ZodCIDRv4"},
	"cidrv6":    {"z.cidrv6()", "z.ZodCIDRv6"},
	"ulid":      {"z.ulid()", "z.ZodULID"},
	"jwt":       {"z.jwt()", "z.ZodJWT"},
	"base64":    {"z.base64()", "z.ZodBase64"},
	"base64url": {"z.base64url()", "z.ZodBase64URL"},
	"datetime":  {"z.iso.datetime({ offset: true })", "z.ZodISODateTime"},
	"date":      {"z.iso.date()", "z.ZodISODate"},
}

// kindOf returns the kind of t, looking through a reference.
func (r *renderer) kindOf(t *model.Type) model.Kind {
	if t.Kind == model.Ref {
		return r.plan.entries[t.Ref].decl.Type.Kind
	}
	return t.Kind
}

// checks renders the constraints of t, to be appended to its schema.
func (r *renderer) checks(t *model.Type) string {
	// Only the schemas of strings, numbers and arrays have a method for each constraint;
	// the others, references included, take it as an argument of check().
	methods := slices.Contains([]model.Kind{model.String, model.Array, model.Int, model.Uint, model.Number}, t.Kind)

	var b strings.Builder
	kind := r.kindOf(t)
	for _, c := range t.Checks {
		if predicate := refinement(c, kind); predicate != "" {
			b.WriteString(".refine(" + predicate + ")")
			continue
		}
		name, arg := check(c)
		if methods {
			b.WriteString("." + name + "(" + arg + ")")
			continue
		}
		if other, ok := checkNames[c.Op]; ok {
			name = other
		}
		b.WriteString(".check(z." + name + "(" + arg + "))")
	}
	return b.String()
}

// check returns the Zod method of a constraint, and its argument.
func check(c model.Check) (string, string) {
	switch c.Op {
	case model.MinLen, model.Min:
		return "min", c.Value
	case model.MaxLen, model.Max:
		return "max", c.Value
	case model.Len:
		return "length", c.Value
	case model.Gt:
		return "gt", c.Value
	case model.Lt:
		return "lt", c.Value
	case model.StartsWith:
		return "startsWith", quote(c.Value)
	case model.EndsWith:
		return "endsWith", quote(c.Value)
	case model.Includes:
		return "includes", quote(c.Value)
	case model.Lowercase:
		return "lowercase", ""
	case model.Uppercase:
		return "uppercase", ""
	case model.Matches:
		return "regex", "/" + c.Value + "/"
	default:
		return "", "" // Refinements.
	}
}

// refinement returns the predicate of a constraint which Zod does not provide, or an empty string.
func refinement(c model.Check, kind model.Kind) string {
	if kind == model.Record {
		operators := map[model.Op]string{model.MinLen: ">=", model.MaxLen: "<=", model.Len: "===", model.NotLen: "!=="}
		if op, ok := operators[c.Op]; ok {
			return "(v) => Object.keys(v).length " + op + " " + c.Value
		}
	}
	switch c.Op {
	case model.NotLen:
		return "(v) => v.length !== " + c.Value
	case model.NotEqual:
		value := c.Value
		if kind == model.String || kind == model.Enum {
			value = quote(value)
		}
		// The parameter is widened: TypeScript rejects a comparison with a value absent from an enum.
		return "(v: unknown) => v !== " + value
	case model.Excludes:
		return "(v) => !v.includes(" + quote(c.Value) + ")"
	case model.Unique:
		return "(v) => new Set(v).size === v.length"
	default:
		return ""
	}
}

// union renders z.union().
func union(members []string) string {
	return "z.union([" + strings.Join(members, ", ") + "])"
}

func unionType(members []string) string {
	return "z.ZodUnion<[" + strings.Join(members, ", ") + "]>"
}

func fixedLength(t *model.Type) string {
	if !t.Fixed {
		return ""
	}
	return ".length(" + strconv.Itoa(t.Len) + ")"
}
