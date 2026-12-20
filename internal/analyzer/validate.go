package analyzer

import (
	"go/types"
	"slices"
	"strings"

	"github.com/alex-cos/gogenzod/internal/model"
)

// This file translates the "validate" tags of github.com/go-playground/validator.

// ruleAtom is a single rule, such as "min=3".
type ruleAtom struct {
	name  string
	param string
}

// rule is satisfied when one of its alternatives is, as in "hexcolor|rgb".
type rule []ruleAtom

// ruleSet holds the rules of a value, and those of its elements and keys.
type ruleSet struct {
	rules []rule
	keys  *ruleSet
	dive  *ruleSet
}

var paramEscapes = strings.NewReplacer("0x2C", ",", "0x7C", "|")

func parseRules(tag string) *ruleSet {
	root := &ruleSet{}
	current := root
	var afterKeys *ruleSet // The set to return to at "endkeys".

	for token := range strings.SplitSeq(tag, ",") {
		switch token {
		case "":
		case "dive":
			current.dive = &ruleSet{}
			current = current.dive
		case "keys":
			afterKeys = current
			current.keys = &ruleSet{}
			current = current.keys
		case "endkeys":
			if afterKeys != nil {
				current, afterKeys = afterKeys, nil
			}
		default:
			var alternatives rule
			for part := range strings.SplitSeq(token, "|") {
				name, param, _ := strings.Cut(part, "=")
				alternatives = append(alternatives, ruleAtom{name: name, param: paramEscapes.Replace(param)})
			}
			current.rules = append(current.rules, alternatives)
		}
	}
	return root
}

// presence gathers the rules which tell whether a value may be missing.
type presence struct {
	required  bool
	omitEmpty bool
	omitNil   bool
}

// read records the rule if it is about presence.
func (p *presence) read(r rule) bool {
	if len(r) != 1 {
		return false
	}
	switch r[0].name {
	case "required":
		p.required = true
	case "omitempty", "omitzero":
		p.omitEmpty = true
	case "omitnil":
		p.omitNil = true
	case "structonly", "nostructlevel": // They do not change what a value may be.
	default:
		return false
	}
	return true
}

// category is the sort of Go value which rules apply to: it gives them their meaning.
type category int

const (
	otherValue category = iota
	stringValue
	numberValue
	boolValue
	listValue
	bytesValue
	mapValue
)

// constraint applies the rules of one value to its description.
type constraint struct {
	a           *analyzer
	m           *model.Type
	goType      types.Type // Without pointer.
	category    category
	where       string
	rejectsZero bool // A rule refuses "", 0, false or an empty collection.
	applied     int  // Number of translated rules.
}

// constrain adds to m the constraints which the rules put on a value of type t.
// It reports whether they refuse a missing value.
func (a *analyzer) constrain(m *model.Type, t types.Type, set *ruleSet, where string) bool {
	ptr, isPtr := t.Underlying().(*types.Pointer)
	if isPtr {
		t = ptr.Elem()
	}
	c := &constraint{a: a, m: m, goType: t, category: a.categoryOf(m, t), where: where}

	var p presence
	for _, r := range set.rules {
		if !p.read(r) {
			c.apply(r)
		}
	}
	dived := set.dive != nil && c.dive(set.dive)

	switch {
	case p.omitEmpty || (p.omitNil && isPtr):
		// A nil pointer is skipped, but a pointer to a zero value is checked.
		if !isPtr && p.omitEmpty {
			c.acceptZero()
		}
		return false
	case isPtr:
		// Any rule fails on a nil pointer, but none asks the pointed value to differ from zero.
		if !p.required && c.applied == 0 && !dived {
			return false
		}
		m.Nullable = false
		return true
	}

	if p.required {
		c.require()
	}
	// A nil slice or map is only refused when it has to hold something.
	if c.rejectsZero && (c.category == listValue || c.category == mapValue) {
		m.Nullable = false
	}
	return p.required || c.rejectsZero
}

// categoryOf returns the category of t, unless its JSON form is not the usual one.
func (a *analyzer) categoryOf(m *model.Type, t types.Type) category {
	kind := a.kindOf(m)
	is := func(kinds ...model.Kind) bool { return kind == model.Ref || slices.Contains(kinds, kind) }

	switch u := t.Underlying().(type) {
	case *types.Basic:
		switch {
		case u.Info()&types.IsString != 0 && is(model.String, model.Enum):
			return stringValue
		case u.Info()&(types.IsInteger|types.IsFloat) != 0 && is(model.Int, model.Uint, model.Number, model.Literal):
			return numberValue
		case u.Info()&types.IsBoolean != 0 && is(model.Bool):
			return boolValue
		}
	case *types.Slice:
		if isByte(u.Elem()) && is(model.Base64) {
			return bytesValue
		}
		if is(model.Array) {
			return listValue
		}
	case *types.Array:
		if is(model.Array) {
			return listValue
		}
	case *types.Map:
		if is(model.Record) {
			return mapValue
		}
	}
	return otherValue
}

