package analyzer_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alex-cos/gogenzod/internal/analyzer"
	"github.com/alex-cos/gogenzod/internal/model"
)

func TestAnalyzeExclude(t *testing.T) {
	t.Parallel()
	res, err := analyzer.Analyze(t.Context(), fixture, []string{"./api"},
		analyzer.Options{Exclude: []string{
			"Base", "money.Currency", "example.com/fixture/api.Sta*", "common.Page", "Hook", "Missing",
		}})
	require.NoError(t, err)

	decls := map[string]*model.Decl{}
	for _, d := range res.Decls {
		decls[d.Name] = d
	}
	for _, name := range []string{"Base", "Currency", "Status", "PageUser", "PageInt", "Hook"} {
		assert.NotContains(t, decls, name)
	}

	user := fields(decls["User"])
	assert.Equal(t, model.Unknown, user["status"].Type.Kind)
	assert.Equal(t, model.Unknown, fields(decls["Amount"])["currency"].Type.Kind)
	assert.Equal(t, model.String, user["wallets"].Type.Key.Kind, "a key stays a string")
	assert.Equal(t, model.Int, user["id"].Type.Kind, "promoted from the excluded embedded struct")
	assert.Equal(t, model.Unknown, fields(decls["Search"])["results"].Type.Kind, "generic instantiation")

	all := strings.Join(res.Warnings, "\n")
	assert.Contains(t, all, `exclusion "Missing" matches no type`)
	assert.NotContains(t, all, `exclusion "Base"`)
	assert.NotContains(t, all, "Hook.Callback", "an excluded type is not analyzed")
}

func TestAnalyzeExcludeInvalidPattern(t *testing.T) {
	t.Parallel()
	_, err := analyzer.Analyze(t.Context(), fixture, []string{"./api"}, analyzer.Options{Exclude: []string{"["}})

	assert.ErrorContains(t, err, "invalid exclusion pattern")
}
