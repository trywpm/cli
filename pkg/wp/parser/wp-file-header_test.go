package parser

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlatformVersionHeaders(t *testing.T) {
	tests := []struct{ in, want string }{
		{"6.0", "6.0"},
		{"6.8.3", "6.8.3"},
		{"8", "8"},
		{"v6.0", "6.0"},
		{"V 6.0", "6.0"},
		{"WP 6.0", "6.0"},
		{"WordPress v6.0", "6.0"},
		{"PHP 7.4", "7.4"},
		{">=5.7", "5.7"},
		{"6.0+", "6.0"},
		{"6.0.", "6.0"},
		{"6.8.x", "6.8"},
		{"6.0-beta1", "6.0"},
		{"6.0 or higher", "6.0"},
		{"WordPress 3.0, BuddyPress 1.5", "3.0"},
		{"Woo 11.3.X", ""},
		{"below 7.0", ""},
		{"<7.0", ""},
		{"trunk", ""},
		{"", ""},
	}

	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name, content string) string {
				path := filepath.Join(dir, name)
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
				return path
			}
			headers := "Requires at least: " + tc.in + "\nRequires PHP: " + tc.in + "\n"

			plugin, err := GetPluginHeaders(write("a.php", "<?php\n/*\nPlugin Name: Foo\n"+headers+"*/\n"))
			if err != nil {
				t.Fatal(err)
			}
			theme, err := GetThemeHeaders(write("style.css", "/*\nTheme Name: Foo\n"+headers+"*/\n"))
			if err != nil {
				t.Fatal(err)
			}
			readme := NewReadmeParser()
			readme.Parse("=== Foo ===\n" + headers + "Tested up to: " + tc.in + "\n\nShort.\n")

			for field, got := range map[string]string{
				"plugin wp":     plugin.RequiresWP,
				"plugin php":    plugin.RequiresPHP,
				"theme wp":      theme.RequiresWP,
				"theme php":     theme.RequiresPHP,
				"readme wp":     readme.Requires,
				"readme php":    readme.RequiresPHP,
				"readme tested": readme.Tested,
			} {
				if got != tc.want {
					t.Errorf("%s: got %q, want %q", field, got, tc.want)
				}
			}
		})
	}
}
