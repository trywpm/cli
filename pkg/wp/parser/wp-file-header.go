package parser

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

// maxHeaderBytes is the part of a file WordPress searches for headers.
const maxHeaderBytes = 8 * 1024

// phpSpace holds the characters that trim() removes in PHP.
const phpSpace = " \t\n\r\x00\v"

// PluginFileHeaders holds the headers of a plugin's main file.
//
// The fields are plain text from an untrusted source: markup is removed, but the
// text can still contain "<" or "&" and has to be escaped when it is placed into
// HTML. Required versions are bare version numbers. A value that cannot be used is
// left empty.
//
// "Tested up to" is not among the fields: wpm reads it from a plugin's readme.
type PluginFileHeaders struct {
	Name            string
	Author          string
	Description     string
	License         string
	PluginURI       string
	Version         string
	RequiresPHP     string
	RequiresWP      string
	RequiresPlugins []string
	Tags            []string
}

// ThemeFileHeaders holds the headers of a theme's style.css. As in
// PluginFileHeaders, the fields are untrusted plain text.
type ThemeFileHeaders struct {
	Name        string
	Author      string
	Description string
	License     string
	ThemeURI    string
	Version     string
	RequiresWP  string
	RequiresPHP string
	TestedUpTo  string
	Tags        []string

	// Template is the slug of the parent theme. Only child themes have one.
	Template string
}

// fileHeaders lists the names of the headers that are read, in lower case.
var fileHeaders = []string{
	"plugin name",
	"theme name",
	"plugin uri",
	"theme uri",
	"version",
	"description",
	"author",
	"license",
	"tags",
	"requires at least",
	"requires php",
	"requires plugins",
	"tested up to",
	"template",
}

// GetPluginHeaders reads the headers of a plugin file. The name is empty if the
// file is not a main plugin file for WordPress.
func GetPluginHeaders(filePath string) (PluginFileHeaders, error) {
	data, err := readFileHead(filePath)
	if err != nil {
		return PluginFileHeaders{}, err
	}
	return ParsePluginHeaders(data), nil
}

// GetThemeHeaders reads the headers of a theme's style.css.
func GetThemeHeaders(filePath string) (ThemeFileHeaders, error) {
	data, err := readFileHead(filePath)
	if err != nil {
		return ThemeFileHeaders{}, err
	}
	return ParseThemeHeaders(data), nil
}

// ParsePluginHeaders extracts plugin headers from the beginning of a PHP file.
func ParsePluginHeaders(data []byte) PluginFileHeaders {
	h := scanFileHeaders(data)
	return PluginFileHeaders{
		Name:            plainText(h["plugin name"]),
		Author:          parseAuthor(h["author"]),
		Description:     plainText(h["description"]),
		License:         licenseName(h["license"]),
		PluginURI:       parseURI(h["plugin uri"]),
		Version:         cleanSpace(h["version"]),
		RequiresPHP:     parsePlatformVersion(phpVersionRe, h["requires php"]),
		RequiresWP:      parsePlatformVersion(wpVersionRe, h["requires at least"]),
		RequiresPlugins: parsePluginSlugs(h["requires plugins"]),
		Tags:            parseList(h["tags"]),
	}
}

// ParseThemeHeaders extracts theme headers from the beginning of a style.css.
func ParseThemeHeaders(data []byte) ThemeFileHeaders {
	h := scanFileHeaders(data)
	return ThemeFileHeaders{
		Name:        plainText(h["theme name"]),
		Author:      parseAuthor(h["author"]),
		Description: plainText(h["description"]),
		License:     licenseName(h["license"]),
		ThemeURI:    parseURI(h["theme uri"]),
		Version:     cleanSpace(h["version"]),
		RequiresWP:  parsePlatformVersion(wpVersionRe, h["requires at least"]),
		RequiresPHP: parsePlatformVersion(phpVersionRe, h["requires php"]),
		TestedUpTo:  parsePlatformVersion(wpVersionRe, h["tested up to"]),
		Tags:        parseList(h["tags"]),
		Template:    parseSlug(h["template"]),
	}
}

// readFileHead reads the part of a file that can hold headers. Anything but a
// regular file is refused: opening a named pipe blocks, and a symbolic link,
// which "wpm publish" does not accept either, may point out of the package.
func readFileHead(filePath string) ([]byte, error) {
	info, err := os.Lstat(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file headers: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("failed to read file headers: %s is not a regular file", filePath)
	}

	file, err := os.Open(filePath) //nolint:gosec // filePath is supplied by the caller for header inspection
	if err != nil {
		return nil, fmt.Errorf("failed to read file headers: %w", err)
	}
	defer func() { _ = file.Close() }()

	buf := make([]byte, maxHeaderBytes)
	n, err := io.ReadFull(file, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, fmt.Errorf("failed to read file headers: %w", err)
	}
	return buf[:n], nil
}

