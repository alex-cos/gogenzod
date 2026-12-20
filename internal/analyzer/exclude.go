package analyzer

import (
	"fmt"
	"go/types"
	"path"
)

// exclusions are the types which the user does not want to be generated.
//
// A pattern is a type name ("User"), possibly preceded by its package name ("api.User") or import
// path ("example.com/api.User"). It may hold the wildcards of path.Match, such as "*DTO".
type exclusions struct {
	patterns []string
	used     map[string]bool // Patterns which matched a type.
}

func newExclusions(patterns []string) (*exclusions, error) {
	for _, p := range patterns {
		if _, err := path.Match(p, ""); err != nil {
			return nil, fmt.Errorf("invalid exclusion pattern %q: %w", p, err)
		}
	}
	return &exclusions{patterns: patterns, used: map[string]bool{}}, nil
}

// match reports whether t is excluded. A generic type is matched by its own name,
// which excludes all its instantiations, or by the name of one of them, such as "PageUser".
func (e *exclusions) match(t *types.Named) bool {
	obj := t.Obj()
	if len(e.patterns) == 0 || obj.Pkg() == nil {
		return false
	}
	var candidates []string
	for _, name := range []string{obj.Name(), typeName(t)} {
		candidates = append(candidates, name, obj.Pkg().Name()+"."+name, obj.Pkg().Path()+"."+name)
	}

	excluded := false
	for _, p := range e.patterns {
		for _, c := range candidates {
			if ok, err := path.Match(p, c); err == nil && ok {
				e.used[p] = true
				excluded = true
				break
			}
		}
	}
	return excluded
}

// unused returns the patterns which matched no type, usually because of a typo.
func (e *exclusions) unused() []string {
	var res []string
	for _, p := range e.patterns {
		if !e.used[p] {
			res = append(res, p)
		}
	}
	return res
}