// kindOf returns the kind of m, looking through a reference.
// It returns model.Ref while the referenced declaration is being described.
func (a *analyzer) kindOf(m *model.Type) model.Kind {
	if m.Kind == model.Ref {
		if d := a.decls[m.Ref]; d != nil && d.Type != nil {
			return d.Type.Kind
		}
	}
	return m.Kind
}

// apply translates a rule, and reports those which cannot be.
func (c *constraint) apply(r rule) {
	var ok bool
	switch {
	case len(r) > 1:
		ok = c.alternatives(r)
	case c.category == stringValue:
		ok = c.stringRule(r[0])
	case c.category == numberValue:
		ok = c.numberRule(r[0])
	case c.category == boolValue:
		ok = c.boolRule(r[0])
	case c.category == listValue, c.category == mapValue:
		ok = c.sizeRule(r[0])
	}
	if ok {
		c.applied++
		return
	}
	names := make([]string, len(r))
	for i, atom := range r {
		names[i] = atom.name
		if atom.param != "" {
			names[i] += "=" + atom.param
		}
	}
	c.a.warnf("%s: validate rule %q is not translated", c.where, strings.Join(names, "|"))
}

// dive applies rules to the elements of a slice or a map, and to the keys of the latter.
func (c *constraint) dive(set *ruleSet) bool {
	if c.category != listValue && c.category != mapValue {
		c.a.warnf("%s: validate rule \"dive\" is not translated", c.where)
		return false
	}
	// The elements of a named type are constrained for this field only: it is described in place.
	if c.m.Kind == model.Ref {
		inline := c.a.typeOf(c.goType.Underlying(), c.where)
		if inline == nil || inline.Elem == nil {
			return false
		}
		inline.Nullable, inline.Checks = c.m.Nullable, c.m.Checks
		*c.m = *inline
	}

	switch u := c.goType.Underlying().(type) {
	case *types.Slice:
		c.a.constrain(c.m.Elem, u.Elem(), set, c.where+"[]")
	case *types.Array:
		c.a.constrain(c.m.Elem, u.Elem(), set, c.where+"[]")
	case *types.Map:
		c.a.constrain(c.m.Elem, u.Elem(), set, c.where+"[]")
		if set.keys != nil {
			c.a.constrain(c.m.Key, u.Key(), set.keys, c.where+"[key]")
		}
	}
	return true
}

// zeroLiteral returns the TypeScript literal of the zero value, for strings and numbers.
func (c *constraint) zeroLiteral() (string, string) {
	switch c.category {
	case stringValue:
		return `""`, ""
	case numberValue:
		return "0", "0"
	default:
		return "", ""
	}
}

// allowsZero reports whether the values of the description, if listed, include the zero value.
func (c *constraint) allowsZero() bool {
	t := c.m
	if t.Kind == model.Ref {
		if d := c.a.decls[t.Ref]; d != nil && d.Type != nil {
			t = d.Type
		}
	}
	if t.Kind != model.Enum && t.Kind != model.Literal {
		return true
	}
	_, zero := c.zeroLiteral()
	return slices.Contains(t.Values, zero)
}

// acceptZero lets the zero value through, as "omitempty" skips the other rules for it.
func (c *constraint) acceptZero() {
	literal, _ := c.zeroLiteral()
	if literal != "" && (c.rejectsZero || !c.allowsZero()) {
		c.m.Zero = literal
	}
}

// require translates "required" for a value which is not a pointer.
func (c *constraint) require() {
	switch c.category {
	case stringValue:
		if !c.rejectsZero && c.allowsZero() {
			c.check(model.MinLen, "1")
		}
	case numberValue:
		if !c.rejectsZero && c.allowsZero() {
			c.check(model.NotEqual, "0")
		}
	case boolValue:
		c.values(model.Literal, "true")
	default:
		c.m.Nullable = false
	}
}

func (c *constraint) check(op model.Op, value string) {
	c.m.Checks = append(c.m.Checks, model.Check{Op: op, Value: value})
}

// values restricts the description to a list of values.
func (c *constraint) values(kind model.Kind, values ...string) {
	*c.m = model.Type{Kind: kind, Values: values, Nullable: c.m.Nullable, Checks: c.m.Checks}
}