// scanFileHeaders returns the header values that get_file_data() in WordPress
// reads. It matches
//
//	/^(?:[ \t]*<\?(?:php)?)?[ \t\/*#@]*Header Name:(.*)$/mi
//
// against the first 8 KiB. The first line with a header decides, even if its value
// is empty, and the value ends with its line or with the comment. Bytes that are
// not valid UTF-8 are decoded; apart from that, the values are WordPress's.
//
// ParsePluginHeaders and ParseThemeHeaders then clean them up:
//   - all: whitespace is collapsed, invisible characters are dropped
//   - names, description, author, tags: Markdown and HTML become plain text
//   - author: e-mail and web addresses in angle brackets are dropped
//   - license: cut at a URL
//   - URIs: a missing "https://" is added, anything but a web address is dropped
//   - requirements: reduced to the version number
//   - required plugins and template: only slugs are kept, in lowercase
func scanFileHeaders(data []byte) map[string]string {
	values := map[string]string{}
	rest := strings.ReplaceAll(string(data[:min(len(data), maxHeaderBytes)]), "\r", "\n")
	for {
		key, after, found := strings.Cut(rest, ":")
		if !found {
			return values
		}
		if _, line, ok := strings.CutLast(key, "\n"); ok {
			key = line
		}
		name := headerName(key)
		var value string
		value, rest, _ = strings.Cut(after, "\n")
		if _, seen := values[name]; seen || name == "" {
			continue
		}
		if value == "0" {
			value = "" // PHP takes "0" for an empty value
		}
		value, _, _ = strings.Cut(value, "*/")
		value, _, _ = strings.Cut(value, "?>")
		value = strings.Trim(value, phpSpace)
		if !utf8.ValidString(value) {
			value = repairUTF8(value)
		}
		values[name] = value
	}
}

// headerName returns the entry of fileHeaders that s, the part of a line before
// the colon, consists of apart from comment characters, or "" if there is none.
func headerName(s string) string {
	s = strings.TrimLeft(s, " \t")
	if after, ok := strings.CutPrefix(s, "<?"); ok {
		s = after
		if len(s) >= 3 && strings.EqualFold(s[:3], "php") {
			s = s[3:]
		}
	}
	s = strings.TrimLeft(s, " \t/*#@")
	for _, name := range fileHeaders {
		// The pattern ignores the case of ASCII letters only. Other letters that
		// EqualFold accepts for them are longer.
		if len(s) == len(name) && strings.EqualFold(s, name) {
			return name
		}
	}
	return ""
}

// contactDetails matches the address in "Jane Doe <jane@example.com>".
var contactDetails = regexp.MustCompile(`<[^<>\s]*(?:@|://)[^<>\s]*>`)

// parseAuthor removes contact details unless there is nothing else.
func parseAuthor(value string) string {
	return cmp.Or(plainText(contactDetails.ReplaceAllString(value, "")), plainText(value))
}

// parseURI returns a web address in its complete form, or "" if value is not
// one. Authors often leave out the scheme.
func parseURI(value string) string {
	value = cleanSpace(value)
	if strings.ContainsAny(value, " \u200c\u200d") {
		return ""
	}
	if !strings.Contains(value, "://") {
		value = "https://" + value
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.User != nil {
		return ""
	}
	if domain, tld, _ := strings.CutLast(u.Hostname(), "."); domain == "" || len(tld) < 2 {
		return ""
	}
	return value
}

// parsePluginSlugs returns the items of a "Requires Plugins" value that are
// WordPress.org slugs. Everything else is dropped, as WordPress does.
func parsePluginSlugs(value string) []string {
	var slugs []string
	for item := range strings.SplitSeq(value, ",") {
		if slug := parseSlug(item); slug != "" {
			slugs = append(slugs, slug)
		}
	}
	return slugs
}

// parseSlug returns value in lowercase if it is a WordPress.org slug, lowercase
// alphanumeric words joined by single hyphens, and "" otherwise. Authors write
// "WooCommerce", which can only mean woocommerce.
func parseSlug(value string) string {
	slug := strings.ToLower(strings.Trim(value, phpSpace))
	for word := range strings.SplitSeq(slug, "-") {
		if !isRuleOf(word, "abcdefghijklmnopqrstuvwxyz0123456789") {
			return ""
		}
	}
	return slug
}

// licenseName returns the name in a license value without the URL that authors
// like to append to it, as in "GPLv2 (https://www.gnu.org/licenses/gpl-2.0)".
func licenseName(value string) string {
	name, _, _ := strings.Cut(plainText(value), "http://")
	name, _, _ = strings.Cut(name, "https://")
	return strings.TrimRight(name, " -–—:,;|<([")
}
