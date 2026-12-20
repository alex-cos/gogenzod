package analyzer_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alex-cos/gogenzod/internal/analyzer"
	"github.com/alex-cos/gogenzod/internal/model"
)

const fixture = "../../testdata/fixture"

func analyze(t *testing.T) (map[string]*model.Decl, []string) {
	t.Helper()
	res, err := analyzer.Analyze(t.Context(), fixture, []string{"./api"}, analyzer.Options{})
	require.NoError(t, err)

	decls := map[string]*model.Decl{}
	for _, d := range res.Decls {
		decls[d.Name] = d
	}
	return decls, res.Warnings
}

func fields(d *model.Decl) map[string]model.Field {
	res := map[string]model.Field{}
	for _, f := range d.Type.Fields {
		res[f.Name] = f
	}
	return res
}

func TestAnalyzeFollowsDependencies(t *testing.T) {
	t.Parallel()
	decls, _ := analyze(t)

	assert.Equal(t, "example.com/money", decls["Amount"].PkgPath, "type of another module")
	assert.Equal(t, "example.com/fixture/common", decls["Audit"].PkgPath, "type of another package")
	assert.Equal(t, "example.com/fixture/common", decls["PageUser"].PkgPath, "generic instantiation")
	assert.Contains(t, decls, "PageInt")
	assert.NotContains(t, decls, "Page")
	assert.Equal(t, "Amount is a sum of money.", decls["Amount"].Doc)
}

func TestAnalyzeFields(t *testing.T) {
	t.Parallel()
	decls, _ := analyze(t)
	user := fields(decls["User"])

	assert.NotContains(t, user, "Secret")
	assert.NotContains(t, user, "internal")
	assert.Equal(t, "Hides Base.Name.", user["name"].Doc)

	tests := []struct {
		name     string
		kind     model.Kind
		optional bool
		nullable bool
	}{
		{name: "id", kind: model.Int},
		{name: "note", kind: model.String, optional: true}, // Embedded pointer.
		{name: "created_at", kind: model.DateTime},
		{name: "deleted_at", kind: model.DateTime, optional: true},
		{name: "age", kind: model.Uint},
		{name: "score", kind: model.Number, optional: true},
		{name: "code", kind: model.String},
		{name: "level", kind: model.String},
		{name: "manager", kind: model.Ref, nullable: true},
		{name: "friends", kind: model.Array, optional: true},
		{name: "avatar", kind: model.Base64, nullable: true},
		{name: "position", kind: model.Array},
		{name: "timeout", kind: model.Int},
		{name: "opaque", kind: model.Unknown},
	}
	for _, tt := range tests {
		f, ok := user[tt.name]
		require.True(t, ok, tt.name)
		assert.Equal(t, tt.kind, f.Type.Kind, tt.name)
		assert.Equal(t, tt.optional, f.Optional, tt.name)
		assert.Equal(t, tt.nullable, f.Type.Nullable, tt.name)
	}
}

func TestAnalyzeConstants(t *testing.T) {
	t.Parallel()
	decls, _ := analyze(t)

	assert.Equal(t, &model.Type{Kind: model.Enum, Values: []string{"active", "disabled"}}, decls["Status"].Type)
	assert.Equal(t, &model.Type{Kind: model.Literal, Values: []string{"1", "2"}}, decls["Priority"].Type)
}

func TestAnalyzeWarnings(t *testing.T) {
	t.Parallel()
	_, warnings := analyze(t)

	all := strings.Join(warnings, "\n")
	assert.Contains(t, all, "Hook.Callback")
	assert.Contains(t, all, "custom MarshalJSON")
}

func TestAnalyzeErrors(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"unknown package": "example.com/fixture/missing",
		"no struct":       "errors",
	}
	for name, pattern := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := analyzer.Analyze(t.Context(), fixture, []string{pattern}, analyzer.Options{})
			assert.Error(t, err)
		})
	}
}

func TestAnalyzeMarshalJSON(t *testing.T) {
	t.Parallel()
	decls, warnings := analyze(t)

	names := func(name string) []string {
		require.Contains(t, decls, name)
		var res []string
		for _, f := range decls[name].Type.Fields {
			assert.False(t, f.Optional, name+"."+f.Name)
			res = append(res, f.Name)
		}
		return res
	}
	assert.Equal(t, []string{"createdAt", "epoch", "ratio"}, names("Snapshot"), "anonymous struct")
	assert.Equal(t, []string{"name", "next", "epoch"}, names("Event"), "local alias type")
	assert.Equal(t, []string{"name", "next", "epoch"}, names("Envelope"), "promoted method")
	assert.NotContains(t, decls, "alias")
	assert.NotContains(t, decls, "Opaque", "its form cannot be deduced")

	all := strings.Join(warnings, "\n")
	assert.Contains(t, all, "api.Snapshot: MarshalJSON has a pointer receiver")
	assert.NotContains(t, all, "api.Event: MarshalJSON has a pointer receiver")
}
