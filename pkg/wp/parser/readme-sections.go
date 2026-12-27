package parser

import "strings"

// Section is a top-level section of a readme.
type Section struct {
	Kind  SectionKind
	Title string

	lines []string
}

// SectionKind identifies the sections WordPress.org gives a meaning to.
type SectionKind uint8

const (
	SectionOther SectionKind = iota
	SectionDescription
	SectionInstallation
	SectionFAQ
	SectionScreenshots
	SectionChangelog
	SectionUpgradeNotice
)

// sectionTitles holds the canonical title of every known section.
var sectionTitles = [...]string{
	SectionDescription:   "Description",
	SectionInstallation:  "Installation",
	SectionFAQ:           "Frequently Asked Questions",
	SectionScreenshots:   "Screenshots",
	SectionChangelog:     "Changelog",
	SectionUpgradeNotice: "Upgrade Notice",
}

// sectionKinds maps normalized titles, see normalizeKey, to known sections.
var sectionKinds = map[string]SectionKind{
	"description":              SectionDescription,
	"installation":             SectionInstallation,
	"faq":                      SectionFAQ,
	"faqs":                     SectionFAQ,
	"frequentlyaskedquestions": SectionFAQ,
	"screenshot":               SectionScreenshots,
	"screenshots":              SectionScreenshots,
	"changelog":                SectionChangelog,
	"upgradenotice":            SectionUpgradeNotice,
}

func sectionKind(title string) SectionKind {
	var buf [32]byte
	return sectionKinds[string(normalizeKey(buf[:], title))]
}

// splitSections splits the body, which starts with a section heading.
func splitSections(lines []string) []Section {
	sections := make([]Section, 0, 8)
	start := 0
	for i, line := range lines {
		title := sectionTitle(line)
		if title == "" {
			continue
		}
		if n := len(sections); n > 0 {
			if isRelease(sections[n-1].Kind, title) {
				continue // rendered as a subheading
			}
			sections[n-1].lines = trimBlank(lines[start:i])
		}
		kind := sectionKind(title)
		if kind != SectionOther {
			title = sectionTitles[kind]
		}
		sections = append(sections, Section{Kind: kind, Title: title})
		start = i + 1
	}
	if n := len(sections); n > 0 {
		sections[n-1].lines = trimBlank(lines[start:])
	}
	return sections
}

// isRelease reports whether a heading with section markup is really an entry of
// the current section, such as "== 1.0.2 ==" in a changelog.
func isRelease(parent SectionKind, title string) bool {
	if parent != SectionChangelog && parent != SectionUpgradeNotice {
		return false
	}
	title = strings.TrimPrefix(strings.ToLower(strings.TrimLeft(title, "[*")), "version")
	title = strings.TrimLeft(title, "v. ")
	rest := strings.TrimLeft(title, "0123456789")
	return rest != title && (rest == "" || len(rest) > 1 && strings.IndexByte(".-/", rest[0]) >= 0 && isDigit(rest[1]))
}

func isSectionStart(line string) bool {
	return sectionTitle(line) != ""
}

// sectionTitle returns the title of a section heading, "== Title ==" or
// "## Title", or "" for any other line. As on WordPress.org the closing marker is
// optional and additional equals signs are ignored.
func sectionTitle(line string) string {
	indent, line := indentation(line)
	isHash := strings.HasPrefix(line, "##") && !strings.HasPrefix(line, "###") && indent < 4 // else code
	if !isHash && !strings.HasPrefix(line, "==") {
		return ""
	}
	title := strings.Trim(line, line[:1]+" \t")
	if strings.IndexFunc(title, isWordRune) < 0 {
		return ""
	}
	return title
}
