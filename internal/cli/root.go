// Package cli implements the gogenzod command line.
package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/alex-cos/gogenzod/internal/analyzer"
	"github.com/alex-cos/gogenzod/internal/generator"
)

// New returns the root command.
func New(version string) *cobra.Command {
	var output, tsVersion string
	var opts analyzer.Options

	cmd := &cobra.Command{
		Use:   "gogenzod [flags] <package>...",
		Short: "Generate TypeScript Zod 4 schemas from Go structs",
		Long: "gogenzod generates a TypeScript file per Go package, holding the Zod 4 schemas of the\n" +
			"exported structs of the given packages and of every type they reference.\n\n" +
			"A package is a directory (./api, ./api/...) or a Go import path.",
		Example: "  gogenzod --ts 6 --output ./ts/types ./api\n" +
			"  gogenzod --output ./ts/types --exclude \"History,*DTO\" ./api",
		Version:      version,
		Args:         cobra.MinimumNArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd, args, output, tsVersion, opts)
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "", "directory of the generated files (required)")
	cmd.Flags().StringVar(&tsVersion, "ts", "6", "targeted TypeScript version")
	cmd.Flags().StringSliceVarP(&opts.Exclude, "exclude", "x", nil,
		"types not to generate: Name, package.Name or import/path.Name, with * wildcards\n"+
			"(comma separated, repeatable)")
	cmd.Flags().BoolVar(&opts.NoValidate, "no-validate", false,
		"ignore the validate tags: the schemas only describe the JSON written by Go")
	if err := cmd.MarkFlagRequired("output"); err != nil {
		panic(err) // The flag is declared above.
	}
	return cmd
}

func run(cmd *cobra.Command, patterns []string, output, tsVersion string, opts analyzer.Options) error {
	version, err := generator.ParseTSVersion(tsVersion)
	if err != nil {
		return err
	}
	dir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("working directory: %w", err)
	}

	analysis, err := analyzer.Analyze(cmd.Context(), dir, patterns, opts)
	if err != nil {
		return err
	}
	out, err := generator.Generate(analysis.Decls, version)
	if err != nil {
		return err
	}
	if err := generator.Write(output, out.Files); err != nil {
		return err
	}

	for _, w := range append(analysis.Warnings, out.Warnings...) {
		cmd.PrintErrln("warning:", w)
	}
	cmd.PrintErrf("%d types written to %d files in %s\n", len(analysis.Decls), len(out.Files), output)
	return nil
}
