package cli_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const source = `package api

type Status string

const Active Status = "active"

type User struct {
	Email  string ` + "`json:\"email\" validate:\"email\"`" + `
	Status Status ` + "`json:\"status\"`" + `
}

type Secret struct{}
`

const fullConfig = `# Every key.
packages: [./api]
output: web/types
ts: 6
exclude: [Secret]
no-validate: true
`

func write(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

// project creates a Go module with a configuration file, and returns its directory.
func project(t *testing.T, config string) string {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "go.mod"), "module example.com/project\n\ngo 1.24\n")
	write(t, filepath.Join(dir, "api", "api.go"), source)
	write(t, filepath.Join(dir, "gogenzod.yaml"), config)
	return dir
}

func read(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(content)
}

// The paths of the file are resolved from its directory, not from the current one.
func TestConfigFile(t *testing.T) {
	t.Parallel()
	dir := project(t, fullConfig)

	out, err := execute(t.Context(), "--config", filepath.Join(dir, "gogenzod.yaml"))

	require.NoError(t, err, out)
	ts := read(t, filepath.Join(dir, "web", "types", "api.ts"))
	assert.Contains(t, ts, "email: z.string(),", "no-validate")
	assert.NotContains(t, ts, "SecretSchema", "exclude")
}

func TestConfigFlagsHavePriority(t *testing.T) {
	t.Parallel()
	dir := project(t, fullConfig)
	output := t.TempDir()

	out, err := execute(t.Context(), "-c", filepath.Join(dir, "gogenzod.yaml"),
		"--output", output, "--no-validate=false", "--exclude", "Status")

	require.NoError(t, err, out)
	ts := read(t, filepath.Join(output, "api.ts"))
	assert.Contains(t, ts, "email: z.email(),")
	assert.Contains(t, ts, "status: z.unknown(),")
	assert.Contains(t, ts, "SecretSchema", "the list of the command line replaces the one of the file")
	assert.NoDirExists(t, filepath.Join(dir, "web"))
}

func TestConfigDefaultFile(t *testing.T) {
	dir := project(t, fullConfig)
	t.Chdir(dir)

	out, err := execute(t.Context())

	require.NoError(t, err, out)
	assert.Contains(t, out, "using gogenzod.yaml")
	assert.FileExists(t, filepath.Join(dir, "web", "types", "api.ts"))
}

func TestConfigErrors(t *testing.T) {
	t.Parallel()
	tests := map[string]struct{ config, message string }{
		"unknown key":         {"packages: [./api]\noutput: ts\nexcluded: [Secret]\n", "excluded"},
		"invalid yaml":        {"packages: [\n", "parse"},
		"unsupported version": {"packages: [./api]\noutput: ts\nts: 5\n", "unsupported TypeScript version"},
		"no output":           {"packages: [./api]\n", "no output directory"},
		"no package":          {"output: ts\n", "no package"},
		"empty file":          {"", "no package"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := project(t, tt.config)

			_, err := execute(t.Context(), "-c", filepath.Join(dir, "gogenzod.yaml"))

			assert.ErrorContains(t, err, tt.message)
		})
	}

	_, err := execute(t.Context(), "-c", "missing.yaml")
	assert.ErrorContains(t, err, "read configuration")
}

func TestConfigMap(t *testing.T) {
	t.Parallel()
	dir := project(t, `packages: [./api]
output: ts
map:
  Status: z.string().min(1)
  Secret: "z.object({ a: z.string() })"
`)

	out, err := execute(t.Context(), "-c", filepath.Join(dir, "gogenzod.yaml"),
		"--map", "api.Status=z.never()", "-m", `Secret=z.enum(["a", "b"])`)

	require.NoError(t, err, out)
	ts := read(t, filepath.Join(dir, "ts", "api.ts"))
	// "Status" and "api.Status" are two patterns: the most precise one, the longest, wins.
	assert.Contains(t, ts, "export const StatusSchema = z.never();")
	assert.Contains(t, ts, `export const SecretSchema = z.enum(["a", "b"]);`, "a flag replaces the file")

	for _, arg := range []string{"Status", "=z.string()"} {
		_, err = execute(t.Context(), "-c", filepath.Join(dir, "gogenzod.yaml"), "--map", arg)
		assert.ErrorContains(t, err, "invalid mapping", arg)
	}
}
