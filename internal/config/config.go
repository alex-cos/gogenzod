// Package config reads the configuration file of gogenzod.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"
)

// DefaultFile is the file read from the current directory when none is named.
const DefaultFile = "gogenzod.yaml"

// Config holds the settings of a generation. Its relative paths are resolved from Dir.
type Config struct {
	Packages   []string          `yaml:"packages"`
	Output     string            `yaml:"output"`
	TS         string            `yaml:"ts"`
	Exclude    []string          `yaml:"exclude"`
	Map        map[string]string `yaml:"map"`
	NoValidate bool              `yaml:"no-validate"`

	Dir string `yaml:"-"` // Directory of the file.
}

// Load reads a configuration file. A key it does not know is an error, so that a typo is not ignored.
func Load(path string) (*Config, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read configuration: %w", err)
	}

	cfg := &Config{}
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)
	if err := decoder.Decode(cfg); err != nil && !errors.Is(err, io.EOF) { // EOF: the file is empty.
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}

	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("locate %s: %w", path, err)
	}
	cfg.Dir = filepath.Dir(abs)
	return cfg, nil
}
