package parser

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode"
	"unicode/utf8"
)

func TestParsePluginHeaders(t *testing.T) {
	const input = `<?php
/**
 * Plugin Name:       My <b>Basics</b> &amp; More
 * Plugin URI:        https://example.com/plugins/the-basics/
 * Description:       Handles the basics with this plugin.
 * Version:           1.10.3
 * Requires at least: 5.2
 * Requires PHP:      7.2
 * Author:            John Smith <john@example.com>
 * Author URI:        https://author.example.com/
 * License:           GPL v2 or later
 * License URI:       https://www.gnu.org/licenses/gpl-2.0.html
 * Text Domain:       my-basics-plugin
 * Requires Plugins:  my-plugin, yet-another
 * Tags:              one, two
 */

/* Version: 9.9 */
`
	want := PluginFileHeaders{
		Name:            "My Basics & More",
		Author:          "John Smith",
		Description:     "Handles the basics with this plugin.",
		License:         "GPL v2 or later",
		PluginURI:       "https://example.com/plugins/the-basics/",
		Version:         "1.10.3",
		RequiresPHP:     "7.2",
		RequiresWP:      "5.2",
		RequiresPlugins: []string{"my-plugin", "yet-another"},
		Tags:            []string{"one", "two"},
	}
	if got := ParsePluginHeaders([]byte(input)); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	crlf := strings.ReplaceAll(input, "\n", "\r\n")
	if got := ParsePluginHeaders([]byte(crlf)); !reflect.DeepEqual(got, want) {
		t.Errorf("with CRLF: got  %+v\nwant %+v", got, want)
	}
}

