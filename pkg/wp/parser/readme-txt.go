package parser

import (
	"cmp"
	"slices"
	"strings"
)

// maxShortDescription is the longest short description that fits in wpm.json.
// Longer ones are kept in the body so that no text is lost.
const maxShortDescription = 512

// Readme is a parsed WordPress readme.txt.
//
// Versions are bare version numbers; a value without one is left empty. The other
// fields are untrusted plain text: they may hold "<" and "&" and must be escaped
// when placed into HTML.
type Readme struct {
	ShortDescription string
	Tags             []string
	Requires         string
	Tested           string
	RequiresPHP      string
	License          string

	// Sections holds the body in source order.
	Sections []Section

	hasHeaders bool

	// intro is the text that is only in ShortDescription, not in the body.
	intro []string

	// description is the value of a "Description" header, copied from the main
	// plugin file. It only stands in for a missing short description.
	description string
}

type headerKey uint8

const (
	headerNone    headerKey = iota // not a "Key: value" line
	headerUnknown                  // may as well be a sentence with a colon
	headerForeign                  // known, but not specific to readmes
	headerDescription
	headerLicense

	// Only WordPress readmes have the headers from here on.
	headerReadme // known, but its value is not used
	headerTags
	headerRequires
	headerTested
	headerRequiresPHP
)

// readmeHeaders holds the names WordPress.org knows. The names below them are not
// official, but published readmes have them in and right after the header block.
var readmeHeaders = map[string]headerKey{
	"contributors":      headerReadme,
	"donate link":       headerReadme,
	"stable tag":        headerReadme,
	"tags":              headerTags,
	"requires at least": headerRequires,
	"requires":          headerRequires,
	"tested up to":      headerTested,
	"tested":            headerTested,
	"requires php":      headerRequiresPHP,
	"license":           headerLicense,
	"license uri":       headerForeign,

	"short description": headerDescription,
	"description":       headerDescription,
	"theme name":        headerForeign,
	"author":            headerForeign,
	"author uri":        headerForeign,
}

// ParseReadme parses the contents of a readme.txt.
//
// It accepts what the WordPress.org parser accepts and additionally recovers from
// mistakes that published readmes contain: text above the title, headers below
// the description, wrapped tags and legacy encodings. It never fails; input that
// is not a readme yields an empty result or a lone description.
func ParseReadme(content []byte) *Readme {
	r := new(Readme)
	lead, lines := cutTitle(splitLines(decodeText(content)))
	lines = r.parseHeaders(lines)

	intro, body := splitIntro(lines)
	intro = r.parseLateHeaders(intro)
	if len(lead) > 0 {
		// The blank line stays even if nothing follows it: text above the title is
		// often a copyright notice, which has to remain in the body.
		intro = slices.Concat(lead, []string{""}, intro)
	}
	r.Sections = splitSections(body)
	r.placeIntro(intro)
	r.ShortDescription = cmp.Or(r.ShortDescription, r.description)
	return r
}

// HasHeaders reports whether the readme carried a header that only WordPress.org
// readmes have, which tells a plugin readme apart from an ordinary README.
func (r *Readme) HasHeaders() bool {
	return r.hasHeaders
}

// cutTitle removes the title line. Text above the title is returned as lead.
func cutTitle(lines []string) (lead, rest []string) {
	lead, title, rest := splitTitle(lines)
	if strings.EqualFold(title, "plugin name") {
		// The template title was left in place, often with the real name below.
		var more []string
		more, _, rest = splitTitle(rest)
		lead = slices.Concat(lead, more)
	}
	return lead, rest
}

func splitTitle(lines []string) (lead []string, title string, rest []string) {
	lines = skipDecoration(lines)
	at := findTitle(lines)
	if at < 0 {
		return nil, "", lines
	}
	return trimBlank(lines[:at]), strings.Trim(lines[at], "#= \t"), skipDecoration(lines[at+1:])
}

