package init

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"unicode/utf8"

	"go.wpm.so/cli/cli/command"
	"go.wpm.so/cli/pkg/api"
	"go.wpm.so/cli/pkg/pm/registry"
	"go.wpm.so/cli/pkg/pm/wpmjson/manifest"
	"go.wpm.so/cli/pkg/pm/wpmjson/types"
	"go.wpm.so/cli/pkg/wp/parser"
)

const (
	pluginFile = `<?php
/**
 * Plugin Name: My Plugin
 * Description: From the plugin file.
 * Version: 1.2
 * Author: Jane Doe
 * Plugin URI: https://example.com/plugin
 * License: MIT
 * Requires at least: 6.0
 * Requires PHP: 8.1
 * Tested up to: 7.2
 * Requires Plugins: woocommerce, unknown-plugin
 */
`
	styleFile = `/*
Theme Name: My Theme
Description: From the stylesheet.
Version: 2.0.1
Author: Jane Doe
Theme URI: https://example.com/theme
License: MIT
Requires at least: 6.0
Requires PHP: 8.1
Tested up to: 7.2
Tags: blog, two-columns
*/
`
	readmeFile = `=== My Package ===
Contributors: jane
Tags: images, gallery
Requires at least: 5.0
Tested up to: 6.9.1
Requires PHP: 7.4
License: GPLv2 or later

From the readme.

== Description ==

Shows images.

== Changelog ==

= 1.2 =
* Faster.
`
)

// fakeRegistry knows version 2.3.4 of every package whose name does not start
// with "unknown", "outage" or "unusable". Those with "theme" in their name are
// themes, the others plugins.
type fakeRegistry struct {
	registry.Client
	lookups []string
}

func (r *fakeRegistry) GetPackageManifest(_ context.Context, name, _ string) (*manifest.Package, error) {
	r.lookups = append(r.lookups, name)
	switch {
	case strings.HasPrefix(name, "unknown"):
		return nil, &api.HTTPError{StatusCode: http.StatusNotFound}
	case strings.HasPrefix(name, "outage"):
		return nil, errors.New("connection refused")
	case strings.HasPrefix(name, "unusable"):
		return &manifest.Package{Version: "1"}, nil
	}
	kind := types.TypePlugin
	if strings.Contains(name, "theme") {
		kind = types.TypeTheme
	}
	return &manifest.Package{Version: "2.3.4", Type: kind}, nil
}

type testCli struct {
	*command.WpmCli
	registry *fakeRegistry
}

func (c testCli) RegistryClient() (registry.Client, error) {
	if c.registry == nil {
		return nil, errors.New("no registry")
	}
	return c.registry, nil
}

type initResult struct {
	config  map[string]any // wpm.json, nil if there is none
	readme  string         // readme.md
	lookups []string
	output  string
	err     error
}

// newPackage writes files to a new directory called my-package.
func newPackage(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "my-package")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// runInit runs "wpm init" with args in dir.
func runInit(t *testing.T, dir string, args ...string) initResult {
	t.Helper()
	t.Chdir(dir)

	var out bytes.Buffer
	wpmCli, err := command.NewWpmCli(command.WithCombinedStreams(&out))
	if err != nil {
		t.Fatal(err)
	}
	reg := &fakeRegistry{}
	cmd := NewInitCommand(testCli{wpmCli, reg})
	cmd.SetArgs(args)
	cmd.SetOut(&out)
	cmd.SetErr(&out)

	result := initResult{err: cmd.ExecuteContext(t.Context()), lookups: reg.lookups, output: out.String()}
	if data, err := os.ReadFile("wpm.json"); err == nil {
		if err := json.Unmarshal(data, &result.config); err != nil {
			t.Fatal(err)
		}
	}
	if info, err := os.Lstat("readme.md"); err == nil && info.Mode().IsRegular() {
		data, err := os.ReadFile("readme.md")
		if err != nil {
			t.Fatal(err)
		}
		result.readme = string(data)
	}
	return result
}

// checkConfig compares wpm.json with the JSON in want.
func checkConfig(t *testing.T, result initResult, want string) {
	t.Helper()
	var wantConfig map[string]any
	if err := json.Unmarshal([]byte(want), &wantConfig); err != nil {
		t.Fatal(err)
	}
	if result.err != nil {
		t.Fatalf("init failed: %v", result.err)
	}
	if !reflect.DeepEqual(result.config, wantConfig) {
		t.Errorf("got wpm.json %v\nwant %v", result.config, wantConfig)
	}
}

