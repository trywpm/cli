package parser

import (
	"regexp"
	"strings"
)

// parseList splits a comma-separated value into plain-text items.
func parseList(value string) []string {
	var items []string
	for item := range strings.SplitSeq(value, ",") {
		item = strings.Trim(plainText(item), " \"'#;,")
		if item != "" {
			items = append(items, item)
		}
	}
	return items
}

// wpVersionRe and phpVersionRe capture the version at the start of a header
// value. Text after it is ignored, so "6.0 or higher" gives 6.0. Only the name of
// the header's own product may precede it: "Requires at least: PHP 7.4" says
// nothing about WordPress.
var (
	wpVersionRe  = regexp.MustCompile(`(?i)^\s*(?:>=\s*)?(?:(?:wordpress|wp)\s*)?v?\s*(\d+(?:\.\d+){0,2})`)
	phpVersionRe = regexp.MustCompile(`(?i)^\s*(?:>=\s*)?(?:php\s*)?v?\s*(\d+(?:\.\d+){0,2})`)
)

// parsePlatformVersion returns the version that re finds in a WordPress or PHP
// version header, or an empty string when there is none.
func parsePlatformVersion(re *regexp.Regexp, value string) string {
	match := re.FindStringSubmatch(value)
	if match == nil {
		return ""
	}
	return match[1]
}