// findTitle returns the index of the title line or -1. The title is the first
// "== heading ==" if a header follows it, else the first line if it is marked up
// as a heading or followed by a header.
func findTitle(lines []string) int {
	if len(lines) == 0 {
		return -1
	}
	for i, line := range lines {
		if key, _ := parseHeader(line); key > headerUnknown {
			break
		}
		if isSectionStart(line) {
			if strings.HasPrefix(line, "==") && startsWithHeader(lines[i+1:]) {
				return i
			}
			break
		}
	}

	title := strings.TrimSpace(lines[0])
	key, _ := parseHeader(title)
	switch {
	case key > headerUnknown:
		return -1
	case title[0] == '=', title[0] == '#':
		if sectionKind(title) == SectionOther {
			return 0
		}
	case len(lines) > 1 && isRuleOf(strings.TrimSpace(lines[1]), "=-"), startsWithHeader(lines[1:]):
		return 0
	}
	return -1
}

func startsWithHeader(lines []string) bool {
	lines = skipDecoration(lines)
	if len(lines) == 0 {
		return false
	}
	key, _ := parseHeader(lines[0])
	return key > headerUnknown
}

// skipDecoration drops leading blank lines and lines drawn from rule characters.
func skipDecoration(lines []string) []string {
	at := slices.IndexFunc(lines, func(line string) bool { return line != "" && !isRule(line) })
	if at < 0 {
		return nil
	}
	return lines[at:]
}

// isRule reports whether line is drawn from rule characters.
func isRule(line string) bool {
	return isRuleOf(strings.TrimSpace(line), "=-*_~# ")
}

// parseHeaders consumes the "Key: value" block at the start of lines and returns
// what follows it.
//
// As on WordPress.org, every "Key: value" line up to the first blank line belongs
// to the block, and only known headers do after one. Without any known header the
// lines are text, such as "Instructions:" above a list.
func (r *Readme) parseHeaders(lines []string) []string {
	known, afterBlank := false, false
	i := 0
	for ; i < len(lines); i++ {
		if lines[i] == "" {
			afterBlank = true
			continue
		}
		key, value := parseHeader(lines[i])
		if key == headerNone || key == headerUnknown && afterBlank {
			break
		}
		if key == headerTags {
			end := listEnd(lines, i)
			value += strings.Join(lines[i+1:end+1], "")
			i = end
		}
		r.setHeader(key, value)
		known, afterBlank = known || key != headerUnknown, false
	}
	if !known {
		return lines
	}
	return lines[i:]
}

// listEnd returns the index of the last line of the list that starts at lines[i].
// A list is wrapped as long as its lines end with a comma.
func listEnd(lines []string, i int) int {
	for strings.HasSuffix(lines[i], ",") && i+1 < len(lines) && lines[i+1] != "" &&
		!strings.Contains(lines[i+1], ":") && !isSectionStart(lines[i+1]) {
		i++
	}
	return i
}

// parseLateHeaders extracts the header block from the text before the first
// section, for authors who put the description above the headers. The block has
// to start with a header that only readmes have, because themes list the
// licenses of bundled libraries in a similar format.
func (r *Readme) parseLateHeaders(lines []string) []string {
	for i, line := range lines {
		key, value := parseHeader(line)
		if (key == headerRequires || key == headerTested) && parsePlatformVersion(wpVersionRe, value) == "" {
			continue // a sentence that starts with "Requires:" or "Tested:"
		}
		if key >= headerReadme {
			return trimBlank(slices.Concat(lines[:i], r.parseHeaders(lines[i:])))
		}
	}
	return lines
}

