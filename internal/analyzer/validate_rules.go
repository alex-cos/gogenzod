package analyzer

import (
	"go/types"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/alex-cos/gogenzod/internal/model"
)

// formats maps the rules which have a Zod counterpart for a whole string.
var formats = map[string]string{
	"email":        "email",
	"url":          "url",
	"http_url":     "http_url",
	"uuid":         "guid",
	"uuid_rfc4122": "guid",
	"uuid4":        "uuid4",
	"ipv4":         "ipv4",
	"ipv6":         "ipv6",
	"cidrv4":       "cidrv4",
	"cidrv6":       "cidrv6",
	"ulid":         "ulid",
	"jwt":          "jwt",
	"base64":       "base64",
	"base64url":    "base64url",
}

// unions maps the rules which accept one of several formats.
var unions = map[string]rule{
	"ip":   {{name: "ipv4"}, {name: "ipv6"}},
	"cidr": {{name: "cidrv4"}, {name: "cidrv6"}},
}

// patterns maps the rules which validator implements with a regular expression.
var patterns = map[string]string{
	"alpha":       `^[a-zA-Z]+$`,
	"e164":        `^\+?[1-9]\d{7,14}$`, // Unlike z.e164(), validator does not require the "+".
	"alphanum":    `^[a-zA-Z0-9]+$`,
	"numeric":     `^[-+]?[0-9]+(?:\.[0-9]+)?$`,
	"number":      `^[0-9]+$`,
	"hexadecimal": `^(0[xX])?[0-9a-fA-F]+$`,
	"hexcolor":    `^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`,
	"ascii":       `^[\x00-\x7F]*$`,
	"printascii":  `^[\x20-\x7E]*$`,
}

// substrings maps the rules which look for a part of a string.
var substrings = map[string]model.Op{
	"startswith": model.StartsWith,
	"endswith":   model.EndsWith,
	"contains":   model.Includes,
}

var oneOfValue = regexp.MustCompile(`'[^']*'|\S+`)

func splitOneOf(param string) []string {
	values := oneOfValue.FindAllString(param, -1)
	for i, v := range values {
		values[i] = strings.Trim(v, "'")
	}
	return values
}

func (c *constraint) stringRule(r ruleAtom) bool {
	if format, ok := formats[r.name]; ok {
		return c.format(format)
	}
	if pattern, ok := patterns[r.name]; ok {
		c.check(model.Matches, pattern)
		c.rejectsZero = c.rejectsZero || !regexp.MustCompile(pattern).MatchString("")
		return true
	}
	if op, ok := substrings[r.name]; ok {
		c.check(op, r.param)
		c.rejectsZero = c.rejectsZero || r.param != ""
		return true
	}
	if alternatives, ok := unions[r.name]; ok {
		return c.alternatives(alternatives)
	}

	switch r.name {
	case "min", "gte", "max", "lte", "len", "gt", "lt":
		return c.length(r)
	case "eq":
		c.values(model.Enum, r.param)
		c.rejectsZero = c.rejectsZero || r.param != ""
	case "ne":
		c.check(model.NotEqual, r.param)
		c.rejectsZero = c.rejectsZero || r.param == ""
	case "oneof":
		values := splitOneOf(r.param)
		if len(values) == 0 {
			return false
		}
		c.values(model.Enum, values...)
		c.rejectsZero = c.rejectsZero || !slices.Contains(values, "")
	case "excludes":
		c.check(model.Excludes, r.param)
	case "lowercase":
		c.nonEmpty()
		c.check(model.Lowercase, "")
	case "uppercase":
		c.nonEmpty()
		c.check(model.Uppercase, "")
	case "datetime":
		return c.datetime(r.param)
	default:
		return false
	}
	return true
}

// format replaces the description by a Zod string format.
func (c *constraint) format(name string) bool {
	if c.m.Format != "" {
		return false
	}
	*c.m = model.Type{Kind: model.String, Format: name, Nullable: c.m.Nullable, Checks: c.m.Checks}
	// Unlike validator, Zod accepts an empty string as base64.
	if name == "base64" || name == "base64url" {
		c.check(model.MinLen, "1")
	}
	c.rejectsZero = true
	return true
}

func (c *constraint) datetime(layout string) bool {
	switch layout {
	case time.RFC3339, time.RFC3339Nano:
		return c.format("datetime")
	case time.DateOnly:
		return c.format("date")
	default:
		return false
	}
}

// nonEmpty refuses the empty string, if no other rule does.
func (c *constraint) nonEmpty() {
	if !c.rejectsZero {
		c.check(model.MinLen, "1")
		c.rejectsZero = true
	}
}