func TestParseThemeHeaders(t *testing.T) {
	const input = `@charset "UTF-8";
/*
Theme Name: Twenty Things
Theme URI: https://example.com/twenty
Author: the team
Description: A theme for things.
Requires at least: 6.7
Tested up to: 6.8
Requires PHP: 7.2
Version: 1.3
License: GNU General Public License v2 or later
Tags: one-column, custom-colors, block-patterns,
Text Domain: twentythings
Template: Twenty-Parent
*/
.a:hover { color: red }
`
	want := ThemeFileHeaders{
		Name:        "Twenty Things",
		Author:      "the team",
		Description: "A theme for things.",
		License:     "GNU General Public License v2 or later",
		ThemeURI:    "https://example.com/twenty",
		Version:     "1.3",
		RequiresWP:  "6.7",
		RequiresPHP: "7.2",
		TestedUpTo:  "6.8",
		Tags:        []string{"one-column", "custom-colors", "block-patterns"},
		Template:    "twenty-parent",
	}
	if got := ParseThemeHeaders([]byte(input)); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// wpHeader is a port of get_file_data() in WordPress for a single header. The
// letters are spelled out in both cases because (?i) also folds non-ASCII letters
// in Go.
func wpHeader(data []byte, name string) string {
	data = data[:min(len(data), 8*1024)]
	data = bytes.ReplaceAll(data, []byte("\r"), []byte("\n"))
	match := wpHeaderPattern(name).FindSubmatch(data)
	if match == nil || string(match[1]) == "0" {
		return ""
	}
	return strings.Trim(string(wpHeaderEnd.ReplaceAll(match[1], nil)), " \t\n\r\x00\v")
}

var wpHeaderEnd = regexp.MustCompile(`[\s\v]*(?:\*/|\?>).*`)

var wpHeaderPattern = func() func(string) *regexp.Regexp {
	var cache sync.Map
	return func(name string) *regexp.Regexp {
		if re, ok := cache.Load(name); ok {
			return re.(*regexp.Regexp)
		}
		var pattern strings.Builder
		for _, c := range name {
			if unicode.IsLetter(c) {
				fmt.Fprintf(&pattern, "[%c%c]", unicode.ToLower(c), unicode.ToUpper(c))
			} else {
				pattern.WriteRune(c)
			}
		}
		re := regexp.MustCompile(`(?m)^(?:[ \t]*<\?(?:[pP][hH][pP])?)?[ \t/*#@]*` + pattern.String() + `:(.*)$`)
		cache.Store(name, re)
		return re
	}
}()

// WordPress decides which file is the main file and which version it has, so
// both have to be read exactly as it does.
func TestFileHeadersMatchWordPress(t *testing.T) {
	for _, tt := range []struct {
		desc, input   string
		name, version string
	}{
		{"block comment", "<?php\n/*\nPlugin Name: Foo\nVersion: 1.2\n*/", "Foo", "1.2"},
		{"phpDoc", "<?php\n/**\n * Plugin Name: Foo\n * Version: 1.2\n */", "Foo", "1.2"},
		{"single line comment", "<?php /* Plugin Name: Foo */", "Foo", ""},
		{"short open tag", "<? // Plugin Name: Foo\n<?/* Version: 1.2 */", "Foo", "1.2"},
		{"short echo tag", "<?= // Plugin Name: Foo", "", ""},
		{"PHP tag inside a comment", "/* <?php Plugin Name: Foo */", "", ""},
		{"line comments", "<?php\n// Plugin Name: Foo\n// Version: 1.2\n", "Foo", "1.2"},
		{"hash comments", "<?php\n# Plugin Name: Foo\n# Version: 1.2\n", "Foo", "1.2"},
		{"at signs", "/**\n * @Plugin Name: Foo\n * @version: 1.2\n */", "Foo", "1.2"},
		{"no comment", "Plugin Name: Foo", "Foo", ""},
		{"any case", "<?PHP // PLUGIN NAME: Foo\n//version: 1.2", "Foo", "1.2"},
		{"text after the PHP tag", "<?php echo 1; // Plugin Name: Foo", "", ""},
		{"closed on the same line", "/*\nPlugin Name: Foo ?>\nVersion: 1.2 */ $a = 1;", "Foo", "1.2"},
		{"CR line endings", "/*\rPlugin Name: Foo\rVersion: 1.2\r*/", "Foo", "1.2"},
		{"CRLF line endings", "/*\r\nPlugin Name: Foo\r\nVersion: 1.2\r\n*/", "Foo", "1.2"},
		{"separate comments", "/* Plugin Name: Foo */\n/* Version: 1.2 */", "Foo", "1.2"},
		{"first one wins", "// Plugin Name: Foo\n// Version: 1.2\n// Plugin Name: Bar\n// Version: 9", "Foo", "1.2"},
		{"first one wins although empty", "// Plugin Name:\n// Version:\n// Plugin Name: Bar\n// Version: 9", "", ""},
		{"zero is empty in PHP", "// Plugin Name: Foo\n// Version:0\n// Version: 9", "Foo", ""},
		{"zero after a space is not", "// Plugin Name: Foo\n// Version: 0", "Foo", "0"},
		{"space before the colon", "// Plugin Name : Foo\n// Version : 1.2", "", ""},
		{"underscore", "// Plugin_Name: Foo", "", ""},
		{"no space", "// PluginName: Foo", "", ""},
		{"two spaces", "// Plugin  Name: Foo", "", ""},
		{"no-break space", "// Plugin\u00a0Name: Foo", "", ""},
		{"control character", "// Plugin\x01 Name: Foo", "", ""},
		{"long s", "// Plugin Name: Foo\n// Ver\u017fion: 9\n// Ver\u017fio: 9", "Foo", ""},
		{"longer key", "// Plugin Name: Foo\n// Version #: 7\n// DB Version: 8\n// Version: 1.2", "Foo", "1.2"},
		{"phpDoc tag without colon", "// Plugin Name: Foo\n// @version 7\n// Version: 1.2", "Foo", "1.2"},
		{"byte order mark", "\uFEFF<?php // Plugin Name: Foo\n// Version: 1.2", "", "1.2"},
		{"PHP version", "/*\nPHP Version: 7.4\nPlugin Name: Foo\nVersion: 1.2\n*/", "Foo", "1.2"},
		{"indented PHP tag", "  <?php // Plugin Name: Foo\n", "Foo", ""},
		{"colon right after the short tag", "<?:\n// Plugin Name: Foo", "Foo", ""},
		{"UTF-16", "/\x00/\x00P\x00l\x00u\x00g\x00i\x00n\x00 \x00N\x00a\x00m\x00e\x00:\x00F\x00", "", ""},
		{"not a plugin", "<?php\n/**\n * Some class.\n * @package Foo\n */", "", ""},
		{"beyond the first 8 KiB", strings.Repeat("//////\n", 2000) + "/* Plugin Name: Foo */", "", ""},
		{"cut at 8 KiB", strings.Repeat("\n", 8*1024-len("Plugin Name: Fo")) + "Plugin Name: Foo", "Fo", ""},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			if name, version := wpHeader([]byte(tt.input), "Plugin Name"), wpHeader([]byte(tt.input), "Version"); name != tt.name || version != tt.version {
				t.Fatalf("the test is wrong: WordPress reads %q, %q", name, version)
			}
			if h := ParsePluginHeaders([]byte(tt.input)); h.Name != tt.name || h.Version != tt.version {
				t.Errorf("plugin: got %q, %q, want %q, %q", h.Name, h.Version, tt.name, tt.version)
			}
			theme := strings.ReplaceAll(tt.input, "Plugin", "Theme")
			if h := ParseThemeHeaders([]byte(theme)); h.Name != wpHeader([]byte(theme), "Theme Name") || h.Version != tt.version {
				t.Errorf("theme: got %q, %q, want %q, %q", h.Name, h.Version, tt.name, tt.version)
			}
		})
	}
}

