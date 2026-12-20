// Package cli implements the gogenzod command line.
package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/alex-cos/gogenzod/internal/analyzer"
	"github.com/alex-cos/gogenzod/internal/config"
	"github.com/alex-cos/gogenzod/internal/generator"
)

// settings is what a generation needs, once the command line and the configuration file are merged.
type settings struct {
	dir       string // Directory from which the patterns are resolved.
	patterns  []string
	output    string
	tsVersion string
	options   analyzer.Options
}

// flags holds the values given on the command line.
type flags struct {
	config    string
	output    string
	tsVersion string
	mappings  []string
	options   analyzer.Options
}

// New returns the root command.
func New(version string) *cobra.Command {
	var f flags

	cmd := &cobra.Command{
		Use:   "gogenzod [flags] [<package>...]",
		Short: "Generate TypeScript Zod 4 schemas from Go structs",
		Long: "gogenzod generates a TypeScript file per Go package, holding the Zod 4 schemas of the\n" +
			"exported structs of the given packages and of every type they reference.\n\n" +
			"A package is a directory (./api, ./api/...) or a Go import path.\n\n" +
			"The settings may be written in a configuration file, " + config.DefaultFile + ", read from the current\n" +
			"directory. Its relative paths are resolved from its own directory, and the command line\n" +
			"has priority over it.",
		Example: "  gogenzod --ts 6 --output ./ts/types ./api\n" +
			"  gogenzod --output ./ts/types --exclude \"History,*DTO\" ./api\n" +
			"  gogenzod --output ./ts/types --map \"com.Money=z.string()\" ./api\n" +
			"  gogenzod --config ./web/" + config.DefaultFile,
		Version:      version,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := resolve(cmd, args, &f)
			if err != nil {
				return err
			}
			return run(cmd, s)
		},
	}
	cmd.Flags().StringVarP(&f.config, "config", "c", "", "configuration file (default "+config.DefaultFile+
		", if present)")
	cmd.Flags().StringVarP(&f.output, "output", "o", "", "directory of the generated files")
	cmd.Flags().StringVar(&f.tsVersion, "ts", "6", "targeted TypeScript version")
	cmd.Flags().StringSliceVarP(&f.options.Exclude, "exclude", "x", nil,
		"types not to generate: Name, package.Name or import/path.Name, with * wildcards\n"+
			"(comma separated, repeatable)")
	// Not a StringSlice: a schema may hold commas.
	cmd.Flags().StringArrayVarP(&f.mappings, "map", "m", nil,
		"schema imposed on a type, as \"Type=expression\", such as \"com.Money=z.string()\"\n"+
			"(repeatable)")
	cmd.Flags().BoolVar(&f.options.NoValidate, "no-validate", false,
		"ignore the validate tags: the schemas only describe the JSON written by Go")
	return cmd
}

// loadConfig reads the named configuration file, or the default one if it exists.
// It returns an empty configuration when there is none.
func loadConfig(cmd *cobra.Command, name string) (*config.Config, error) {
	if name != "" {
		return config.Load(name)
	}
	cfg, err := config.Load(config.DefaultFile)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &config.Config{}, nil
	case err != nil:
		return nil, err
	}
	cmd.PrintErrln("using", config.DefaultFile)
	return cfg, nil
}

// resolve completes the command line with the configuration file.
func resolve(cmd *cobra.Command, args []string, f *flags) (*settings, error) {
	cfg, err := loadConfig(cmd, f.config)
	if err != nil {
		return nil, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("working directory: %w", err)
	}

	s := &settings{dir: cwd, patterns: args, output: f.output, tsVersion: f.tsVersion, options: f.options}
	if len(args) == 0 && len(cfg.Packages) > 0 {
		s.dir, s.patterns = cfg.Dir, cfg.Packages
	}
	changed := cmd.Flags().Changed
	if !changed("output") && cfg.Output != "" {
		s.output = cfg.Output
		if !filepath.IsAbs(s.output) {
			s.output = filepath.Join(cfg.Dir, s.output)
		}
	}
	if !changed("ts") && cfg.TS != "" {
		s.tsVersion = cfg.TS
	}
	if !changed("exclude") {
		s.options.Exclude = cfg.Exclude
	}
	if !changed("no-validate") {
		s.options.NoValidate = cfg.NoValidate
	}

	if s.options.Map, err = mergeMappings(cfg.Map, f.mappings); err != nil {
		return nil, err
	}

	switch {
	case len(s.patterns) == 0:
		return nil, errors.New("no package: give one as argument or in the configuration file")
	case s.output == "":
		return nil, errors.New("no output directory: use --output or the configuration file")
	}
	return s, nil
}

// mergeMappings adds the mappings of the command line to those of the file, replacing the ones
// of the same type.
func mergeMappings(file map[string]string, args []string) (map[string]string, error) {
	res := map[string]string{}
	maps.Copy(res, file)
	for _, arg := range args {
		pattern, expr, ok := strings.Cut(arg, "=")
		if !ok || strings.TrimSpace(pattern) == "" {
			return nil, fmt.Errorf("invalid mapping %q: expected \"Type=expression\"", arg)
		}
		res[strings.TrimSpace(pattern)] = expr
	}
	return res, nil
}

func run(cmd *cobra.Command, s *settings) error {
	version, err := generator.ParseTSVersion(s.tsVersion)
	if err != nil {
		return err
	}
	analysis, err := analyzer.Analyze(cmd.Context(), s.dir, s.patterns, s.options)
	if err != nil {
		return err
	}
	out, err := generator.Generate(analysis.Decls, version)
	if err != nil {
		return err
	}
	if err := generator.Write(s.output, out.Files); err != nil {
		return err
	}

	for _, w := range append(analysis.Warnings, out.Warnings...) {
		cmd.PrintErrln("warning:", w)
	}
	cmd.PrintErrf("%d types written to %d files in %s\n", len(analysis.Decls), len(out.Files), s.output)
	return nil
}
