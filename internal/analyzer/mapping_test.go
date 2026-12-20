package analyzer_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alex-cos/gogenzod/internal/analyzer"
	"github.com/alex-cos/gogenzod/internal/model"
)

func custom(expr string) *model.Type { return &model.Type{Kind: model.Custom, Expr: expr} }

func TestAnalyzeMap(t *testing.T) {
	t.Parallel()
	res, err := analyzer.Analyze(t.Context(), fixture, []string{"./api"}, analyzer.Options{
		Map: map[string]string{
			"Opaque":         " z.string().min(1) ", // Its MarshalJSON cannot be read.
			"time.Time":      "z.coerce.date()",     // Instead of a well known type.
			"Hook":           "z.url()",             // Root struct.
			"api.Nodes":      "z.array(z.unknown())",
			"money.*":        "z.any()",
			"money.Currency": "z.string().length(3)", // More precise than "money.*".
			"UserID":         "z.string().min(1)",    // Only used as a map key.
			"Missing":        "z.string()",
		},
		Exclude: []string{"Opaque"}, // The mapping wins.
	})
	require.NoError(t, err)

	decls := map[string]*model.Decl{}
	for _, d := range res.Decls {
		decls[d.Name] = d
	}
	assert.Equal(t, custom("z.string().min(1)"), decls["Opaque"].Type)
	assert.Equal(t, custom("z.url()"), decls["Hook"].Type)
	assert.Equal(t, custom("z.string().length(3)"), decls["Currency"].Type)
	assert.Equal(t, custom("z.any()"), decls["Amount"].Type)
	assert.Equal(t, "time", decls["Time"].PkgPath)

	user := fields(decls["User"])
	assert.Equal(t, model.Ref, user["opaque"].Type.Kind)
	assert.Equal(t, model.Ref, user["created_at"].Type.Kind)
	assert.Equal(t, model.Ref, user["by_id"].Type.Key.Kind, "the schema applies to keys")
	assert.Equal(t, custom("z.string().min(1)"), decls["UserID"].Type)
	assert.True(t, fields(decls["Node"])["children"].Type.Nullable, "a nil slice is still null")

	all := strings.Join(res.Warnings, "\n")
	assert.Contains(t, all, `mapping "Missing" matches no type`)
	assert.NotContains(t, all, `mapping "money.*"`)
	assert.NotContains(t, all, `exclusion "Opaque"`)
	assert.NotContains(t, all, "api.Opaque", "no warning about a type whose schema is given")
}

func TestAnalyzeMapErrors(t *testing.T) {
	t.Parallel()
	tests := map[string]map[string]string{
		"invalid mapping pattern": {"[": "z.string()"},
		"has no schema":           {"User": "  "},
	}
	for message, mapping := range tests {
		_, err := analyzer.Analyze(t.Context(), fixture, []string{"./api"}, analyzer.Options{Map: mapping})

		assert.ErrorContains(t, err, message)
	}
}
