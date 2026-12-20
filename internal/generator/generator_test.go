package generator_test

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alex-cos/gogenzod/internal/analyzer"
	"github.com/alex-cos/gogenzod/internal/generator"
	"github.com/alex-cos/gogenzod/internal/model"
)

// Run "go test ./internal/generator -update" to rewrite the golden files after a deliberate change.
var update = flag.Bool("update", false, "rewrite the golden files")

const golden = "../../testdata/golden"

func TestGenerateGolden(t *testing.T) {
	t.Parallel()
	res, err := analyzer.Analyze(t.Context(), "../../testdata/fixture", []string{"./api"}, analyzer.Options{})
	require.NoError(t, err)

	out, err := generator.Generate(res.Decls, generator.TS6)
	require.NoError(t, err)

	if *update {
		require.NoError(t, generator.Write(golden, out.Files))
	}

	var names []string
	for _, f := range out.Files {
		names = append(names, f.Name)
		want, err := os.ReadFile(filepath.Join(golden, f.Name))
		require.NoError(t, err)
		assert.Equal(t, strings.ReplaceAll(string(want), "\r\n", "\n"), string(f.Content), f.Name)
	}
	assert.Equal(t, []string{"api.ts", "common.ts", "money.ts", "index.ts"}, names)
}

func object(fields ...model.Field) *model.Type {
	return &model.Type{Kind: model.Object, Fields: fields}
}

func ref(id string) *model.Type { return &model.Type{Kind: model.Ref, Ref: id} }

func array(elem *model.Type) *model.Type { return &model.Type{Kind: model.Array, Elem: elem} }

func decl(pkgPath, name string, t *model.Type) *model.Decl {
	return &model.Decl{
		ID:       pkgPath + "." + name,
		PkgPath:  pkgPath,
		PkgName:  pkgPath[strings.LastIndex(pkgPath, "/")+1:],
		Name:     name,
		Exported: true,
		Type:     t,
	}
}

func contents(t *testing.T, decls ...*model.Decl) (map[string]string, []string) {
	t.Helper()
	out, err := generator.Generate(decls, generator.TS6)
	require.NoError(t, err)

	res := map[string]string{}
	for _, f := range out.Files {
		res[f.Name] = string(f.Content)
	}
	return res, out.Warnings
}

func TestGenerateHomonyms(t *testing.T) {
	t.Parallel()
	files, _ := contents(t,
		decl("a/models", "User", object(model.Field{Name: "other", Type: ref("b/models.User")})),
		decl("b/models", "User", object()),
		decl("c/index", "Entry", object()),
	)

	require.Contains(t, files, "a_models.ts", "homonyms are both prefixed")
	require.Contains(t, files, "b_models.ts")
	require.Contains(t, files, "c_index.ts", "index.ts is reserved")
	assert.Contains(t, files["a_models.ts"], `import { UserSchema as B_modelsUserSchema } from "./b_models";`)
	assert.Contains(t, files["a_models.ts"], "other: B_modelsUserSchema,")
}

func TestGenerateOrdersDeclarations(t *testing.T) {
	t.Parallel()
	files, _ := contents(t,
		decl("p", "A", object(model.Field{Name: "z", Type: ref("p.Z")})),
		decl("p", "Z", object()),
	)

	ts := files["p.ts"]
	assert.Less(t, strings.Index(ts, "const ZSchema"), strings.Index(ts, "const ASchema"))
}

func TestGenerateLazyAcrossCyclicFiles(t *testing.T) {
	t.Parallel()
	files, warnings := contents(t,
		decl("a", "List", array(ref("b.Item"))),
		decl("a", "Leaf", object()),
		decl("b", "Item", object(model.Field{Name: "leaf", Type: ref("a.Leaf")})),
	)

	assert.Empty(t, warnings)
	assert.Contains(t, files["a.ts"], "z.array(z.lazy(() => ItemSchema))")
	assert.Contains(t, files["b.ts"], "get leaf(): typeof LeafSchema {")
}

func TestGenerateImpossibleRecursion(t *testing.T) {
	t.Parallel()
	files, warnings := contents(t, decl("p", "Tree", array(ref("p.Tree"))))

	assert.Contains(t, files["p.ts"], "export const TreeSchema = z.array(z.unknown());")
	assert.Len(t, warnings, 1)
}

func TestGenerateUnknownReference(t *testing.T) {
	t.Parallel()
	_, err := generator.Generate([]*model.Decl{decl("p", "A", ref("p.Missing"))}, generator.TS6)

	assert.Error(t, err)
}

func TestGenerateQuoting(t *testing.T) {
	t.Parallel()
	d := decl("p", "A", object(model.Field{Name: "a-b<c>", Type: &model.Type{Kind: model.Bool}}))
	d.Doc = "Ends */ early."
	files, _ := contents(t, d)

	assert.Contains(t, files["p.ts"], `"a-b<c>": z.boolean(),`)
	assert.Contains(t, files["p.ts"], `/** Ends *\/ early. */`)
}

func TestParseTSVersion(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"6", "6.0", " 6.0.3 "} {
		v, err := generator.ParseTSVersion(s)
		require.NoError(t, err, s)
		assert.Equal(t, generator.TS6, v, s)
	}
	for _, s := range []string{"", "5", "7", "six"} {
		_, err := generator.ParseTSVersion(s)
		assert.Error(t, err, s)
	}
}
