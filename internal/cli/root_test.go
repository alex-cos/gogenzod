package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alex-cos/gogenzod/internal/cli"
)

const api = "../../testdata/fixture/api"

func execute(ctx context.Context, args ...string) (string, error) {
	var out bytes.Buffer
	cmd := cli.New("test")
	cmd.SetArgs(args)
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	err := cmd.ExecuteContext(ctx)
	return out.String(), err
}

func TestCommand(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "ts", "types")

	out, err := execute(t.Context(), "--ts", "6", "--output", dir, api)

	require.NoError(t, err, out)
	assert.Contains(t, out, "warning:")
	for _, name := range []string{"api.ts", "common.ts", "money.ts", "index.ts"} {
		assert.FileExists(t, filepath.Join(dir, name))
	}
}

func TestCommandErrors(t *testing.T) {
	t.Parallel()
	tests := map[string][]string{
		"no package":          {"--output", "unused"},
		"no output":           {api},
		"unsupported version": {"--ts", "5", "--output", "unused", api},
		"unknown package":     {"--output", "unused", "./missing"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := execute(t.Context(), args...)
			assert.Error(t, err)
		})
	}
}

func TestCommandExclude(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	out, err := execute(t.Context(), "--output", dir, "--exclude", "Status,Node", "-x", "money.*", api)

	require.NoError(t, err, out)
	content, err := os.ReadFile(filepath.Join(dir, "api.ts"))
	require.NoError(t, err)
	assert.NotContains(t, string(content), "StatusSchema")
	assert.NotContains(t, string(content), "const NodeSchema ")
	assert.Contains(t, string(content), "status: z.unknown(),")
	assert.NoFileExists(t, filepath.Join(dir, "money.ts"))
}

func TestCommandNoValidate(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	out, err := execute(t.Context(), "--output", dir, "--no-validate", api)

	require.NoError(t, err, out)
	content, err := os.ReadFile(filepath.Join(dir, "api.ts"))
	require.NoError(t, err)
	assert.Contains(t, string(content), "email: z.string(),")
	assert.NotContains(t, string(content), "z.email()")
}
