// Package model describes the types to generate, independently of both Go and TypeScript.
package model

// Kind is the shape of a JSON value.
type Kind int

// Supported kinds.
const (
	Unknown  Kind = iota // any JSON value
	String               // string
	Bool                 // boolean
	Int                  // signed integer
	Uint                 // unsigned integer
	Number               // floating point number
	DateTime             // RFC 3339 date and time
	Base64               // base64 encoded bytes
	GUID                 // UUID
	Enum                 // one of a list of strings
	Literal              // one of a list of numbers
	Array                // list of Elem
	Record               // map of Key to Elem
	Object               // struct with Fields
	Ref                  // reference to a Decl
	Union                // one of Alternatives
	Custom               // whatever the schema written in Expr accepts
)

// Op is a constraint on a value.
type Op int

// Supported constraints.
const (
	MinLen     Op = iota // length or size at least Value
	MaxLen               // length or size at most Value
	Len                  // length or size of Value
	NotLen               // length or size other than Value
	Min                  // number at least Value
	Max                  // number at most Value
	Gt                   // number greater than Value
	Lt                   // number lower than Value
	NotEqual             // other than Value
	StartsWith           // string beginning with Value
	EndsWith             // string ending with Value
	Includes             // string containing Value
	Excludes             // string without Value
	Lowercase            // string without upper case letter
	Uppercase            // string without lower case letter
	Matches              // string matching the regular expression Value
	Unique               // list without duplicate
)

// Check is a constraint and its parameter.
type Check struct {
	Op    Op
	Value string
}

// Type is the shape of a value.
type Type struct {
	Kind     Kind
	Nullable bool
	Elem     *Type    // Array and Record.
	Key      *Type    // Record.
	Len      int      // Array of fixed length, when Fixed is true.
	Fixed    bool     // Array.
	Values   []string // Enum (raw strings) and Literal (number and boolean literals).
	Fields   []Field  // Object.
	Ref      string   // Ref: the ID of the target Decl.
	Expr     string   // Custom: a TypeScript expression building a Zod schema.

	Format       string  // String: a format such as "email".
	Checks       []Check // Constraints, all of which apply.
	Zero         string  // Literal also accepted, whatever the constraints.
	Alternatives []*Type // Union.
}

// Field is a property of an object.
type Field struct {
	Name     string
	Doc      string
	Type     *Type
	Optional bool
}

// Decl is a named type to generate.
type Decl struct {
	ID       string // Unique Go type name, with full package path and type arguments.
	PkgPath  string
	PkgName  string
	Name     string // Go name, followed by the names of the type arguments.
	Exported bool
	Doc      string
	Type     *Type
}

// Walk calls visit for t and every type nested in it, without following references.
func (t *Type) Walk(visit func(*Type)) {
	if t == nil {
		return
	}
	visit(t)
	t.Key.Walk(visit)
	t.Elem.Walk(visit)
	for _, a := range t.Alternatives {
		a.Walk(visit)
	}
	for i := range t.Fields {
		t.Fields[i].Type.Walk(visit)
	}
}

// Refs returns the IDs of the declarations referenced by t, in order of appearance.
func (t *Type) Refs() []string {
	var refs []string
	seen := map[string]bool{}
	t.Walk(func(n *Type) {
		if n.Kind == Ref && !seen[n.Ref] {
			seen[n.Ref] = true
			refs = append(refs, n.Ref)
		}
	})
	return refs
}
