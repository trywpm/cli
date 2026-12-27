package init

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/Masterminds/semver/v3"
	"github.com/morikuni/aec"
	"github.com/spf13/cobra"

	"go.wpm.so/cli/cli/command"
	"go.wpm.so/cli/cli/command/completion"
	"go.wpm.so/cli/pkg/api"
	"go.wpm.so/cli/pkg/output"
	"go.wpm.so/cli/pkg/pm/registry"
	"go.wpm.so/cli/pkg/pm/wpmjson"
	"go.wpm.so/cli/pkg/pm/wpmjson/types"
	"go.wpm.so/cli/pkg/pm/wpmjson/validator"
	"go.wpm.so/cli/pkg/version"
	"go.wpm.so/cli/pkg/wp/parser"
)

const (
	defaultVersion = "1.0.0"
	defaultType    = "plugin"
	defaultLicense = "GPL-2.0-or-later"
)

const (
	// maxReadmeSize is the part of a readme that is read. The largest of 5,400
	// published ones has 192 KiB, and publish cuts readme.md at 100 KiB.
	maxReadmeSize = 512 * 1024

	// maxDescription is the longest description wpm.json allows, in bytes.
	maxDescription = 512
)

type initOptions struct {
	yes         bool
	name        string
	version     string
	existing    bool
	license     string
	packageType string
}

// existingProjectFiles holds the paths of the files found, "" for missing ones.
type existingProjectFiles struct {
	readmeTxt string
	readmeMd  string
	wpmJson   string
	skipped   []string // names of files init would read if they were regular files
}

func NewInitCommand(wpmCli command.Cli) *cobra.Command {
	var opts initOptions

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize a new WordPress package or init wpm in existing project",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if opts.existing {
				return runExistingInit(cmd.Context(), wpmCli, &opts)
			}
			return runNewInit(cmd.Context(), wpmCli, &opts)
		},
	}

	flags := cmd.Flags()
	flags.BoolVarP(&opts.yes, "yes", "y", false, "Skip prompts and use default values")
	flags.BoolVar(&opts.existing, "existing", false, "Init wpm.json for an existing project")
	flags.StringVar(&opts.name, "name", "", "Package name")
	flags.StringVar(&opts.version, "version", "", "Semver-compliant version")
	flags.StringVar(&opts.license, "license", "", "Package license")
	flags.StringVar(&opts.packageType, "type", "", "Package type (plugin, theme)")

	_ = cmd.RegisterFlagCompletionFunc("type", completion.PackageTypes())
	_ = cmd.RegisterFlagCompletionFunc("license", completion.PackageLicenses())

	return cmd
}

func runNewInit(ctx context.Context, wpmCli command.Cli, opts *initOptions) error {
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get current working directory: %w", err)
	}

	wpmConfigFilePath := filepath.Join(cwd, wpmjson.ConfigFile)
	if _, err := os.Stat(wpmConfigFilePath); err == nil {
		return fmt.Errorf("%s already exists in %s", wpmjson.ConfigFile, cwd)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to check for existing %s: %w", wpmjson.ConfigFile, err)
	}

	opts.name = cmp.Or(opts.name, filepath.Base(cwd))
	opts.version = cmp.Or(opts.version, defaultVersion)
	opts.license = cmp.Or(opts.license, defaultLicense)

	if opts.yes || !wpmCli.Out().IsTerminal() {
		err = validateOptions(opts)
	} else {
		opts.packageType = cmp.Or(opts.packageType, defaultType)
		err = promptForOptions(ctx, wpmCli, opts)
	}
	if err != nil {
		return err
	}

	wpmCfg := wpmjson.New()
	wpmCfg.Name = opts.name
	wpmCfg.Version = opts.version
	wpmCfg.License = opts.license
	wpmCfg.Type = types.PackageType(opts.packageType)

	if err := wpmCfg.Write(cwd); err != nil {
		return fmt.Errorf("failed to write wpm.json: %w", err)
	}

	_, _ = fmt.Fprintf(wpmCli.Out(), "config created at %s\n", wpmConfigFilePath)

	return nil
}

// readMainFile reads the headers of the package's main file: style.css for
// themes, the main plugin file for plugins. If there is none, --version has to
// supply the one value init cannot do without.
func readMainFile(wpmCli command.Cli, cwd string, opts *initOptions) (packageMeta, error) {
	var meta packageMeta
	var err error
	switch opts.packageType {
	case string(types.TypeTheme):
		meta, err = readStylesheet(cwd)
	case string(types.TypePlugin):
		var path string
		if path, meta, err = findMainPluginFile(cwd, opts.name); err == nil {
			_, _ = fmt.Fprintf(wpmCli.Out(), "main plugin file found: %s\n", path)
		}
	default:
		return meta, fmt.Errorf("unsupported package type for existing project init: %s", opts.packageType)
	}
	if opts.version != "" {
		return meta, nil
	}
	return meta, err
}

