package wpmjson

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"go.wpm.so/cli/pkg/atomicwriter"
	"go.wpm.so/cli/pkg/pm"
	"go.wpm.so/cli/pkg/pm/wpmjson/types"
	"go.wpm.so/cli/pkg/pm/wpmjson/validator"
)

const ConfigFile = "wpm.json"

// Config struct to define the wpm.json schema
type Config struct {
	Name            string               `json:"name,omitempty"`
	Version         string               `json:"version,omitempty"`
	Type            types.PackageType    `json:"type,omitempty"`
	Description     string               `json:"description,omitempty"`
	Private         bool                 `json:"private,omitempty"`
	Bin             *types.Bin           `json:"bin,omitempty"`
	Requires        *types.Requires      `json:"requires,omitempty"`
	License         string               `json:"license,omitempty"`
	Author          string               `json:"author,omitempty"`
	Homepage        string               `json:"homepage,omitempty"`
	Tags            []string             `json:"tags,omitempty"`
	Dependencies    *types.Dependencies  `json:"dependencies,omitempty"`
	DevDependencies *types.Dependencies  `json:"devDependencies,omitempty"`
	Config          *types.PackageConfig `json:"config,omitempty"`
	Scripts         *types.Scripts       `json:"scripts,omitempty"`

	// Internal fields.
	Indentation          string              `json:"-"`
	defaultPackageConfig types.PackageConfig `json:"-"`
}

var defaultPackageConfig = types.PackageConfig{
	BinDir:     "wp-bin",
	ContentDir: "wp-content",
}

// New returns a new instance of wpm.json config
func New() *Config {
	return &Config{
		defaultPackageConfig: defaultPackageConfig,
	}
}

// BinDir returns the bin directory from the config or the default if not set
func (c *Config) BinDir() string {
	if c.Config != nil && c.Config.BinDir != "" {
		return c.Config.BinDir
	}
	return c.defaultPackageConfig.BinDir
}

// ContentDir returns the content directory from the config or the default if not set
func (c *Config) ContentDir() string {
	if c.Config != nil && c.Config.ContentDir != "" {
		return c.Config.ContentDir
	}
	return c.defaultPackageConfig.ContentDir
}

// RuntimeStrict returns the runtime strict mode from the config or the default if not set
func (c *Config) RuntimeStrict() bool {
	if c.Config == nil || c.Config.Runtime == nil {
		return false
	}
	return c.Config.Runtime.PHP != "" || c.Config.Runtime.WP != ""
}

// Validate checks the configuration struct for logical and schema errors.
func (c *Config) Validate() error {
	var errs validator.ErrorList

	// Required fields
	errs.Add("name", validator.IsValidPackageName(c.Name))
	errs.Add("version", validator.IsValidVersion(c.Version))
	errs.Add("type", validator.IsValidPackageType(c.Type))

	// Metadata fields
	if c.Description != "" {
		errs.Add("description", validator.IsValidDescription(c.Description))
	}
	if c.License != "" {
		errs.Add("license", validator.IsValidLicense(c.License))
	}
	if c.Author != "" {
		errs.Add("author", validator.IsValidAuthor(c.Author))
	}
	if c.Homepage != "" {
		errs.Add("homepage", validator.IsValidHomepage(c.Homepage))
	}
	if len(c.Tags) > 0 {
		errs.MustMerge(validator.ValidateTags(c.Tags))
	}

	// Core fields
	if c.Requires != nil {
		errs.MustMerge(validator.ValidateRequires(c.Requires.WP, c.Requires.PHP))
	}

	var deps, devDeps map[string]string
	if c.Dependencies != nil {
		deps = *c.Dependencies
		errs.MustMerge(validator.ValidateDependencies(deps, "dependencies"))
	}
	if c.DevDependencies != nil {
		devDeps = *c.DevDependencies
		errs.MustMerge(validator.ValidateDependencies(devDeps, "devDependencies"))
	}
	errs.MustMerge(validator.ValidateDependencyIntegrity(c.Name, deps, devDeps))

	// Config field validations
	if c.Config != nil {
		if c.Config.BinDir != "" {
			errs.Add("config.bin-dir", validator.IsValidProjectRelPath(c.Config.BinDir))
		}

		if c.Config.ContentDir != "" {
			errs.Add("config.content-dir", validator.IsValidProjectRelPath(c.Config.ContentDir))
		}
	}

	return errs.Err()
}

// ValidateDependencies checks the names and versions of dependencies / devDependencies.
// It skips the MaxDependencies cap, which only applies to published packages.
func (c *Config) ValidateDependencies() error {
	var errs validator.ErrorList
	if c.Dependencies != nil {
		for name, version := range *c.Dependencies {
			errs.MustMerge(validator.ValidateDependency("dependencies", name, version))
		}
	}
	if c.DevDependencies != nil {
		for name, version := range *c.DevDependencies {
			errs.MustMerge(validator.ValidateDependency("devDependencies", name, version))
		}
	}
	return errs.Err()
}

// GetIndentation returns the indentation used in the wpm.json file
func (c *Config) GetIndentation() string {
	if c.Indentation != "" {
		return c.Indentation
	}

	return "  " // Default to 2 spaces if not set
}

// Read loads the wpm.json file from the specified directory.
func Read(cwd string) (*Config, error) {
	path := filepath.Join(cwd, ConfigFile)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, nil
	}

	data, err := os.ReadFile(path) //nolint:gosec // path is cwd + ConfigFile constant
	if err != nil {
		return nil, fmt.Errorf("failed to read wpm.json: %w", err)
	}

	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse wpm.json: %w", err)
	}

	config.Indentation = pm.DetectIndentation(data)
	config.defaultPackageConfig = defaultPackageConfig

	return &config, nil
}

// Write saves the wpm.json to disk in the specified directory.
func (c *Config) Write(cwd string) error {
	path := filepath.Join(cwd, ConfigFile)

	data, err := json.MarshalIndent(c, "", c.GetIndentation())
	if err != nil {
		return fmt.Errorf("failed to marshal wpm.json: %w", err)
	}

	// Write with 0644 permissions (rw-r--r--)
	if err := atomicwriter.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("failed to write wpm.json to disk: %w", err)
	}

	return nil
}