func TestInitExistingPlugin(t *testing.T) {
	result := runInit(t, newPackage(t, map[string]string{"my-package.php": pluginFile, "readme.txt": readmeFile}), "--existing")
	checkConfig(t, result, `{
		"name": "my-package",
		"type": "plugin",
		"version": "1.2.0",
		"description": "From the readme.",
		"author": "Jane Doe",
		"homepage": "https://example.com/plugin",
		"license": "GPLv2 or later",
		"tags": ["gallery", "images"],
		"requires": {"wp": ">=6.0 <=6.9", "php": ">=8.1"},
		"dependencies": {"woocommerce": "2.3.4"}
	}`)
	if !strings.HasPrefix(result.readme, "## Description\n") || !strings.Contains(result.readme, "\n## Changelog\n") {
		t.Errorf("got readme.md %q", result.readme)
	}
	for _, want := range []string{"using package type: plugin\n", "my-package.php\n", "readme.md created from readme.txt\n", "wpm.json created at "} {
		if !strings.Contains(result.output, want) {
			t.Errorf("output %q does not contain %q", result.output, want)
		}
	}
	if strings.Contains(result.output, "warn:") {
		t.Errorf("output %q has a warning", result.output)
	}
}

func TestInitExistingTheme(t *testing.T) {
	result := runInit(t, newPackage(t, map[string]string{"style.css": styleFile, "readme.txt": readmeFile}), "--existing")
	checkConfig(t, result, `{
		"name": "my-package",
		"type": "theme",
		"version": "2.0.1",
		"description": "From the stylesheet.",
		"author": "Jane Doe",
		"homepage": "https://example.com/theme",
		"license": "GPLv2 or later",
		"tags": ["gallery", "images"],
		"requires": {"wp": ">=6.0 <=6.9", "php": ">=8.1"}
	}`)
	if !strings.HasPrefix(result.readme, "## Description\n") {
		t.Errorf("got readme.md %q", result.readme)
	}
}

func TestInitExistingThemeWithoutReadme(t *testing.T) {
	dir := newPackage(t, map[string]string{"style.css": styleFile})
	result := runInit(t, dir, "--existing")
	checkConfig(t, result, `{
		"name": "my-package",
		"type": "theme",
		"version": "2.0.1",
		"description": "From the stylesheet.",
		"author": "Jane Doe",
		"homepage": "https://example.com/theme",
		"license": "MIT",
		"tags": ["blog", "two-columns"],
		"requires": {"wp": ">=6.0 <=7.2", "php": ">=8.1"}
	}`)
	if files, err := os.ReadDir(dir); err != nil || len(files) != 2 {
		t.Errorf("got files %v, error %v, want style.css and wpm.json", files, err)
	}
}

func TestInitExistingPluginWithoutReadme(t *testing.T) {
	plugin := strings.Replace(pluginFile, " */", " * Tags: photo\n */", 1)
	result := runInit(t, newPackage(t, map[string]string{"my-package.php": plugin}), "--existing")
	checkConfig(t, result, `{
		"name": "my-package",
		"type": "plugin",
		"version": "1.2.0",
		"description": "From the plugin file.",
		"author": "Jane Doe",
		"homepage": "https://example.com/plugin",
		"license": "MIT",
		"tags": ["photo"],
		"requires": {"wp": ">=6.0", "php": ">=8.1"},
		"dependencies": {"woocommerce": "2.3.4"}
	}`)
}