// resolveVersion picks --version, which has to be strict semver, or else the
// version of the main file normalized to strict semver. It warns if both are
// given and differ.
func resolveVersion(wpmCli command.Cli, flag, header string) (string, error) {
	if flag != "" {
		if err := validator.IsValidVersion(flag); err != nil {
			return "", fmt.Errorf("version %w", err)
		}
		if header != "" && flag != header {
			warn(wpmCli, "provided version (%s) differs from version in parsed headers (%s)", flag, header)
		}
		return flag, nil
	}
	if header == "" {
		return "", errors.New("unable to determine version; please specify it with --version")
	}
	v, err := version.Normalize(header)
	if err != nil {
		return "", fmt.Errorf("invalid version format: %w", err)
	}
	return v, nil
}

// warn prints a line to stderr.
func warn(wpmCli command.Cli, format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	wpmCli.Output().PrettyErrorln(output.Text{
		Plain: "warn: " + message,
		Fancy: aec.YellowF.Apply("warn:") + " " + message,
	})
}

func runExistingInit(ctx context.Context, wpmCli command.Cli, opts *initOptions) error {
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get current working directory: %w", err)
	}

	baseFiles, err := findExistingProjectFiles(cwd)
	if err != nil {
		return err
	}

	if baseFiles.wpmJson != "" {
		_, _ = fmt.Fprintf(wpmCli.Out(), "%s already exists at %s, skipping init.\n", wpmjson.ConfigFile, baseFiles.wpmJson)
		return nil
	}
	for _, name := range baseFiles.skipped {
		warn(wpmCli, "%s is ignored because it is not a regular file", name)
	}

	opts.name = cmp.Or(opts.name, filepath.Base(cwd))
	if opts.packageType == "" {
		opts.packageType = detectPackageType(cwd)
		_, _ = fmt.Fprintf(wpmCli.Out(), "using package type: %s\n", opts.packageType)
	}

	readme, err := parseReadme(baseFiles)
	if err != nil {
		return err
	}

	meta, err := readMainFile(wpmCli, cwd, opts)
	if err != nil {
		return err
	}

	wpmCfg := buildWpmConfig(opts, meta, readme)
	if wpmCfg.Description != readme.ShortDescription {
		readme.KeepIntro() // or this text would be in neither file
	}
	if wpmCfg.Version, err = resolveVersion(wpmCli, opts.version, meta.version); err != nil {
		return err
	}
	if wpmCfg.Dependencies, err = resolveDependencies(ctx, wpmCli, opts.name, meta); err != nil {
		return err
	}
	if err := wpmCfg.Validate(); err != nil {
		return err
	}

	// create wpm.json file
	if err := wpmCfg.Write(cwd); err != nil {
		return err
	}

	// create readme.md from readme.txt if it exists
	if baseFiles.readmeTxt != "" && baseFiles.readmeMd == "" {
		readmeMdPath := strings.TrimSuffix(baseFiles.readmeTxt, filepath.Ext(baseFiles.readmeTxt)) + ".md"
		if err := os.WriteFile(readmeMdPath, readme.Markdown(), 0o644); err != nil {
			warn(wpmCli, "failed to write %s: %v", readmeMdPath, err)
		} else {
			_, _ = fmt.Fprintf(wpmCli.Out(), "%s created from readme.txt\n", filepath.Base(readmeMdPath))
		}
	}

	_, _ = fmt.Fprintf(wpmCli.Out(), "%s created at %s\n", wpmjson.ConfigFile, filepath.Join(cwd, wpmjson.ConfigFile))

	return nil
}

// parseReadme parses readme.txt. Like WordPress.org, it falls back to a readme.md
// for metadata, provided that file has readme headers and is not just a project
// README. The fallback is optional, so a readme.md that cannot be read is no error.
func parseReadme(files existingProjectFiles) (*parser.Readme, error) {
	if files.readmeTxt != "" {
		content, err := readReadme(files.readmeTxt)
		if err != nil {
			return nil, err
		}
		return parser.ParseReadme(content), nil
	}
	content, _ := readReadme(files.readmeMd)
	if readme := parser.ParseReadme(content); readme.HasHeaders() {
		return readme, nil
	}
	return &parser.Readme{}, nil
}

