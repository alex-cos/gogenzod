package analyzer

import (
	"cmp"
	"fmt"
	"go/types"
	"path"
	"strings"
)

// typePatterns designates the types which the user excludes, or imposes a schema on.
//
// A pattern is a type name ("User"), possibly preceded by its package name ("api.User") or import
// path ("example.com/api.User"). It may hold the wildcards of path.Match, such as "*DTO".
type typePatterns struct {
	patterns []string
	used     map[string]bool // Patterns which matched a type.
}

func newTypePatterns(usage string, patterns []string) (*typePatterns, error) {
	for _, p := range patterns {
		if _, err := path.Match(p, ""); err != nil {
			return nil, fmt.Errorf("invalid %s pattern %q: %w", usage, p, err)
		}
	}
	return &typePatterns{patterns: patterns, used: map[string]bool{}}, nil
}

// match returns the most precise pattern designating t. A generic type is designated by its own name,
// which covers all its instantiations, or by the name of one of them, such as "PageUser".
func (p *typePatterns) match(t *types.Named) (string, bool) {
	obj := t.Obj()
	if len(p.patterns) == 0 || obj.Pkg() == nil {
		return "", false
	}
	var candidates []string
	for _, name := range []string{obj.Name(), typeName(t)} {
		candidates = append(candidates, name, obj.Pkg().Name()+"."+name, obj.Pkg().Path()+"."+name)
	}

	best, found := "", false
	for _, pattern := range p.patterns {
		for _, c := range candidates {
			if ok, err := path.Match(pattern, c); err == nil && ok {
				p.used[pattern] = true
				if !found || comparePrecision(pattern, best) > 0 {
					best, found = pattern, true
				}
				break
			}
		}
	}
	return best, found
}

// comparePrecision ranks a pattern without wildcard above one with, then the longest one first.
func comparePrecision(a, b string) int {
	exact := func(s string) int {
		if strings.ContainsAny(s, `*?[\`) {
			return 0
		}
		return 1
	}
	return cmp.Or(cmp.Compare(exact(a), exact(b)), cmp.Compare(len(a), len(b)), strings.Compare(b, a))
}

// unused returns the patterns which matched no type, usually because of a typo.
func (p *typePatterns) unused() []string {
	var res []string
	for _, pattern := range p.patterns {
		if !p.used[pattern] {
			res = append(res, pattern)
		}
	}
	return res
}