func TestInitExistingFlagsOverrideFiles(t *testing.T) {
	files := map[string]string{"my-package.php": pluginFile, "style.css": styleFile, "readme.txt": readmeFile}
	result := runInit(t, newPackage(t, files), "--existing", "--type", "plugin", "--name", "other", "--version", "3.0.0", "--license", "Apache-2.0")
	if result.err != nil {
		t.Fatal(result.err)
	}
	for key, want := range map[string]string{"type": "plugin", "name": "other", "version": "3.0.0", "license": "Apache-2.0"} {
		if got := result.config[key]; got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if !strings.Contains(result.output, "warn: provided version (3.0.0) differs from version in parsed headers (1.2)") {
		t.Errorf("output %q has no version warning", result.output)
	}

	// Nor is an invalid flag replaced with a value from the files.
	if result = runInit(t, newPackage(t, files), "--existing", "--license", "x"); result.err == nil || result.config != nil {
		t.Errorf("invalid --license: got wpm.json %v", result.config)
	}
}

func TestInitExistingDetectsType(t *testing.T) {
	// Plugins have a style.css as well.
	files := map[string]string{"my-package.php": pluginFile, "style.css": "/* Admin styles\nVersion: 9 */\n"}
	if result := runInit(t, newPackage(t, files), "--existing"); result.config["type"] != "plugin" || result.config["version"] != "1.2.0" {
		t.Errorf("got wpm.json %v, error %v", result.config, result.err)
	}
}

func TestInitExistingRequiresVersion(t *testing.T) {
	noVersion := "<?php /* Plugin Name: My Plugin */"
	for _, tt := range []struct{ typ, file, content, wantErr string }{
		{"plugin", "readme.txt", readmeFile, "failed to identify main plugin file"},
		{"theme", "readme.txt", readmeFile, "failed to read the theme headers in style.css"},
		{"plugin", "my-package.php", noVersion, "unable to determine version"},
	} {
		files := map[string]string{tt.file: tt.content}
		result := runInit(t, newPackage(t, files), "--existing", "--type", tt.typ)
		if result.err == nil || !strings.HasPrefix(result.err.Error(), tt.wantErr) || result.config != nil {
			t.Errorf("%s with %s: got error %v and wpm.json %v, want error %q", tt.typ, tt.file, result.err, result.config, tt.wantErr)
		}
		result = runInit(t, newPackage(t, files), "--existing", "--type", tt.typ, "--version", "1.0.0")
		if result.err != nil || strings.Contains(result.output, "warn:") || strings.Contains(result.output, "main plugin file found") != (tt.file == "my-package.php") {
			t.Errorf("%s with %s: --version did not help: %v, %q", tt.typ, tt.file, result.err, result.output)
		}
	}
}

func TestInitExistingRejectsBadFlags(t *testing.T) {
	for _, tt := range []struct{ flag, value, wantErr string }{
		{"--type", "library", "unsupported package type"},
		{"--version", "one", "version must be a valid semantic version"},
		{"--version", "3.0", "version must be a valid semantic version"},
		{"--version", "v3.0.0", "version must be a semantic version (X.Y.Z) without a 'v' prefix"},
	} {
		result := runInit(t, newPackage(t, map[string]string{"my-package.php": pluginFile}), "--existing", tt.flag, tt.value)
		if result.err == nil || !strings.HasPrefix(result.err.Error(), tt.wantErr) || result.config != nil {
			t.Errorf("%s %s: got error %v and wpm.json %v, want error %q", tt.flag, tt.value, result.err, result.config, tt.wantErr)
		}
	}
}

func TestInitExistingKeepsFiles(t *testing.T) {
	const config, readme = `{"name": "mine"}`, "Mine.\n"
	result := runInit(t, newPackage(t, map[string]string{"my-package.php": pluginFile, "readme.txt": readmeFile, "readme.md": readme}), "--existing")
	if result.err != nil || result.readme != readme {
		t.Errorf("readme.md changed to %q, error %v", result.readme, result.err)
	}
	result = runInit(t, newPackage(t, map[string]string{"my-package.php": pluginFile, "readme.txt": readmeFile, "wpm.json": config}), "--existing")
	checkConfig(t, result, config)
	if result.readme != "" || !strings.Contains(result.output, "wpm.json already exists at ") {
		t.Errorf("got readme.md %q and output %q next to an existing wpm.json", result.readme, result.output)
	}
}

func TestInitExistingIgnoresLinks(t *testing.T) {
	outside := filepath.Join(newPackage(t, map[string]string{"outside.txt": "Plugin Name: Secret\nTags: secret\nVersion: 9\n\nSecret words.\n"}), "outside.txt")
	for _, tt := range []struct {
		link, target string
		warned       bool
	}{
		{"readme.txt", outside, true},
		{"readme.md", outside, false},
		{"readme.md", "missing", false},
		{"a.php", outside, false},
		{"style.css", outside, true},
	} {
		dir := newPackage(t, map[string]string{"z.php": pluginFile})
		if err := os.Symlink(tt.target, filepath.Join(dir, tt.link)); err != nil {
			t.Skip(err)
		}
		result := runInit(t, dir, "--existing")
		if result.err != nil || result.config["description"] != "From the plugin file." || result.config["version"] != "1.2.0" {
			t.Errorf("%s -> %s: got wpm.json %v, error %v", tt.link, tt.target, result.config, result.err)
		}
		if got := strings.Contains(result.output, "warn: "+tt.link+" is ignored because it is not a regular file\n"); got != tt.warned {
			t.Errorf("%s -> %s: warned = %v, want %v: %q", tt.link, tt.target, got, tt.warned, result.output)
		}
	}
}

func TestInitExistingIgnoresDirectories(t *testing.T) {
	for _, name := range []string{"readme.txt", "readme.md", "a.php", "style.css"} {
		dir := newPackage(t, map[string]string{"z.php": pluginFile})
		if err := os.Mkdir(filepath.Join(dir, name), 0o750); err != nil {
			t.Fatal(err)
		}
		if result := runInit(t, dir, "--existing"); result.err != nil || result.config["version"] != "1.2.0" {
			t.Errorf("%s: got wpm.json %v, error %v", name, result.config, result.err)
		}
	}
}

func TestInitExistingDoesNotWriteThroughLink(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside")
	dir := newPackage(t, map[string]string{"my-package.php": pluginFile, "readme.txt": readmeFile})
	if err := os.Symlink(outside, filepath.Join(dir, "readme.md")); err != nil {
		t.Skip(err)
	}
	if result := runInit(t, dir, "--existing"); result.err != nil {
		t.Error(result.err)
	}
	if _, err := os.Stat(outside); err == nil {
		t.Error("init created the file readme.md links to")
	}
}

func TestInitExistingIgnoresPipes(t *testing.T) {
	for _, name := range []string{"readme.txt", "readme.md", "a.php", "style.css"} {
		dir := newPackage(t, map[string]string{"z.php": pluginFile})
		mkfifo := exec.CommandContext(t.Context(), "mkfifo", filepath.Join(dir, name)) //nolint:gosec // the name is from the list above
		if err := mkfifo.Run(); err != nil {
			t.Skip(err)
		}
		// Reading the pipe would block forever.
		if result := runInit(t, dir, "--existing"); result.err != nil {
			t.Errorf("%s: %v", name, result.err)
		}
	}
}

func TestInitExistingLimitsLookups(t *testing.T) {
	var slugs strings.Builder
	slugs.WriteString("my-package, WooCommerce, woocommerce, Not_A_Slug, ab, unusable")
	for i := range 100 {
		_, _ = fmt.Fprintf(&slugs, ", unknown-%02d", i)
	}
	plugin := strings.Replace(pluginFile, "woocommerce, unknown-plugin", slugs.String(), 1)
	result := runInit(t, newPackage(t, map[string]string{"my-package.php": plugin}), "--existing")
	if len(result.lookups) != 16 || result.lookups[0] != "woocommerce" || result.lookups[1] != "unusable" || result.lookups[2] != "unknown-00" {
		t.Errorf("got %d lookups: %q", len(result.lookups), result.lookups)
	}
	if want := "warn: wpm.json allows 16 dependencies, ignoring these required plugins: unknown-14, unknown-15, "; !strings.Contains(result.output, want) {
		t.Errorf("output %q does not contain %q", result.output, want)
	}
	if want := map[string]any{"woocommerce": "2.3.4"}; !reflect.DeepEqual(result.config["dependencies"], want) {
		t.Errorf("got dependencies %v, want %v", result.config["dependencies"], want)
	}
}

func TestResolveDependencies(t *testing.T) {
	var out bytes.Buffer
	base, err := command.NewWpmCli(command.WithCombinedStreams(&out))
	if err != nil {
		t.Fatal(err)
	}
	reg := &fakeRegistry{}
	exactly16 := make([]string, 16)
	for i := range exactly16 {
		exactly16[i] = fmt.Sprintf("plugin-%02d", i)
	}
	for _, tt := range []struct {
		plugins []string
		want    int
	}{{nil, 0}, {[]string{"unknown-plugin"}, 0}, {[]string{"woocommerce"}, 1}, {exactly16, 16}} {
		got, err := resolveDependencies(t.Context(), testCli{base, reg}, "my-package", packageMeta{plugins: tt.plugins})
		if err != nil || tt.want == 0 && got != nil || tt.want > 0 && (got == nil || len(*got) != tt.want) {
			t.Errorf("%q: got %v, error %v, want %d dependencies", tt.plugins, got, err, tt.want)
		}
	}
	if out.Len() > 0 {
		t.Errorf("got output %q for no more than 16 plugins", out.String())
	}

	// The registry only matters to packages that require plugins.
	if _, err := resolveDependencies(t.Context(), testCli{base, nil}, "my-package", packageMeta{}); err != nil {
		t.Error(err)
	}
	if _, err := resolveDependencies(t.Context(), testCli{base, nil}, "my-package", packageMeta{plugins: []string{"woocommerce"}}); err == nil {
		t.Error("no error without a registry")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := resolveDependencies(ctx, testCli{base, reg}, "my-package", packageMeta{plugins: []string{"unknown-plugin"}}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v after an interrupt", err)
	}

	t.Chdir(newPackage(t, map[string]string{"my-package.php": pluginFile}))
	cmd := NewInitCommand(testCli{base, reg})
	cmd.SetArgs([]string{"--existing"})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	if err := cmd.ExecuteContext(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("init: got error %v after an interrupt", err)
	}
	if _, err := os.Stat("wpm.json"); err == nil {
		t.Error("an interrupted init wrote wpm.json")
	}
}

func TestInitNew(t *testing.T) {
	dir := newPackage(t, nil)
	result := runInit(t, dir, "--license", "MIT", "--type", "theme")
	checkConfig(t, result, `{"name": "my-package", "version": "1.0.0", "license": "MIT", "type": "theme"}`)
	if !strings.HasPrefix(result.output, "config created at ") {
		t.Errorf("got output %q", result.output)
	}
	if result = runInit(t, dir, "-y"); result.err == nil || !strings.HasPrefix(result.err.Error(), "wpm.json already exists in ") || result.config["type"] != "theme" {
		t.Errorf("existing wpm.json replaced: %v, error %v", result.config, result.err)
	}

	// There is no default for the type.
	checkConfig(t, runInit(t, newPackage(t, nil), "-y"), `{"name": "my-package", "version": "1.0.0", "license": "GPL-2.0-or-later"}`)

	if result = runInit(t, newPackage(t, nil), "plugin"); result.err == nil {
		t.Errorf("argument accepted: got wpm.json %v", result.config)
	}
	if result = runInit(t, newPackage(t, nil), "--type", "library"); result.err == nil {
		t.Errorf("invalid --type accepted: got wpm.json %v", result.config)
	}
}

func TestInitPrompts(t *testing.T) {
	t.Chdir(newPackage(t, nil))
	// The prompt reads ahead, so the answers have to arrive one at a time.
	answers := iotest.OneByteReader(strings.NewReader("Bad Name\ngood-name\n\nx\nMIT\n\n"))
	var out bytes.Buffer
	wpmCli, err := command.NewWpmCli(command.WithInputStream(io.NopCloser(answers)), command.WithCombinedStreams(&out))
	if err != nil {
		t.Fatal(err)
	}
	wpmCli.Out().SetIsTerminal(true)
	cmd := NewInitCommand(wpmCli)
	cmd.SetArgs([]string{"--version", "2.0.0"})
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("wpm.json")
	if err != nil {
		t.Fatal(err)
	}
	result := initResult{}
	if err := json.Unmarshal(data, &result.config); err != nil {
		t.Fatal(err)
	}
	checkConfig(t, result, `{"name": "good-name", "version": "2.0.0", "license": "MIT", "type": "plugin"}`)
	for _, want := range []string{"package name (my-package): name must ", "version (2.0.0): ", "license (GPL-2.0-or-later): license must ", "type (plugin): "} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output %q does not contain %q", out.String(), want)
		}
	}
}