// readReadme returns the lines within the first maxReadmeSize bytes of a file. Like
// the header functions of the parser, it only reads regular files: a link in a
// third-party package could publish a file from outside of it, and opening a named
// pipe blocks.
func readReadme(path string) ([]byte, error) {
	if info, err := os.Lstat(path); err != nil {
		return nil, fmt.Errorf("failed to read readme: %w", err)
	} else if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("failed to read readme: %s is not a regular file", path)
	}
	file, err := os.Open(path) //nolint:gosec // path comes from the listing of the project directory
	if err != nil {
		return nil, fmt.Errorf("failed to read readme: %w", err)
	}
	defer func() { _ = file.Close() }()

	content, err := io.ReadAll(io.LimitReader(file, maxReadmeSize))
	if err != nil {
		return nil, fmt.Errorf("failed to read readme: %w", err)
	}
	if len(content) == maxReadmeSize { // half a line may end in half a character
		content = content[:bytes.LastIndexByte(content, '\n')+1]
	}
	return content, nil
}

// optionField is an option of the new project mode.
type optionField struct {
	name     string
	prompt   string
	value    *string
	validate func(string) error
}

func optionFields(opts *initOptions) []optionField {
	return []optionField{
		{"name", "package name", &opts.name, validator.IsValidPackageName},
		{"version", "version", &opts.version, validator.IsValidVersion},
		{"license", "license", &opts.license, validator.IsValidLicense},
		{"type", "type", &opts.packageType, func(value string) error {
			return validator.IsValidPackageType(types.PackageType(value))
		}},
	}
}

func validateOptions(opts *initOptions) error {
	for _, field := range optionFields(opts) {
		if *field.value == "" {
			continue // only the type has no default
		}
		if err := field.validate(*field.value); err != nil {
			return fmt.Errorf("%s %w", field.name, err)
		}
	}
	return nil
}

// promptForOptions asks for every option, offering its current value as default.
func promptForOptions(ctx context.Context, wpmCli command.Cli, opts *initOptions) error {
	for _, field := range optionFields(opts) {
		for {
			input, err := command.PromptForInput(ctx, wpmCli.In(), wpmCli.Out(), fmt.Sprintf("%s (%s): ", field.prompt, *field.value))
			if err != nil {
				return fmt.Errorf("failed to get prompt input: %w", err)
			}
			value := cmp.Or(input, *field.value)
			if err := field.validate(value); err != nil {
				_, _ = fmt.Fprintf(wpmCli.Err(), "%s %s\n", field.name, err)
				continue
			}
			*field.value = value
			break
		}
	}
	return nil
}

func findExistingProjectFiles(cwd string) (existingProjectFiles, error) {
	var paths existingProjectFiles
	files, err := os.ReadDir(cwd)
	if err != nil {
		return paths, fmt.Errorf("failed to read current directory: %w", err)
	}

	for _, file := range files {
		fullPath := filepath.Join(cwd, file.Name())
		name := strings.ToLower(file.Name())
		if !file.Type().IsRegular() && (name == "readme.txt" || name == "style.css") {
			paths.skipped = append(paths.skipped, file.Name())
			continue
		}
		switch name {
		case "readme.txt":
			paths.readmeTxt = fullPath
		case "readme.md":
			paths.readmeMd = fullPath // whatever it is, init must not write to it
		case wpmjson.ConfigFile:
			paths.wpmJson = fullPath
		}
	}

	return paths, nil
}

// findMainPluginFile returns the main file of the plugin in dir. WordPress lists
// every PHP file with a "Plugin Name" header as a plugin of its own, so a package
// may have several. The one named after the package is the main file by convention;
// without it, the first in alphabetical order is as good a guess as any.
func findMainPluginFile(dir, name string) (string, packageMeta, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return "", packageMeta{}, fmt.Errorf("failed to read current directory for plugin files: %w", err)
	}

	var candidates []string
	for _, file := range files {
		ext := filepath.Ext(file.Name())
		if !strings.EqualFold(ext, ".php") {
			continue
		}
		at := len(candidates)
		if strings.EqualFold(strings.TrimSuffix(file.Name(), ext), name) {
			at = 0
		}
		candidates = slices.Insert(candidates, at, filepath.Join(dir, file.Name()))
	}

	for _, path := range candidates {
		h, err := parser.GetPluginHeaders(path)
		if err != nil || h.Name == "" {
			continue
		}
		return path, packageMeta{
			version:     h.Version,
			author:      h.Author,
			description: h.Description,
			license:     h.License,
			homepage:    h.PluginURI,
			requiresWP:  h.RequiresWP,
			requiresPHP: h.RequiresPHP,
			tags:        h.Tags,
			plugins:     h.RequiresPlugins,
		}, nil
	}
	return "", packageMeta{}, errors.New("failed to identify main plugin file: no PHP file with a Plugin Name header found")
}