// parseHeader splits a "Key: value" line. As on WordPress.org, the key may be
// decorated with Markdown emphasis or a list marker.
func parseHeader(line string) (key headerKey, value string) {
	line = strings.TrimSpace(line)
	if line == "" || line[0] == '=' || line[0] == '#' {
		return headerNone, ""
	}
	name, value, ok := strings.Cut(line, ":")
	if !ok || strings.HasPrefix(value, "//") { // a sentence with a URL
		return headerNone, ""
	}
	name = strings.ToLower(strings.Trim(name, " \t*-"))
	return max(headerUnknown, readmeHeaders[name]), strings.Trim(value, " \t*")
}

// setHeader stores the first usable value of a header.
func (r *Readme) setHeader(key headerKey, value string) {
	r.hasHeaders = r.hasHeaders || key >= headerReadme
	switch key {
	case headerTags:
		if r.Tags == nil {
			r.Tags = parseList(value)
		}
	case headerRequires:
		r.Requires = cmp.Or(r.Requires, parsePlatformVersion(wpVersionRe, value))
	case headerTested:
		r.Tested = cmp.Or(r.Tested, parsePlatformVersion(wpVersionRe, value))
	case headerRequiresPHP:
		r.RequiresPHP = cmp.Or(r.RequiresPHP, parsePlatformVersion(phpVersionRe, value))
	case headerLicense:
		r.License = cmp.Or(r.License, licenseName(value))
	case headerDescription:
		r.description = cmp.Or(r.description, plainText(value))
	case headerNone, headerUnknown, headerForeign, headerReadme:
	}
}

// splitIntro separates the text before the first section from the sections.
func splitIntro(lines []string) (intro, body []string) {
	at := slices.IndexFunc(lines, isSectionStart)
	if at < 0 {
		return trimBlank(lines), nil
	}
	return trimBlank(lines[:at]), lines[at:]
}

// placeIntro derives the short description from the text before the first
// section. Text beyond a short description belongs to the Description section,
// as does the short description itself when there is no such section.
func (r *Readme) placeIntro(intro []string) {
	// complete is set when the short description covers the whole intro.
	complete := false
	for start := 0; start < len(intro) && r.ShortDescription == ""; {
		end := start
		for end < len(intro) && intro[end] != "" && !isRule(intro[end]) {
			end++
		}
		if text := proseText(intro[start:end]); text != "" {
			r.ShortDescription = text
			complete = start == 0 && end == len(intro) && len(text) <= maxShortDescription
		}
		start = end + 1
	}

	if len(intro) == 0 {
		return
	}
	at := slices.IndexFunc(r.Sections, func(s Section) bool {
		return s.Kind == SectionDescription && len(s.lines) > 0
	})
	if at < 0 {
		description := Section{Kind: SectionDescription, Title: sectionTitles[SectionDescription], lines: intro}
		r.Sections = slices.Insert(r.Sections, 0, description)
		return
	}
	r.intro = intro
	if !complete {
		r.KeepIntro()
	}
}

// KeepIntro puts the short description into the body. It is for callers that do
// not publish ShortDescription, so that its text is not lost.
func (r *Readme) KeepIntro() {
	at := slices.IndexFunc(r.Sections, func(s Section) bool {
		return s.Kind == SectionDescription && len(s.lines) > 0
	})
	if len(r.intro) == 0 || at < 0 {
		return
	}
	s := &r.Sections[at]
	s.lines = slices.Concat(r.intro, []string{""}, s.lines)
	r.intro = nil
}

// proseText joins the lines of a paragraph. It returns "" for one that cannot
// serve as a description: a heading, a list, a label, a bare link or several
// headers.
func proseText(lines []string) string {
	headers := 0
	for _, line := range lines {
		if key, _ := parseHeader(line); key != headerNone {
			headers++
		}
	}
	text := plainText(strings.Join(lines, " "))
	switch {
	case headers > 1,
		text == "",
		strings.IndexByte("=#*-", text[0]) >= 0,
		strings.HasSuffix(text, ":"),
		strings.HasPrefix(text, "http") && !strings.Contains(text, " "):
		return ""
	}
	return text
}