func TestInitYesDoesNotPrompt(t *testing.T) {
	t.Chdir(newPackage(t, nil))
	var out bytes.Buffer
	wpmCli, err := command.NewWpmCli(command.WithInputStream(io.NopCloser(strings.NewReader("other\n"))), command.WithCombinedStreams(&out))
	if err != nil {
		t.Fatal(err)
	}
	wpmCli.Out().SetIsTerminal(true)
	cmd := NewInitCommand(wpmCli)
	cmd.SetArgs([]string{"-y"})
	if err := cmd.ExecuteContext(t.Context()); err != nil || !strings.HasPrefix(out.String(), "config created at ") {
		t.Errorf("got output %q, error %v", out.String(), err)
	}
}

func TestBuildWpmConfigDropsInvalidMetadata(t *testing.T) {
	const bad = "\u2028" // a line separator
	meta := packageMeta{
		author:      "Jane" + bad + "Doe",
		description: "valid description" + bad,
		license:     "x",
		homepage:    "ftp://example.com/plugin",
		tags:        []string{"good", "ba" + bad + "d"},
		requiresWP:  "none",
		requiresPHP: "7.4.3.2.1",
	}

	cfg := buildWpmConfig(&initOptions{name: "my-plugin", packageType: "plugin"}, meta, &parser.Readme{})
	cfg.Version = "1.0.0"
	if cfg.Author != "" || cfg.Description != "" || cfg.License != "" || cfg.Homepage != "" || cfg.Requires != nil {
		t.Errorf("invalid metadata was kept: %+v", cfg)
	}
	if !slices.Equal(cfg.Tags, []string{"good"}) {
		t.Errorf("got tags %q", cfg.Tags)
	}
	if err := cfg.Validate(); err != nil {
		t.Error(err)
	}
}