// readStylesheet reads the headers of the theme in dir.
func readStylesheet(dir string) (packageMeta, error) {
	h, err := parser.GetThemeHeaders(filepath.Join(dir, "style.css"))
	if err != nil {
		return packageMeta{}, fmt.Errorf("failed to read the theme headers in style.css: %w", err)
	}
	return packageMeta{
		themeName:   h.Name,
		version:     h.Version,
		author:      h.Author,
		description: h.Description,
		license:     h.License,
		homepage:    h.ThemeURI,
		requiresWP:  h.RequiresWP,
		requiresPHP: h.RequiresPHP,
		testedUpTo:  h.TestedUpTo,
		tags:        h.Tags,
		parent:      h.Template,
	}, nil
}

// packageMeta is the metadata of a main file. themeName, testedUpTo and parent are
// only set for themes: wpm reads what a plugin was tested up to from its readme,
// and only a child theme has a parent. Only plugins require other plugins.
type packageMeta struct {
	themeName   string
	version     string
	author      string
	description string
	license     string
	homepage    string
	requiresWP  string
	requiresPHP string
	testedUpTo  string
	tags        []string
	plugins     []string
	parent      string
}

// buildWpmConfig merges the options with the metadata of the main file and the
// readme. Values that wpm.json does not allow are left out, except for options:
// those must not be dropped silently.
//
// WordPress enforces the requirements of the main file, so they win. License, tags
// and "Tested up to" come from the readme first. For the description the main file
// of a theme wins and the readme of a plugin, which are the texts WordPress.org
// shows.
func buildWpmConfig(opts *initOptions, meta packageMeta, readme *parser.Readme) *wpmjson.Config {
	cfg := wpmjson.New()
	cfg.Name = opts.name
	cfg.Type = types.PackageType(opts.packageType)
	cfg.License = cmp.Or(opts.license, firstValid(validator.IsValidLicense, readme.License, meta.license))
	cfg.Author = firstValid(validator.IsValidAuthor, meta.author)
	cfg.Homepage = firstValid(validator.IsValidHomepage, meta.homepage)

	if cfg.Type == types.TypeTheme {
		cfg.Description = pickDescription(meta.description, readme.ShortDescription)
	} else {
		cfg.Description = pickDescription(readme.ShortDescription, meta.description)
	}

	if cfg.Tags = sanitizeTags(readme.Tags); len(cfg.Tags) == 0 {
		cfg.Tags = sanitizeTags(meta.tags)
	}

	cfg.Requires = buildRequires(
		cmp.Or(meta.requiresWP, readme.Requires),
		cmp.Or(meta.requiresPHP, readme.RequiresPHP),
		cmp.Or(readme.Tested, meta.testedUpTo),
	)
	return cfg
}

// firstValid returns the first value that passes validate, or "".
func firstValid(validate func(string) error, values ...string) string {
	for _, value := range values {
		if validate(value) == nil {
			return value
		}
	}
	return ""
}

// pickDescription returns the first candidate that can serve as a description,
// cut to the length wpm.json allows.
func pickDescription(candidates ...string) string {
	for _, candidate := range candidates {
		candidate = trimDescription(candidate)
		if isProse(candidate) && validator.IsValidDescription(candidate) == nil {
			return candidate
		}
	}
	return ""
}

// isProse reports whether s has more to say than a heading such as
// "Description -----". That takes two words, or one in a script such as Japanese,
// which does not separate words.
func isProse(s string) bool {
	words := 0
	for word := range strings.FieldsSeq(s) {
		letters := 0
		for _, r := range word {
			if unicode.IsLetter(r) {
				if letters++; r > unicode.MaxASCII {
					return true
				}
			}
		}
		if letters >= 2 {
			words++
		}
	}
	return words >= 2
}

// trimDescription shortens s to at most maxDescription bytes. It cuts after a
// sentence if that keeps at least half of the text, and between words otherwise.
func trimDescription(s string) string {
	if len(s) <= maxDescription {
		return s
	}
	const ellipsis = "…"

	// Truncating may split a multi-byte character.
	cut := strings.ToValidUTF8(s[:maxDescription], "")
	if before, _, ok := strings.CutLast(cut, ". "); ok && len(before) >= maxDescription/2 {
		return before + "."
	}
	cut = strings.ToValidUTF8(s[:maxDescription-len(ellipsis)], "")
	if before, _, ok := strings.CutLast(cut, " "); ok && len(before) >= maxDescription/2 {
		cut = before
	}
	return strings.TrimRight(cut, " ,;:.") + ellipsis
}

