package wpmjson

import (
	"fmt"
	"strings"
	"testing"

	"go.wpm.so/cli/pkg/pm/wpmjson/types"
	"go.wpm.so/cli/pkg/pm/wpmjson/validator"
)

func baseConfig() *Config {
	return &Config{
		Name:    "my-plugin",
		Version: "1.0.0",
		Type:    types.TypePlugin,
	}
}

func TestConfigValidateAuthor(t *testing.T) {
	tests := []struct {
		name    string
		author  string
		wantErr bool
	}{
		{"empty author skipped", "", false},
		{"valid author", "Jane Doe", false},
		{"too short author", "a", true},
		{"too long author", strings.Repeat("a", 165), true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := baseConfig()
			cfg.Author = tc.author
			err := cfg.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() with author %q error = %v, wantErr %v", tc.author, err, tc.wantErr)
			}
		})
	}
}

func TestConfigValidateDependencyIntegrity(t *testing.T) {
	t.Run("cannot depend on itself", func(t *testing.T) {
		cfg := baseConfig()
		deps := types.Dependencies{"my-plugin": "1.0.0"}
		cfg.Dependencies = &deps

		err := cfg.Validate()
		if err == nil || !strings.Contains(err.Error(), "depend on itself") {
			t.Fatalf("expected self-dependency error, got %v", err)
		}
	})

	t.Run("cannot be listed in both", func(t *testing.T) {
		cfg := baseConfig()
		deps := types.Dependencies{"shared-dep": "1.0.0"}
		devDeps := types.Dependencies{"shared-dep": "1.0.0"}
		cfg.Dependencies = &deps
		cfg.DevDependencies = &devDeps

		err := cfg.Validate()
		if err == nil || !strings.Contains(err.Error(), "both dependencies and devDependencies") {
			t.Fatalf("expected both-lists error, got %v", err)
		}
	})

	t.Run("distinct dependencies are valid", func(t *testing.T) {
		cfg := baseConfig()
		deps := types.Dependencies{"dep-a": "1.0.0"}
		devDeps := types.Dependencies{"dep-b": "2.0.0"}
		cfg.Dependencies = &deps
		cfg.DevDependencies = &devDeps

		if err := cfg.Validate(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestConfigValidateVPrefix(t *testing.T) {
	tests := []struct {
		field   string
		mutate  func(*Config)
		wantErr bool
	}{
		{"version", func(c *Config) { c.Version = "v1.0.0" }, true},
		{"dependencies", func(c *Config) { c.Dependencies = &types.Dependencies{"dep-a": "v1.0.0"} }, true},
		{"devDependencies", func(c *Config) { c.DevDependencies = &types.Dependencies{"dep-a": "v1.0.0"} }, true},
		{"requires", func(c *Config) { c.Requires = &types.Requires{WP: "v6.0", PHP: ">=v7.4 <v9"} }, false},
	}

	for _, tc := range tests {
		t.Run(tc.field, func(t *testing.T) {
			cfg := baseConfig()
			tc.mutate(cfg)
			if err := cfg.Validate(); (err != nil) != tc.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestConfigValidateDependencies(t *testing.T) {
	overCap := types.Dependencies{}
	for i := range validator.MaxDependencies + 1 {
		overCap[fmt.Sprintf("dep-%02d", i)] = "1.0.0"
	}

	tests := []struct {
		name    string
		deps    types.Dependencies
		wantErr bool
	}{
		{"exact version", types.Dependencies{"dep-a": "1.0.0"}, false},
		{"more than the publish cap", overCap, false},
		{"v prefix", types.Dependencies{"dep-a": "v1.0.0"}, true},
		{"dist tag", types.Dependencies{"dep-a": "latest"}, true},
		{"bad name", types.Dependencies{"../dep": "1.0.0"}, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for field, cfg := range map[string]*Config{
				"dependencies":    {Dependencies: &tc.deps},
				"devDependencies": {DevDependencies: &tc.deps},
			} {
				if err := cfg.ValidateDependencies(); (err != nil) != tc.wantErr {
					t.Errorf("%s: ValidateDependencies() error = %v, wantErr %v", field, err, tc.wantErr)
				}
			}
		})
	}
}