func TestBuildWpmConfigPrecedence(t *testing.T) {
	plugin := packageMeta{description: "Main file text.", license: "MIT", requiresWP: "6.0", requiresPHP: "8.1", tags: []string{"main"}}
	theme := plugin
	theme.testedUpTo = "7.2"
	readme := parser.Readme{ShortDescription: "Readme text.", License: "GPLv2", Requires: "5.0", RequiresPHP: "7.4", Tested: "6.9", Tags: []string{"readme"}}
	unusable := parser.Readme{ShortDescription: "...", License: "x", Tags: []string{"x"}}

	type values struct{ description, license, wp, php, tag string }
	for _, tt := range []struct {
		name   string
		typ    string
		meta   packageMeta
		readme parser.Readme
		want   values
	}{
		{"plugin", "plugin", plugin, readme, values{"Readme text.", "GPLv2", ">=6.0 <=6.9", ">=8.1", "readme"}},
		{"theme", "theme", theme, readme, values{"Main file text.", "GPLv2", ">=6.0 <=6.9", ">=8.1", "readme"}},
		{"main file only", "theme", theme, parser.Readme{}, values{"Main file text.", "MIT", ">=6.0 <=7.2", ">=8.1", "main"}},
		{"unusable readme", "plugin", plugin, unusable, values{"Main file text.", "MIT", ">=6.0", ">=8.1", "main"}},
		{"readme only", "theme", packageMeta{}, readme, values{"Readme text.", "GPLv2", ">=5.0 <=6.9", ">=7.4", "readme"}},
	} {
		cfg := buildWpmConfig(&initOptions{name: "my-package", packageType: tt.typ}, tt.meta, &tt.readme)
		got := values{cfg.Description, cfg.License, cfg.Requires.WP, cfg.Requires.PHP, strings.Join(cfg.Tags, "|")}
		if got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestPickDescription(t *testing.T) {
	for _, tt := range []struct{ candidate, want string }{
		{"Shows galleries.", "Shows galleries."},
		{"ギャラリーを表示します。", "ギャラリーを表示します。"},
		{"为您的网站", "为您的网站"},
		{"Description -------------------------------------------------------", "fallback text"},
		{"A to do list", "A to do list"},
		{strings.Repeat("words ", 100), strings.TrimSpace(strings.Repeat("words ", 84)) + "…"},
		{"Changelog", "fallback text"},
		{"// Resources", "fallback text"},
		{"a b c", "fallback text"},
		{"===== 1.2.3 =====", "fallback text"},
		{"", "fallback text"},
	} {
		if got := pickDescription(tt.candidate, "fallback text"); got != tt.want {
			t.Errorf("%q: got %q, want %q", tt.candidate, got, tt.want)
		}
	}
	if got := pickDescription("-----", "x"); got != "" {
		t.Errorf("got %q without a usable candidate", got)
	}
}

func TestTrimDescription(t *testing.T) {
	filler := func(n int) string { return strings.Repeat("a", n) }
	for _, tt := range []struct{ name, input, want string }{
		{"fits", filler(512), filler(512)},
		{"sentence that keeps half", filler(256) + ". " + filler(300), filler(256) + "."},
		{"sentence that keeps less", filler(255) + ". " + filler(100) + " " + filler(300), filler(255) + ". " + filler(100) + "…"},
		{"word that keeps half", filler(256) + " " + filler(300), filler(256) + "…"},
		{"word that keeps less", filler(255) + " " + filler(300), filler(255) + " " + filler(253) + "…"},
		{"punctuation before the cut", filler(300) + ", " + filler(300), filler(300) + "…"},
	} {
		if got := trimDescription(tt.input); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
	for shift := range 9 { // every way to cut "é€😀"
		got := trimDescription(filler(shift) + strings.Repeat("é€😀", 100))
		if !utf8.ValidString(got) || len(got) > maxDescription {
			t.Errorf("shift %d: got %q", shift, got)
		}
	}
}

func TestSanitizeTags(t *testing.T) {
	got := sanitizeTags([]string{"x", "gallery", "Gallery", "", strings.Repeat("a", 65), "images", "photo", "album", "ab", "sixth"})
	if want := []string{"ab", "album", "gallery", "images", "photo"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestBuildRequires(t *testing.T) {
	for _, tt := range []struct{ wp, tested, want string }{
		{"6.0", "6.9", ">=6.0 <=6.9"},
		{"6.0", "7.1.5", ">=6.0 <=7.1"}, // also runs on 7.1.6
		{"7.1.2", "7.1.5", ">=7.1.2 <=7.1"},
		{"6.0", "6.0", ">=6.0"},
		{"6.5", "5.9", ">=6.5"}, // would never match
		{"6.0", "6.0.0", ">=6.0"},
		{"6.0", "", ">=6.0"},
	} {
		if got := buildRequires(tt.wp, "", tt.tested); got == nil || got.WP != tt.want {
			t.Errorf("buildRequires(%q, %q) = %+v, want %q", tt.wp, tt.tested, got, tt.want)
		}
	}
	if got := buildRequires("", "", "6.9"); got != nil {
		t.Errorf("got %+v without a minimum", got)
	}
	if got := buildRequires("6.0", "7.4", "6.8"); got == nil || got.WP != ">=6.0 <=6.8" || got.PHP != ">=7.4" {
		t.Errorf("got %+v for plain versions", got)
	}
}

func TestResolveVersion(t *testing.T) {
	wpmCli, err := command.NewWpmCli(command.WithCombinedStreams(io.Discard))
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, flag, header, want string
		wantErr                  bool
	}{
		{"header v prefix is stripped", "", "v1.2", "1.2.0", false},
		{"flag wins over header", "2.0.0", "v1.2", "2.0.0", false},
		{"flag v prefix is rejected", "v2.0.0", "1.2.0", "", true},
		{"flag is not normalized", "2.0", "1.2.0", "", true},
		{"neither", "", "", "", true},
	} {
		got, err := resolveVersion(wpmCli, tt.flag, tt.header)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("%s: got %q, %v, want %q, error %v", tt.name, got, err, tt.want, tt.wantErr)
		}
	}
}

func TestFindMainPluginFile(t *testing.T) {
	const plugin = "<?php /* Plugin Name: A Plugin */"
	for _, tt := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"namesake wins", map[string]string{"addon.php": plugin, "my-plugin.PHP": plugin}, "my-plugin.PHP"},
		{"namesake without headers", map[string]string{"loader.php": plugin, "my-plugin.php": "<?php"}, "loader.php"},
		{"first with headers", map[string]string{"a.php": "<?php", "b.php": plugin, "c.php": plugin}, "b.php"},
		{"not PHP", map[string]string{"my-plugin.txt": plugin}, "."},
	} {
		path, _, err := findMainPluginFile(newPackage(t, tt.files), "my-plugin")
		if got := filepath.Base(path); got != tt.want || (err != nil) != (path == "") {
			t.Errorf("%s: got %q, %v, want %q", tt.name, got, err, tt.want)
		}
	}
}

func TestParseReadme(t *testing.T) {
	for _, tt := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"readme.txt wins", map[string]string{"README.TXT": "=== A ===\nTags: txt\n", "readme.md": "# A\nTags: md\n"}, "txt"},
		{"readme.md with headers", map[string]string{"readme.md": "# A\nTags: md\n"}, "md"},
		{"project README", map[string]string{"README.md": "# A\n\nHow to build.\n"}, ""},
		{"none", nil, ""},
	} {
		files, err := findExistingProjectFiles(newPackage(t, tt.files))
		if err != nil {
			t.Fatal(err)
		}
		readme, err := parseReadme(files)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(readme.Tags, "|"); got != tt.want || tt.want == "" && readme.ShortDescription != "" {
			t.Errorf("%s: got tags %q and description %q, want tags %q", tt.name, got, readme.ShortDescription, tt.want)
		}
	}
}

func TestParseReadmeReportsUnreadableFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "readme.txt")
	if _, err := parseReadme(existingProjectFiles{readmeTxt: missing}); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("got error %v", err)
	}
	if _, err := parseReadme(existingProjectFiles{readmeMd: missing}); err != nil {
		t.Errorf("the optional readme.md is an error: %v", err)
	}
}

func TestReadReadmeIsLimited(t *testing.T) {
	const line = "A long line — with a dash.\n"
	content := strings.Repeat(line, maxReadmeSize/len(line)+2)
	dir := newPackage(t, map[string]string{"readme.txt": content})
	got, err := readReadme(filepath.Join(dir, "readme.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if want := content[:maxReadmeSize/len(line)*len(line)]; string(got) != want {
		t.Errorf("got %d bytes, want the %d bytes of whole lines", len(got), len(want))
	}

	const short = "first line\nno line end"
	dir = newPackage(t, map[string]string{"readme.txt": short})
	if got, err = readReadme(filepath.Join(dir, "readme.txt")); err != nil || string(got) != short {
		t.Errorf("got %q, error %v, want %q", got, err, short)
	}
}

func FuzzBuildWpmConfig(f *testing.F) {
	f.Add(pluginFile, readmeFile)
	f.Add(styleFile, "# A\nTags: a, b\n\nText.\n")
	base, err := command.NewWpmCli(command.WithCombinedStreams(io.Discard))
	if err != nil {
		f.Fatal(err)
	}
	wpmCli := testCli{base, &fakeRegistry{}}
	f.Fuzz(func(t *testing.T, mainFile, readme string) {
		dir := t.TempDir()
		for name, content := range map[string]string{"a.php": mainFile, "style.css": mainFile} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		_, plugin, _ := findMainPluginFile(dir, "a")
		theme, _ := readStylesheet(dir)
		for typ, meta := range map[string]packageMeta{"plugin": plugin, "theme": theme} {
			cfg := buildWpmConfig(&initOptions{name: "my-package", packageType: typ}, meta, parser.ParseReadme([]byte(readme)))
			cfg.Version = "1.0.0"
			var err error
			if cfg.Dependencies, err = resolveDependencies(t.Context(), wpmCli, "my-package", meta); err != nil {
				t.Fatal(err)
			}
			if err := cfg.Validate(); err != nil {
				t.Errorf("%s: %v", typ, err)
			}
		}
	})
}

func TestInitExistingWarnsWhenLookupFails(t *testing.T) {
	plugin := strings.Replace(pluginFile, "unknown-plugin", "unknown-plugin, outage-plugin", 1)
	result := runInit(t, newPackage(t, map[string]string{"my-package.php": plugin}), "--existing")
	if want := "warn: required plugin outage-plugin is left out of wpm.json, looking it up failed: connection refused"; !strings.Contains(result.output, want) {
		t.Errorf("output %q does not contain %q", result.output, want)
	}
	if strings.Contains(result.output, "unknown-plugin") {
		t.Errorf("a plugin the registry does not have needs no warning: %q", result.output)
	}
	if want := map[string]any{"woocommerce": "2.3.4"}; !reflect.DeepEqual(result.config["dependencies"], want) {
		t.Errorf("got dependencies %v, want %v", result.config["dependencies"], want)
	}
}

func TestInitExistingThemeKeepsReadmeIntro(t *testing.T) {
	const readme = "=== My Theme ===\nTags: blog\n\nIntro of the readme.\n\n== Description ==\nBody.\n"
	dir := newPackage(t, map[string]string{"style.css": styleFile, "readme.txt": readme})
	result := runInit(t, dir, "--existing")
	if result.err != nil {
		t.Fatal(result.err)
	}
	md, err := os.ReadFile(filepath.Join(dir, "readme.md")) //nolint:gosec // a file of this test
	if err != nil {
		t.Fatal(err)
	}
	// wpm.json has the stylesheet's description, so the intro must stay in readme.md.
	if result.config["description"] != "From the stylesheet." || !strings.Contains(string(md), "Intro of the readme.") {
		t.Errorf("description %q, readme.md:\n%s", result.config["description"], md)
	}
}

func TestInitExistingLowercasesRequiredPlugins(t *testing.T) {
	plugin := strings.Replace(pluginFile, "woocommerce, unknown-plugin", "WooCommerce", 1)
	result := runInit(t, newPackage(t, map[string]string{"my-package.php": plugin}), "--existing")
	if want := map[string]any{"woocommerce": "2.3.4"}; !reflect.DeepEqual(result.config["dependencies"], want) {
		t.Errorf("got dependencies %v, want %v", result.config["dependencies"], want)
	}
}

func TestInitExistingChildTheme(t *testing.T) {
	for _, tt := range []struct {
		name, template string
		want           any
	}{
		{"parent in the registry", "Parent-Theme", map[string]any{"parent-theme": "2.3.4"}},
		{"parent the registry does not have", "unknown-theme", nil},
		{"plugin of the same name", "woocommerce", nil},
		{"itself", "my-package", nil},
		{"not a slug", "Parent Theme", nil},
	} {
		style := strings.Replace(styleFile, "Version:", "Template: "+tt.template+"\nVersion:", 1)
		result := runInit(t, newPackage(t, map[string]string{"style.css": style}), "--existing")
		if result.err != nil || !reflect.DeepEqual(result.config["dependencies"], tt.want) || strings.Contains(result.output, "warn:") {
			t.Errorf("%s: got dependencies %v, error %v, output %q", tt.name, result.config["dependencies"], result.err, result.output)
		}
	}

	// A lookup that fails is reported under the name of what was looked up.
	style := strings.Replace(styleFile, "Version:", "Template: outage-theme\nVersion:", 1)
	result := runInit(t, newPackage(t, map[string]string{"style.css": style}), "--existing")
	if want := "warn: parent theme outage-theme is left out of wpm.json, looking it up failed: connection refused"; !strings.Contains(result.output, want) {
		t.Errorf("output %q does not contain %q", result.output, want)
	}
}

func TestInitExistingRequiredPluginIsNoTheme(t *testing.T) {
	plugin := strings.Replace(pluginFile, "unknown-plugin", "parent-theme", 1)
	result := runInit(t, newPackage(t, map[string]string{"my-package.php": plugin}), "--existing")
	if want := map[string]any{"woocommerce": "2.3.4"}; !reflect.DeepEqual(result.config["dependencies"], want) {
		t.Errorf("got dependencies %v, want %v", result.config["dependencies"], want)
	}
}
