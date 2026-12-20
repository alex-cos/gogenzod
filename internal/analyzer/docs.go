package analyzer

import (
	"go/ast"
	"go/token"
	"strings"

	"golang.org/x/tools/go/packages"
)

// doc returns the comment of the type or struct field declared at pos.
func (a *analyzer) doc(pkgPath string, pos token.Pos) string {
	index, ok := a.docs[pkgPath]
	if !ok {
		index = indexDocs(a.pkgs[pkgPath])
		a.docs[pkgPath] = index
	}
	return index[pos]
}

// indexDocs maps the position of each type and field name of a package to its comment.
func indexDocs(pkg *packages.Package) map[token.Pos]string {
	index := map[token.Pos]string{}
	if pkg == nil {
		return index
	}
	add := func(name *ast.Ident, groups ...*ast.CommentGroup) {
		for _, g := range groups {
			if text := strings.TrimSpace(g.Text()); text != "" {
				index[name.Pos()] = text
				return
			}
		}
	}

	for _, file := range pkg.Syntax {
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.GenDecl:
				indexTypes(n, add)
			case *ast.Field:
				for _, name := range n.Names {
					add(name, n.Doc, n.Comment)
				}
			}
			return true
		})
	}
	return index
}

// indexTypes reads the comments of the types of a declaration.
func indexTypes(decl *ast.GenDecl, add func(*ast.Ident, ...*ast.CommentGroup)) {
	for _, spec := range decl.Specs {
		ts, ok := spec.(*ast.TypeSpec)
		if !ok {
			continue
		}
		// The comment above a lone type belongs to it, the one above a group does not.
		if len(decl.Specs) == 1 {
			add(ts.Name, ts.Doc, decl.Doc)
		} else {
			add(ts.Name, ts.Doc, ts.Comment)
		}
	}
}