func TestPluginHeaderValues(t *testing.T) {
	name := func(h PluginFileHeaders) string { return h.Name }
	author := func(h PluginFileHeaders) string { return h.Author }
	description := func(h PluginFileHeaders) string { return h.Description }
	license := func(h PluginFileHeaders) string { return h.License }
	uri := func(h PluginFileHeaders) string { return h.PluginURI }
	requires := func(h PluginFileHeaders) string { return h.RequiresWP + "/" + h.RequiresPHP }
	plugins := func(h PluginFileHeaders) string { return strings.Join(h.RequiresPlugins, "+") }

	for _, tt := range []struct {
		name  string
		input string
		get   func(PluginFileHeaders) string
		want  string
	}{
		{"legacy encoding", "Plugin Name: Caf\xe9", name, "Café"},
		{"legacy encoding without a byte order mark", "Plugin Name: \xff\xfed", name, "ÿþd"},
		{"invisible characters", "Plugin Name: Fo\u200bo\u202e\x07 Bar", name, "Foo Bar"},

		{"author with email", "Author: Jane <jane@example.com>", author, "Jane"},
		{"authors with emails", "Author: Jane <jane@example.com> | Joe <http://example.com> | Ann", author, "Jane | Joe | Ann"},
		{"author without name", "Author: <jane@example.com>", author, "jane@example.com"},
		{"author with nickname", "Author: Jane <jdoe>", author, "Jane <jdoe>"},
		{"author as link", "Author: Jane of <a href=\"https://example.com\">Example</a>", author, "Jane of Example"},
		{"author with entity", "Author: Sch&ouml;be", author, "Schöbe"},

		{"wrapped description", "/**\n * Description: Does\n *   a thing.\n * Version: 1\n */", description, "Does"},
		{"empty first line", "/**\n * Description:\n *   Does a thing.\n */", description, ""},
		{"end of the comment", "/* Description: Does a thing. */ $a = 1;", description, "Does a thing."},

		{"British license", "Licence: GPL2", license, ""},
		{"phpDoc license", "@license GPL2", license, ""},
		{"placeholder", "License: license", license, "license"},
		{"license in a second comment", "/*\nPlugin Name: Foo\nVersion: 1.2\n*/\n/*\nLicense: MIT\n*/", license, "MIT"},

		{"URL for URI", "Plugin URL: https://example.com/foo", uri, ""},
		{"URI without scheme", "Plugin URI: example.com/foo", uri, "https://example.com/foo"},

		{"version with product", "Requires at least: WordPress 6.0+\nRequires PHP: PHP 7.4 or higher", requires, "6.0/7.4"},
		{"requirements are not guessed", "Requires: WooCommerce 8.0\nRequires WP: 6.0\nPHP Version: 7.0\nTested: PHP 8.3", requires, "/"},

		{"required slugs", "Requires Plugins: woocommerce,wp-rocket , contact-form-7", plugins, "woocommerce+wp-rocket+contact-form-7"},
		{"required names", "Requires Plugins: The Events Calendar, WooCommerce, akismet", plugins, "woocommerce+akismet"},
		{"other references", "Requires Plugins: https://wordpress.org/plugins/foo/, bar/bar.php, baz (>=1.0), , /0, a--b, -a, b-, ünï, c\u200b", plugins, ""},
		{"misspelled dependency", "Requires Plugin: woocommerce", plugins, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.get(ParsePluginHeaders([]byte(tt.input))); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLicenseName(t *testing.T) {
	for value, want := range map[string]string{
		"GPLv2 or later": "GPLv2 or later",
		"GPL v2 - http://www.gnu.org/licenses/old-licenses/gpl-2.0.html": "GPL v2",
		"GPLv2 (http://www.gnu.org/licenses/gpl-2.0.html)":               "GPLv2",
		"[GPLv2](http://www.gnu.org/licenses/gpl-2.0.html)":              "GPLv2",
		`<a href="https://www.gnu.org/licenses/gpl-2.0.html">GPLv2</a>`:  "GPLv2",
		"GPLv2 (or later)":                                 "GPLv2 (or later)",
		"https://www.gnu.org/licenses/gpl-2.0.html":        "",
		"https://github.com/user/gpl-tools/blob/x/LICENSE": "",
		"MIT\u202e\u200b\x01":                              "MIT",
	} {
		if got := licenseName(value); got != want {
			t.Errorf("licenseName(%q) = %q, want %q", value, got, want)
		}
	}
}

func TestParseURI(t *testing.T) {
	for value, want := range map[string]string{
		"https://example.com/a?b=c&copy=1":        "https://example.com/a?b=c&copy=1",
		"https://en.wikipedia.org/wiki/Foo_(bar)": "https://en.wikipedia.org/wiki/Foo_(bar)",
		"HTTP://example.com":                      "HTTP://example.com",
		"https://example.com/ü":                   "https://example.com/ü",
		"example.com/foo":                         "https://example.com/foo",
		"github.com/user/http-headers":            "https://github.com/user/http-headers",
		"\u200bhttp://example.com/":               "http://example.com/",
		"https://example.com/\u202egnp.exe\u200b": "https://example.com/gnp.exe",
		"https://example.com/\u0085a\x07\u200d":   "",
		"https://wordpress.org@evil.example/":     "",
		"https://example.com/two words":           "",
		"coming soon":                             "",
		"#":                                       "",
		"http://":                                 "",
		"http://none":                             "",
		"http://example.de":                       "http://example.de",
		"http://example.c":                        "",
		"http://.com":                             "",
		"http://example.com/%zz":                  "",
		"https//example":                          "",
		"jane@example.com":                        "",
		"javascript://example.com/%0aalert(1)":    "",
		"":                                        "",
	} {
		if got := parseURI(value); got != want {
			t.Errorf("parseURI(%q) = %q, want %q", value, got, want)
		}
	}
}

func TestGetHeaders(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "main.php")
	content := "<?php\n/*\nPlugin Name: Foo\nTheme Name: Bar\n*/\n" + strings.Repeat("// filler\n", 4096)
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	if h, err := GetPluginHeaders(file); err != nil || h.Name != "Foo" {
		t.Errorf("GetPluginHeaders() = %q, %v", h.Name, err)
	}
	if h, err := GetThemeHeaders(file); err != nil || h.Name != "Bar" {
		t.Errorf("GetThemeHeaders() = %q, %v", h.Name, err)
	}

	for content, want := range map[string]string{"": "", "// Plugin Name: Foo": "Foo"} {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if h, err := GetPluginHeaders(file); err != nil || h.Name != want {
			t.Errorf("GetPluginHeaders() = %q, %v for %q", h.Name, err, content)
		}
	}

	missing := filepath.Join(dir, "missing")
	if _, err := GetPluginHeaders(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("GetPluginHeaders() of a missing file: %v", err)
	}
	if _, err := GetThemeHeaders(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("GetThemeHeaders() of a missing file: %v", err)
	}
}

func TestGetHeadersOfSpecialFiles(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.php")
	if err := os.WriteFile(target, []byte("// Plugin Name: Foo"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.php")
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	pipe := filepath.Join(dir, "pipe.php")
	if err := exec.CommandContext(t.Context(), "mkfifo", pipe).Run(); err != nil { //nolint:gosec // a path in the test directory
		t.Skip(err)
	}
	// A pipe without a writer blocks whoever opens it.
	for _, file := range []string{dir, link, pipe} {
		if h, err := GetPluginHeaders(file); err == nil {
			t.Errorf("GetPluginHeaders(%s) = %q, want an error", filepath.Base(file), h.Name)
		}
	}
}

// decodedWPHeader is wpHeader with a legacy encoding converted to UTF-8.
func decodedWPHeader(input []byte, name string) string {
	value := wpHeader(input, name)
	if !utf8.ValidString(value) {
		value = repairUTF8(value)
	}
	return value
}

// checkRawHeaders reports headers that differ from those WordPress reads.
func checkRawHeaders(t *testing.T, input []byte) {
	t.Helper()
	raw := scanFileHeaders(input)
	for _, name := range fileHeaders {
		if got, want := raw[name], decodedWPHeader(input, name); got != want {
			t.Errorf("%s: got %q, WordPress reads %q", name, got, want)
		}
	}
}

// checkNoControl reports control and other invisible characters.
func checkNoControl(t *testing.T, values ...string) {
	t.Helper()
	for _, value := range values {
		for _, r := range value {
			if unicode.Is(unicode.C, r) && r != '\u200c' && r != '\u200d' {
				t.Errorf("%q contains %U", value, r)
			}
		}
	}
}

func FuzzFileHeadersMatchWordPress(f *testing.F) {
	f.Add([]byte("<?php /* Plugin Name: Foo */"))
	f.Add([]byte("/*\r\n * Theme Name: A\n * Description: b\nc d\n * License: http\n * Author: <@>\n * Tags: ,,\n*/"))
	f.Add([]byte("// Plugin Name:0\r# @VERSION: 1 ?> 2\n//Version:2\nRequires Plugins: a, b-c, D e\nPlugin URI: http://a.b/\u202e"))
	f.Add([]byte("\uFEFF<?PHP Plugin Name: \xe9\nTheme URI: a.bc\nRequires PHP: 7.4\nRequires at least: WP 5\nTested up to: 6.8"))
	slug := regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

	f.Fuzz(func(t *testing.T, input []byte) {
		checkRawHeaders(t, input)

		plugin, theme := ParsePluginHeaders(input), ParseThemeHeaders(input)
		if want := plainText(decodedWPHeader(input, "Plugin Name")); plugin.Name != want {
			t.Errorf("Plugin Name: got %q, want %q", plugin.Name, want)
		}
		if want := plainText(decodedWPHeader(input, "Theme Name")); theme.Name != want {
			t.Errorf("Theme Name: got %q, want %q", theme.Name, want)
		}
		if want := cleanSpace(decodedWPHeader(input, "Version")); plugin.Version != want || theme.Version != want {
			t.Errorf("Version: got %q and %q, want %q", plugin.Version, theme.Version, want)
		}

		var slugs []string
		for item := range strings.SplitSeq(decodedWPHeader(input, "Requires Plugins"), ",") {
			// Unlike WordPress, a slug may be written in any letter case.
			if item = strings.ToLower(strings.Trim(item, phpSpace)); slug.MatchString(item) {
				slugs = append(slugs, item)
			}
		}
		if !slices.Equal(plugin.RequiresPlugins, slugs) {
			t.Errorf("Requires Plugins: got %q, want %q", plugin.RequiresPlugins, slugs)
		}

		checkNoControl(
			t, plugin.Name, plugin.Author, plugin.Description, plugin.License, plugin.PluginURI, plugin.Version,
			plugin.RequiresWP, plugin.RequiresPHP, theme.Name, theme.ThemeURI, theme.TestedUpTo,
		)
		checkNoControl(t, plugin.Tags...)
	})
}

func BenchmarkGetPluginHeaders(b *testing.B) {
	file := filepath.Join(b.TempDir(), "main.php")
	content := "<?php\n/**\n * Plugin Name: Foo\n * Version: 1.2\n * License: GPL2\n */\n" + strings.Repeat("$a = 'b';\n", 4096)
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := GetPluginHeaders(file); err != nil {
			b.Fatal(err)
		}
	}
}

func TestPlatformVersionHeaders(t *testing.T) {
	// wp is what a WordPress version header gives, php what "Requires PHP" gives.
	tests := []struct{ in, wp, php string }{
		{"6.0", "6.0", "6.0"},
		{"6.8.3", "6.8.3", "6.8.3"},
		{"8", "8", "8"},
		{"v6.0", "6.0", "6.0"},
		{"V 6.0", "6.0", "6.0"},
		{">=5.7", "5.7", "5.7"},
		{"6.0+", "6.0", "6.0"},
		{"6.0.", "6.0", "6.0"},
		{"6.8.x", "6.8", "6.8"},
		{"6.0-beta1", "6.0", "6.0"},
		{"6.0 or higher", "6.0", "6.0"},
		{"Woo 11.3.X", "", ""},
		{"below 7.0", "", ""},
		{"<7.0", "", ""},
		{"trunk", "", ""},
		{"", "", ""},

		// The name of the header's own product may precede the version. The
		// version of the other product says nothing about this one.
		{"WP 6.0", "6.0", ""},
		{"WordPress v6.0", "6.0", ""},
		{"WordPress 3.0, BuddyPress 1.5", "3.0", ""},
		{"PHP 7.4", "", "7.4"},
		{"php v8", "", "8"},
		{"PHP 5.2, WordPress 3.2.1", "", "5.2"},
	}

	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			headers := "Requires at least: " + tc.in + "\nRequires PHP: " + tc.in + "\n"
			plugin := ParsePluginHeaders([]byte("<?php\n/*\nPlugin Name: Foo\n" + headers + "*/\n"))
			theme := ParseThemeHeaders([]byte("/*\nTheme Name: Foo\n" + headers + "Tested up to: " + tc.in + "\n*/\n"))
			readme := ParseReadme([]byte("=== Foo ===\n" + headers + "Tested up to: " + tc.in + "\n\nShort.\n"))

			for field, got := range map[string]string{
				"plugin wp":     plugin.RequiresWP,
				"theme wp":      theme.RequiresWP,
				"theme tested":  theme.TestedUpTo,
				"readme wp":     readme.Requires,
				"readme tested": readme.Tested,
			} {
				if got != tc.wp {
					t.Errorf("%s: got %q, want %q", field, got, tc.wp)
				}
			}
			for field, got := range map[string]string{
				"plugin php": plugin.RequiresPHP,
				"theme php":  theme.RequiresPHP,
				"readme php": readme.RequiresPHP,
			} {
				if got != tc.php {
					t.Errorf("%s: got %q, want %q", field, got, tc.php)
				}
			}
		})
	}
}

func TestParseSlug(t *testing.T) {
	for value, want := range map[string]string{
		"twentytwentyfour": "twentytwentyfour",
		" Astra\t":         "astra",
		"contact-form-7":   "contact-form-7",
		"Parent Theme":     "",
		"themes/parent":    "",
		"parent--theme":    "",
		"-parent":          "",
		"parent-":          "",
		"parent_theme":     "",
		"thème":            "",
		"":                 "",
	} {
		if got := parseSlug(value); got != want {
			t.Errorf("parseSlug(%q) = %q, want %q", value, got, want)
		}
	}
}