// resolveDependencies pins the packages that the main file of the package called
// name depends on to their latest version in the registry: the plugins that a
// plugin requires, and the parent of a child theme. Those the registry does not
// have as a package of that type are left out. It returns nil if none remain.
func resolveDependencies(ctx context.Context, wpmCli command.Cli, name string, meta packageMeta) (*types.Dependencies, error) {
	kind, label, required := types.TypePlugin, "required plugin", meta.plugins
	if meta.parent != "" {
		kind, label, required = types.TypeTheme, "parent theme", []string{meta.parent}
	}
	var slugs []string
	for _, slug := range required {
		if slug != name && validator.IsValidPackageName(slug) == nil && !slices.Contains(slugs, slug) {
			slugs = append(slugs, slug)
		}
	}
	if len(slugs) == 0 {
		return nil, nil
	}
	if len(slugs) > validator.MaxDependencies { // each one is a request
		warn(wpmCli, "wpm.json allows %d dependencies, ignoring these %ss: %s",
			validator.MaxDependencies, label, strings.Join(slugs[validator.MaxDependencies:], ", "))
		slugs = slugs[:validator.MaxDependencies]
	}

	client, err := wpmCli.RegistryClient()
	if err != nil {
		return nil, err
	}
	dependencies := types.Dependencies{}
	for _, slug := range slugs {
		latest, err := latestVersion(ctx, client, slug, kind)
		if err != nil {
			warn(wpmCli, "%s %s is left out of wpm.json, looking it up failed: %v", label, slug, err)
		} else if latest != "" {
			dependencies[slug] = latest
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err // the lookups were interrupted
	}
	if len(dependencies) == 0 {
		return nil, nil
	}
	return &dependencies, nil
}

// latestVersion returns the latest version of the package called name if the
// registry has it as a package of the given type, and "" if it does not. A plugin
// and a theme can have the same name on WordPress.org.
func latestVersion(ctx context.Context, client registry.Client, name string, kind types.PackageType) (string, error) {
	pkg, err := client.GetPackageManifest(ctx, name, "latest")
	httpErr, _ := errors.AsType[*api.HTTPError](err)
	switch {
	case err == nil && pkg.Type == kind && validator.IsValidVersion(pkg.Version) == nil:
		return pkg.Version, nil
	case err == nil, ctx.Err() != nil, httpErr != nil && httpErr.StatusCode == http.StatusNotFound:
		return "", nil
	}
	return "", err
}

// sanitizeTags drops invalid tags and case-insensitive duplicates, keeps the first
// five and sorts them.
func sanitizeTags(tags []string) []string {
	var valid []string
	for _, tag := range tags {
		if len(valid) == 5 {
			break
		}
		isDuplicate := slices.ContainsFunc(valid, func(v string) bool { return strings.EqualFold(v, tag) })
		if !isDuplicate && validator.ValidateTags([]string{tag}) == nil {
			valid = append(valid, tag)
		}
	}
	slices.Sort(valid)
	return valid
}

// buildRequires turns bare versions into constraints. The version the package was
// tested up to is the upper bound of the WordPress range. It returns nil if there
// is nothing to require.
func buildRequires(wpRequires, phpRequires, testedUpTo string) *types.Requires {
	var requires types.Requires
	if minWP, err := semver.NewVersion(wpRequires); err == nil {
		requires.WP = ">=" + wpRequires
		// An upper bound that was never updated would make the range empty.
		if maxWP, err := semver.NewVersion(testedUpTo); err == nil && maxWP.GreaterThan(minWP) {
			// A package tested with 7.1.5 also runs on 7.1.6.
			requires.WP += fmt.Sprintf(" <=%d.%d", maxWP.Major(), maxWP.Minor())
		}
	}
	if _, err := semver.NewVersion(phpRequires); err == nil {
		requires.PHP = ">=" + phpRequires
	}
	if requires == (types.Requires{}) {
		return nil
	}
	return &requires
}

// detectPackageType tells themes from plugins. Many plugins have a style.css, but
// not one that names a theme.
func detectPackageType(cwd string) string {
	if meta, _ := readStylesheet(cwd); meta.themeName != "" {
		return string(types.TypeTheme)
	}
	return string(types.TypePlugin)
}
