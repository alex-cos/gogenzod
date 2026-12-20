package generator

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/alex-cos/gogenzod/internal/model"
)

const indexName = "index"

// tsFile is the TypeScript module generated for a Go package.
type tsFile struct {
	name    string // Without extension.
	pkgPath string
	entries []*entry
	cycle   int // Files which import each other share the same number.
}

// entry is a declaration placed in a file.
type entry struct {
	decl  *model.Decl
	file  *tsFile
	name  string // TypeScript type name.
	cycle int    // Declarations which reference each other share the same number.
}

func (e *entry) schema() string { return e.name + "Schema" }

func (e *entry) parser() string { return "parse" + e.name }

func (e *entry) isObject() bool { return e.decl.Type.Kind == model.Object }

// deferred reports whether the reference from e to target is part of a cycle,
// so that it must not be evaluated while the module of e is loading.
func (e *entry) deferred(target *entry) bool {
	return e.cycle == target.cycle || (e.file != target.file && e.file.cycle == target.file.cycle)
}

type plan struct {
	entries map[string]*entry // By declaration ID.
	files   []*tsFile         // Sorted by name.
}

func newPlan(decls []*model.Decl) (*plan, error) {
	p := &plan{entries: map[string]*entry{}}
	byPkg := map[string]*tsFile{}
	for _, d := range decls {
		f, ok := byPkg[d.PkgPath]
		if !ok {
			f = &tsFile{pkgPath: d.PkgPath}
			byPkg[d.PkgPath] = f
			p.files = append(p.files, f)
		}
		e := &entry{decl: d, file: f}
		f.entries = append(f.entries, e)
		p.entries[d.ID] = e
	}

	for _, d := range decls {
		for _, ref := range d.Type.Refs() {
			if p.entries[ref] == nil {
				return nil, fmt.Errorf("%s references the unknown type %s", d.ID, ref)
			}
		}
	}

	nameFiles(p.files)
	for _, f := range p.files {
		nameEntries(f)
	}
	p.findCycles()
	return p, nil
}

// findCycles numbers the strongly connected components of the declaration and file graphs.
func (p *plan) findCycles() {
	declEdges := map[string][]string{}
	fileEdges := map[string][]string{}
	var declIDs []string
	filePaths := make([]string, 0, len(p.files))

	for _, f := range p.files {
		filePaths = append(filePaths, f.pkgPath)
		for _, e := range f.entries {
			declIDs = append(declIDs, e.decl.ID)
			for _, ref := range e.decl.Type.Refs() {
				declEdges[e.decl.ID] = append(declEdges[e.decl.ID], ref)
				if target := p.entries[ref].file; target != f {
					fileEdges[f.pkgPath] = append(fileEdges[f.pkgPath], target.pkgPath)
				}
			}
		}
	}

	declCycles := components(declIDs, declEdges)
	fileCycles := components(filePaths, fileEdges)
	for _, f := range p.files {
		f.cycle = fileCycles[f.pkgPath]
		for _, e := range f.entries {
			e.cycle = declCycles[e.decl.ID]
		}
	}
}

// components is Tarjan's strongly connected components algorithm.
func components(nodes []string, edges map[string][]string) map[string]int {
	index := map[string]int{}
	low := map[string]int{}
	onStack := map[string]bool{}
	result := map[string]int{}
	var stack []string
	count := 0

	var connect func(v string)
	connect = func(v string) {
		index[v] = len(index)
		low[v] = index[v]
		stack = append(stack, v)
		onStack[v] = true

		for _, w := range edges[v] {
			if _, seen := index[w]; !seen {
				connect(w)
				low[v] = min(low[v], low[w])
			} else if onStack[w] {
				low[v] = min(low[v], index[w])
			}
		}

		if low[v] != index[v] {
			return
		}
		for {
			w := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[w] = false
			result[w] = count
			if w == v {
				break
			}
		}
		count++
	}

	for _, v := range nodes {
		if _, seen := index[v]; !seen {
			connect(v)
		}
	}
	return result
}

type edge struct{ from, to *entry }

// order sorts the declarations of a file so that each one follows those it needs while loading.
// It also returns the references which no ordering can satisfy.
func (p *plan) order(f *tsFile) ([]*entry, map[edge]bool) {
	var res []*entry
	broken := map[edge]bool{}
	done := map[*entry]bool{}
	onStack := map[*entry]bool{}

	var visit func(e *entry)
	visit = func(e *entry) {
		onStack[e] = true
		for _, ref := range e.decl.Type.Refs() {
			target := p.entries[ref]
			// Objects defer their cyclic references with getters.
			if target.file != f || (e.isObject() && e.cycle == target.cycle) {
				continue
			}
			switch {
			case onStack[target]:
				broken[edge{e, target}] = true
			case !done[target]:
				visit(target)
			}
		}
		onStack[e] = false
		if !done[e] {
			done[e] = true
			res = append(res, e)
		}
	}

	for _, e := range f.entries {
		if !done[e] {
			visit(e)
		}
	}
	return res, broken
}

// nameFiles names each file after its package, adding parent directories to tell homonyms apart.
func nameFiles(files []*tsFile) {
	slices.SortFunc(files, func(a, b *tsFile) int { return strings.Compare(a.pkgPath, b.pkgPath) })

	short := map[string]int{}
	for _, f := range files {
		f.name = sanitize(f.entries[0].decl.PkgName)
		short[strings.ToLower(f.name)]++
	}

	used := map[string]bool{indexName: true}
	for _, f := range files {
		if short[strings.ToLower(f.name)] == 1 && !used[strings.ToLower(f.name)] {
			used[strings.ToLower(f.name)] = true
			continue
		}
		segments := strings.Split(f.pkgPath, "/")
		for k := 2; k <= len(segments); k++ {
			f.name = sanitize(strings.Join(segments[len(segments)-k:], "_"))
			if !used[strings.ToLower(f.name)] {
				break
			}
		}
		f.name = unique(f.name, func(s string) bool { return used[strings.ToLower(s)] })
		used[strings.ToLower(f.name)] = true
	}

	slices.SortFunc(files, func(a, b *tsFile) int { return strings.Compare(a.name, b.name) })
}

// nameEntries gives a TypeScript name to the declarations of a file, exported types first.
func nameEntries(f *tsFile) {
	slices.SortFunc(f.entries, func(a, b *entry) int {
		if a.decl.Exported != b.decl.Exported {
			if a.decl.Exported {
				return -1
			}
			return 1
		}
		if c := strings.Compare(a.decl.Name, b.decl.Name); c != 0 {
			return c
		}
		return strings.Compare(a.decl.ID, b.decl.ID)
	})

	used := map[string]bool{}
	for _, e := range f.entries {
		r, size := utf8.DecodeRuneInString(e.decl.Name)
		e.name = unique(string(unicode.ToUpper(r))+e.decl.Name[size:], func(s string) bool { return used[s] })
		used[e.name] = true
	}
}

// unique appends a number to name until it is not taken.
func unique(name string, taken func(string) bool) string {
	res := name
	for i := 2; taken(res); i++ {
		res = name + strconv.Itoa(i)
	}
	return res
}

// sanitize turns s into a name usable as a file name and as a TypeScript identifier.
func sanitize(s string) string {
	res := strings.Map(func(r rune) rune {
		if r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return '_'
	}, s)
	if res == "" || unicode.IsDigit([]rune(res)[0]) {
		res = "_" + res
	}
	return res
}
