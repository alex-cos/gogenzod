// Package generator writes the TypeScript files holding the Zod 4 schemas of a set of declarations.
package generator

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/alex-cos/gogenzod/internal/model"
)

// TSVersion is the major version of TypeScript targeted by the generated code.
type TSVersion int

// TS6 is TypeScript 6.
const TS6 TSVersion = 6

// supportedVersions lists the accepted versions. They all produce the same code for now.
var supportedVersions = []TSVersion{TS6}

// ParseTSVersion reads a version such as "6" or "6.0".
func ParseTSVersion(s string) (TSVersion, error) {
	major, _, _ := strings.Cut(strings.TrimSpace(s), ".")
	n, err := strconv.Atoi(major)
	if err != nil || !slices.Contains(supportedVersions, TSVersion(n)) {
		return 0, fmt.Errorf("unsupported TypeScript version %q (supported: %v)", s, supportedVersions)
	}
	return TSVersion(n), nil
}

// File is a generated file.
type File struct {
	Name    string
	Content []byte
}

// Output is the outcome of a generation.
type Output struct {
	Files    []File // One per Go package, followed by index.ts.
	Warnings []string
}

// Generate renders the declarations.
func Generate(decls []*model.Decl, version TSVersion) (*Output, error) {
	if !slices.Contains(supportedVersions, version) {
		return nil, fmt.Errorf("unsupported TypeScript version %d (supported: %v)", version, supportedVersions)
	}
	p, err := newPlan(decls)
	if err != nil {
		return nil, err
	}

	out := &Output{}
	for _, f := range p.files {
		order, broken := p.order(f)
		r := newRenderer(p, f, broken)
		out.Files = append(out.Files, File{Name: f.name + ".ts", Content: r.file(order)})
		out.Warnings = append(out.Warnings, r.warnings...)
	}
	out.Files = append(out.Files, File{Name: indexName + ".ts", Content: renderIndex(p.files)})
	return out, nil
}

// Write stores the files in dir, which is created if needed. Other files of dir are left untouched.
func Write(dir string, files []File) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.Name), f.Content, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", f.Name, err)
		}
	}
	return nil
}
