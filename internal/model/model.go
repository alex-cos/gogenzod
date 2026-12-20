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
)

// Type is the shape of a value.
type Type struct {
	Kind     Kind
	Nullable bool
	Elem     *Type    // Array and Record.
	Key      *Type    // Record.
	Len      int      // Array of fixed length, when Fixed is true.
	Fixed    bool     // Array.
	Values   []string // Enum (raw strings) and Literal (number literals).
	Fields   []Field  // Object.
	Ref      string   // Ref: the ID of the target Decl.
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
