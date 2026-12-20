package analyzer_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alex-cos/gogenzod/internal/analyzer"
	"github.com/alex-cos/gogenzod/internal/model"
)

func TestValidatePresence(t *testing.T) {
	t.Parallel()
	decls, _ := analyze(t)
	signup := fields(decls["Signup"])

	tests := []struct {
		name     string
		optional bool
		nullable bool
	}{
		{name: "nick"},                  // "required" overrides the "omitempty" of json.
		{name: "phone", nullable: true}, // "omitempty" skips a nil pointer.
		{name: "score"},                 // "required" refuses a nil pointer.
		{name: "roles"},                 // "min=1" refuses a nil slice.
		{name: "emails", nullable: true},
		{name: "address"},
		{name: "aliases", nullable: true},
	}
	for _, tt := range tests {
		f := signup[tt.name]
		assert.Equal(t, tt.optional, f.Optional, tt.name)
		assert.Equal(t, tt.nullable, f.Type.Nullable, tt.name)
	}
}

func TestValidateConstraints(t *testing.T) {
	t.Parallel()
	decls, _ := analyze(t)
	signup := fields(decls["Signup"])

	assert.Equal(t, &model.Type{Kind: model.String, Format: "email"}, signup["email"].Type)
	assert.Equal(t, []model.Check{{Op: model.MinLen, Value: "2"}, {Op: model.MaxLen, Value: "20"}},
		signup["name"].Type.Checks)
	assert.Equal(t, `""`, signup["backup"].Type.Zero)
	assert.Equal(t, `""`, signup["accent"].Type.Zero, "an enum without the zero value")
	assert.Empty(t, signup["color"].Type.Checks, "the enum already refuses the zero value")
	assert.Equal(t, []string{"user", "admin", "super admin"}, signup["kind"].Type.Values)
	assert.Equal(t, model.Union, signup["host"].Type.Kind)
	assert.Equal(t, []model.Check{{Op: model.Min, Value: "1000000000"}, {Op: model.Max, Value: "60000000000"}},
		signup["delay"].Type.Checks, "durations")
	assert.Equal(t, []string{"true"}, signup["accepted"].Type.Values)
	assert.Equal(t, model.Array, signup["labels"].Type.Kind, "a named slice with dive is described in place")
	assert.Equal(t, model.Ref, signup["limited"].Type.Kind)
	assert.Equal(t, "email", signup["aliases"].Type.Key.Format)
	assert.False(t, signup["aliases"].Type.Elem.Nullable)
}

func TestValidateWarnings(t *testing.T) {
	t.Parallel()
	_, warnings := analyze(t)

	all := strings.Join(warnings, "\n")
	assert.Contains(t, all, `Signup.Confirm: validate rule "eqfield=Password" is not translated`)
	assert.Contains(t, all, `Signup.Custom: validate rule "is-cool" is not translated`)
	assert.NotContains(t, all, "Signup.Skipped")
}

func TestValidateDisabled(t *testing.T) {
	t.Parallel()
	res, err := analyzer.Analyze(t.Context(), fixture, []string{"./api"}, analyzer.Options{NoValidate: true})
	require.NoError(t, err)

	decls := map[string]*model.Decl{}
	for _, d := range res.Decls {
		decls[d.Name] = d
	}
	signup := fields(decls["Signup"])

	assert.Equal(t, &model.Type{Kind: model.String}, signup["email"].Type)
	assert.True(t, signup["nick"].Optional, "the omitempty of json applies")
	assert.True(t, signup["score"].Type.Nullable, "a pointer may be nil")
	assert.True(t, signup["roles"].Type.Nullable, "a slice may be nil")
	assert.Equal(t, model.Ref, signup["color"].Type.Kind)
	assert.NotContains(t, strings.Join(res.Warnings, "\n"), "validate rule")
}
