// Package analyzer reads Go packages and describes their structs, following every referenced type.
package analyzer

import (
	"context"
	"errors"
	"fmt"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/alex-cos/gogenzod/internal/model"
)

// Result is the outcome of an analysis.
type Result struct {
	Decls    []*model.Decl // Sorted by ID.
	Warnings []string      // Sorted, without duplicates.
}

const maxLoadErrors = 10

// packageIndex holds packages by import path.
type packageIndex map[string]*packages.Package

// Options tune an analysis.
type Options struct {
	// Exclude lists patterns of types which are not generated: the values of these types
	// are described as unknown.
	Exclude []string
	// Map imposes a schema, written in TypeScript, on the types matching a pattern.
	Map map[string]string
	// NoValidate ignores the "validate" tags: only the JSON form of the types is described.
	NoValidate bool
}

// Analyze loads the packages matching the patterns and describes their exported structs.
//
// A pattern is either a directory ("./api", "./api/...") or a Go import path.
// Relative paths and import paths are resolved from dir.
func Analyze(ctx context.Context, dir string, patterns []string, opts Options) (*Result, error) {
	excluded, err := newTypePatterns("exclusion", opts.Exclude)
	if err != nil {
		return nil, err
	}
	mapped, err := newMappings(opts.Map)
	if err != nil {
		return nil, err
	}
	roots, all, err := load(ctx, dir, patterns)
	if err != nil {
		return nil, err
	}

	a := newAnalyzer(all)
	a.excluded = excluded
	a.mapped = mapped
	a.noValidate = opts.NoValidate
	for _, pkg := range roots {
		a.addPackage(pkg)
	}
	if len(a.decls) == 0 {
		return nil, fmt.Errorf("no exported struct found in %s", strings.Join(patterns, " "))
	}
	for _, p := range excluded.unused() {
		a.warnf("exclusion %q matches no type found in the analyzed packages", p)
	}
	for _, p := range mapped.patterns.unused() {
		a.warnf("mapping %q matches no type found in the analyzed packages", p)
	}
	return a.result(), nil
}

// load returns the packages matching the patterns, and every package of the dependency graph by path.
func load(ctx context.Context, dir string, patterns []string) ([]*packages.Package, packageIndex, error) {
	var roots []*packages.Package
	all := packageIndex{}
	seen := map[string]bool{}

	for _, pattern := range patterns {
		loadDir, loadPattern := resolvePattern(dir, pattern)
		cfg := &packages.Config{
			Context: ctx,
			Dir:     loadDir,
			Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
				packages.NeedTypes | packages.NeedImports | packages.NeedDeps |
				packages.NeedTypesInfo,
		}
		pkgs, err := packages.Load(cfg, loadPattern)
		if err != nil {
			return nil, nil, fmt.Errorf("load %q: %w", pattern, err)
		}
		if len(pkgs) == 0 {
			return nil, nil, fmt.Errorf("no package matches %q", pattern)
		}
		if err := loadErrors(pkgs); err != nil {
			return nil, nil, fmt.Errorf("load %q: %w", pattern, err)
		}

		packages.Visit(pkgs, nil, func(p *packages.Package) {
			all[p.PkgPath] = p
		})
		for _, p := range pkgs {
			if !seen[p.PkgPath] {
				seen[p.PkgPath] = true
				roots = append(roots, p)
			}
		}
	}

	slices.SortFunc(roots, func(a, b *packages.Package) int { return strings.Compare(a.PkgPath, b.PkgPath) })
	return roots, all, nil
}

// resolvePattern turns a directory pattern into a pattern relative to that directory,
// so that a directory holding its own module can be analyzed from anywhere.
func resolvePattern(dir, pattern string) (string, string) {
	path, recursive := strings.CutSuffix(filepath.ToSlash(pattern), "/...")
	full := filepath.FromSlash(path)
	if !filepath.IsAbs(full) {
		full = filepath.Join(dir, full)
	}
	if info, err := os.Stat(full); err != nil || !info.IsDir() {
		return dir, pattern
	}
	if recursive {
		return full, "./..."
	}
	return full, "."
}

func loadErrors(pkgs []*packages.Package) error {
	var errs []error
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		for _, e := range p.Errors {
			if len(errs) < maxLoadErrors {
				errs = append(errs, e)
			}
		}
	})
	return errors.Join(errs...)
}

// addPackage describes every exported struct of the package.
func (a *analyzer) addPackage(pkg *packages.Package) {
	scope := pkg.Types.Scope()
	for _, name := range scope.Names() { // Names are sorted.
		obj, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || !obj.Exported() {
			continue
		}
		named, ok := types.Unalias(obj.Type()).(*types.Named)
		if !ok {
			continue
		}
		// An imposed schema takes precedence over an exclusion, and over the definition of the type.
		_, excluded := a.excluded.match(named)
		_, mapped := a.mapped.match(named)
		if excluded && !mapped {
			continue
		}
		if _, isStruct := named.Underlying().(*types.Struct); !isStruct {
			continue
		}
		if named.TypeParams().Len() > 0 && named.TypeArgs().Len() == 0 {
			a.warnf("%s.%s: generic type skipped, only its instantiations used by other types are generated",
				pkg.PkgPath, name)
			continue
		}
		custom := !mapped && (hasMarshaler(named, "MarshalJSON") || hasMarshaler(named, "MarshalText"))
		if custom && (!hasMarshaler(named, "MarshalJSON") || a.marshaledType(named) == nil) {
			if _, known := wellKnown[pkg.PkgPath+"."+name]; !known {
				a.warnf("%s.%s: type with a custom marshaler whose JSON form cannot be deduced, "+
					"no schema declared for it", pkg.PkgPath, name)
			}
			continue
		}
		a.typeOf(named, pkg.PkgPath+"."+name)
	}
}