// alternatives translates "a|b" when each side is a string format or a pattern.
func (c *constraint) alternatives(r rule) bool {
	if c.category != stringValue {
		return false
	}
	var types []*model.Type
	rejectsZero := true
	for _, atom := range r {
		_, isFormat := formats[atom.name]
		_, isPattern := patterns[atom.name]
		if !isFormat && !isPattern {
			return false
		}
		sub := &constraint{a: c.a, m: &model.Type{Kind: model.String}, category: stringValue}
		sub.stringRule(atom)
		types = append(types, sub.m)
		rejectsZero = rejectsZero && sub.rejectsZero
	}
	*c.m = model.Type{Kind: model.Union, Alternatives: types, Nullable: c.m.Nullable, Checks: c.m.Checks}
	c.rejectsZero = c.rejectsZero || rejectsZero
	return true
}

// length translates a rule on the length of a string or the size of a collection.
func (c *constraint) length(r ruleAtom) bool {
	n, err := strconv.ParseInt(r.param, 0, 64)
	if err != nil {
		return false
	}
	var op model.Op
	var rejects bool
	switch r.name {
	case "min", "gte":
		op, rejects = model.MinLen, n > 0
	case "gt":
		op, rejects, n = model.MinLen, n >= 0, n+1
	case "max", "lte":
		op, rejects = model.MaxLen, n < 0
	case "lt":
		op, rejects, n = model.MaxLen, n <= 0, n-1
	case "len", "eq":
		op, rejects = model.Len, n != 0
	case "ne":
		op, rejects = model.NotLen, n == 0
	default:
		return false
	}
	c.check(op, strconv.FormatInt(n, 10))
	c.rejectsZero = c.rejectsZero || rejects
	return true
}

func (c *constraint) sizeRule(r ruleAtom) bool {
	if r.name != "unique" {
		return c.length(r)
	}
	// JavaScript compares objects by identity: only lists of scalars can be checked.
	if c.category != listValue || r.param != "" {
		return false
	}
	var elem types.Type
	switch u := c.goType.Underlying().(type) {
	case *types.Slice:
		elem = u.Elem()
	case *types.Array:
		elem = u.Elem()
	}
	if elem == nil || !isScalar(elem) {
		return false
	}
	c.check(model.Unique, "")
	return true
}

// number reads a numeric parameter, and returns it as a TypeScript literal and as a value.
func (c *constraint) number(param string) (string, float64, bool) {
	if named, ok := types.Unalias(c.goType).(*types.Named); ok && named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Path() == "time" && named.Obj().Name() == "Duration" {
		if d, err := time.ParseDuration(param); err == nil {
			return strconv.FormatInt(int64(d), 10), float64(d), true
		}
	}
	if n, err := strconv.ParseInt(param, 0, 64); err == nil {
		return strconv.FormatInt(n, 10), float64(n), true
	}
	f, err := strconv.ParseFloat(param, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return "", 0, false
	}
	return strconv.FormatFloat(f, 'g', -1, 64), f, true
}

func (c *constraint) numberRule(r ruleAtom) bool {
	if r.name == "oneof" {
		return c.numberOneOf(r.param)
	}
	literal, n, ok := c.number(r.param)
	if !ok {
		return false
	}
	var rejects bool
	switch r.name {
	case "min", "gte":
		c.check(model.Min, literal)
		rejects = n > 0
	case "max", "lte":
		c.check(model.Max, literal)
		rejects = n < 0
	case "gt":
		c.check(model.Gt, literal)
		rejects = n >= 0
	case "lt":
		c.check(model.Lt, literal)
		rejects = n <= 0
	case "eq", "len":
		c.values(model.Literal, literal)
		rejects = n != 0
	case "ne":
		c.check(model.NotEqual, literal)
		rejects = n == 0
	default:
		return false
	}
	c.rejectsZero = c.rejectsZero || rejects
	return true
}

func (c *constraint) numberOneOf(param string) bool {
	var literals []string
	for _, v := range splitOneOf(param) {
		literal, _, ok := c.number(v)
		if !ok {
			return false
		}
		literals = append(literals, literal)
	}
	if len(literals) == 0 {
		return false
	}
	c.values(model.Literal, literals...)
	c.rejectsZero = c.rejectsZero || !slices.Contains(literals, "0")
	return true
}

func (c *constraint) boolRule(r ruleAtom) bool {
	value, err := strconv.ParseBool(r.param)
	if err != nil || r.name != "eq" {
		return false
	}
	c.values(model.Literal, strconv.FormatBool(value))
	c.rejectsZero = c.rejectsZero || value
	return true
}
