package parser

import (
	"strings"
	"testing"
	"time"
)

const sampleReadme = `=== Sample Plugin ===
Contributors: alice, bob
Donate link: https://example.com/donate
Tags: gallery, images
Requires at least: 6.2
Tested up to: 6.9
Requires PHP: 7.4
Stable tag: 1.4.0
License: GPLv2 or later
License URI: https://www.gnu.org/licenses/gpl-2.0.html

Shows a gallery.

== Description ==

A *simple* gallery.

== Changelog ==

= 1.4.0 =
* Added captions
`

func TestParseReadmeHeaders(t *testing.T) {
	r := ParseReadme([]byte(sampleReadme))

	for _, tt := range []struct{ field, got, want string }{
		{"ShortDescription", r.ShortDescription, "Shows a gallery."},
		{"Tags", strings.Join(r.Tags, "|"), "gallery|images"},
		{"Requires", r.Requires, "6.2"},
		{"Tested", r.Tested, "6.9"},
		{"RequiresPHP", r.RequiresPHP, "7.4"},
		{"License", r.License, "GPLv2 or later"},
	} {
		if tt.got != tt.want {
			t.Errorf("%s = %q, want %q", tt.field, tt.got, tt.want)
		}
	}
	if !r.HasHeaders() {
		t.Error("HasHeaders() = false, want true")
	}
}

// Every case is a mistake found in published plugins and themes.
func TestParseReadmeSloppyHeaders(t *testing.T) {
	short := func(r *Readme) string { return r.ShortDescription }
	tags := func(r *Readme) string { return strings.Join(r.Tags, "|") }
	requires := func(r *Readme) string { return r.Requires }
	requiresPHP := func(r *Readme) string { return r.RequiresPHP }
	tested := func(r *Readme) string { return r.Tested }
	license := func(r *Readme) string { return r.License }

	for _, tt := range []struct {
		name  string
		input string
		get   func(*Readme) string
		want  string
	}{
		// A title that is not recognized ends up in the short description.
		{"markdown title", "# My Plugin #\nTags: a, b\n", short, ""},
		{"markdown title without headers", "# My Plugin\n\nThe text.\n", short, "The text."},
		{"underlined title", "My Plugin\n=========\nTags: a, b\n", short, ""},
		{"underlined title without headers", "My Plugin\n---------\nThe text.\n", short, "The text."},
		{"unmarked title", "My Plugin\nTags: a, b\n", short, ""},
		{"unmarked title above a rule", "My Plugin\n\n-----\nTags: a, b\n", short, ""},
		{"no title without headers", "My plugin.\n\nThe text.\n", short, "My plugin."},
		{"title with a colon", "My Plugin: Gallery\n=====\nTags: a, b\n", short, ""},
		{"lone line is text", "My plugin.\n", short, "My plugin."},
		{"template title alone", "=== Plugin Name ===\nTags: a\n", short, ""},
		{"text above the title", "A theme.\n\n=== My Theme ===\nTags: a, b\n", short, "A theme."},
		{"headers below text and title", "A theme.\n\n=== My Theme ===\nTags: a, b\n", tags, "a|b"},
		{"text with a colon above the title", "Note: a theme.\n\n=== My Theme ===\nTags: a, b\n", tags, "a|b"},
		{"section with a colon is no title", "My Theme\nTags: a, b\n\n=== Usage ===\nTags: c\n", tags, "a|b"},
		{"title named like a section", "=== FAQ ===\nTags: a, b\n", tags, "a|b"},
		{"text below the template title", "=== Plugin Name ===\nA text.\n\n=== Real Name ===\nTags: a\n", short, "A text."},
		{"template title", "=== Plugin Name ===\nReal Name\nTags: a\n", short, ""},
		{"header on the first line", "Tags: a, b\n\nText here.\n", tags, "a|b"},
		{"missing title", "Tags: a, b\n\nText here.\n", short, "Text here."},

		{"blank lines between headers", "=== A ===\n\nTags: a\n\nTested up to: 6.1\n", tested, "6.1"},
		{"bold keys", "=== A ===\n**Tested up to:** 6.1\n", tested, "6.1"},
		{"bulleted keys", "=== A ===\n* Tested up to: 6.1\n", tested, "6.1"},
		{"shouted keys", "=== A ===\nTESTED UP TO : 6.1\n", tested, "6.1"},
		{"headers below the description", "=== A ===\n\nSome plugin that does things.\n\nTags: a, b\nTested up to: 6.1\n\n== Description ==\nText\n", tested, "6.1"},
		{"unknown header in between", "=== A ===\nWC tested up to: 9.0\nTested up to: 6.1\n", tested, "6.1"},
		{"unknown header with a long name", "=== A ===\nElementor Pro tested up to: 4.4.0\nTested up to: 6.1\n", tested, "6.1"},
		{"aligned unknown header", "=== A ===\nBuild:                      3\nTested up to: 6.1\n", tested, "6.1"},
		{"unknown header after a blank line", "=== A ===\nTags: a\n\nSecurity suite: firewall and scanner.\n", short, "Security suite: firewall and scanner."},
		{"foreign header after a blank line", "=== A ===\n\nTheme Name: A\n\nAuthor: Jane\n\nAuthor URI: https://example.com\n\nLicense: MIT\n", license, "MIT"},
		{"unknown header with a long value", "=== A ===\nCopyright: " + strings.Repeat("w ", 50) + "w\nTested up to: 6.1\n\nThe text.\n", short, "The text."},
		{"unknown header alone is text", "A\n===\n\nVersion: 2.0 is new.\n\nInstallation\n====\n", short, "Version: 2.0 is new."},
		{"unknown header alone, nothing below", "=== A ===\nNote: read this.\n", short, "Note: read this."},
		{"known header after unknown ones", "=== A ===\nVersion: 2.0\n\nTags: a\n\nThe text.\n", short, "The text."},
		{"link in the description", "=== A ===\nTags: a\nSee https://example.com for more.\n", short, "See https://example.com for more."},
		{"unknown header at the end", "=== A ===\nTags: a\nVersion: 1.2\nThe text.\n", short, "The text."},
		{"interrupted late headers", "=== A ===\n\nThe text.\n\nTags: a\nVersion: 1.2.0\n\nTested up to: 6.1\n", tested, "6.1"},
		{"first value wins", "=== A ===\nTested up to: 6.1\nTested up to: 5.0\n", tested, "6.1"},
		{"first tags win", "=== A ===\nTags: a, b\nTags: c\n", tags, "a|b"},
		{"windows line endings", "=== A ===\r\nTested up to: 6.1\r\n", tested, "6.1"},
		{"mac line endings", "=== A ===\rTested up to: 6.1\r", tested, "6.1"},

		{"version with product", "=== A ===\nRequires at least: WordPress 5.0 or higher\n", requires, "5.0"},
		{"version with plus", "=== A ===\nRequires PHP: 7.4+\n", requiresPHP, "7.4"},
		{"version without a number", "=== A ===\nRequires at least: ??? Try it!\n", requires, ""},

		{"exact WordPress version", "=== A ===\nTested up to: 6.1.2.3\n", tested, "6.1.2"},
		{"other product", "=== A ===\nRequires: WooCommerce 8.0\nRequires at least: 6.0\n", requires, "6.0"},

		{"tags wrapped twice", "=== A ===\nTags: one,\ntwo,\nthree\n\nThe text.\n", tags, "one|two|three"},
		{"description after wrapped tags", "=== A ===\nTags: one,\ntwo,\nthree\n\nThe text.\n", short, "The text."},
		{"header after a trailing comma", "=== A ===\nTags: one, two,\nTested up to: 6.1\n", tested, "6.1"},
		{"section after a trailing comma", "=== A ===\nTags: one, two,\n== Usage ==\nText\n", tags, "one|two"},
		{"text below the tags", "=== A ===\nTags: one, two\nThe text.\n", short, "The text."},
		{"blank line after a trailing comma", "=== A ===\nTags: one, two,\n\nNote: the text.\n", short, "Note: the text."},
		{"trailing comma at the end", "=== A ===\nTags: one, two,", tags, "one|two"},
		{"only tags are wrapped", "=== A ===\nContributors: jane,\nThe text.\n", short, "The text."},
		{"wrapped tags", "=== A ===\nTags: one, two,\nthree\nTested up to: 6.1\n", tags, "one|two|three"},

		{"license with link", "=== A ===\nLicense: GPLv2 (http://www.gnu.org/licenses/gpl-2.0.html)\n", license, "GPLv2"},
		{"license given as link", "=== A ===\nLicense: https://www.gnu.org/licenses/gpl-3.0.html\n", license, ""},
		{"first license wins", "=== A ===\nLicense: GPLv2 or later\nLicense: MIT\n", license, "GPLv2 or later"},
		{
			"license of a bundled library",
			"=== A ===\n\nA theme with things.\n\nFont Awesome\nLicense: MIT\n\n== Description ==\nText\n",
			license, "",
		},

		{"markup in the description", "=== A ===\nTags: a\n\nA **bold** [link](https://example.com) &amp; more.\n", short, "A bold link & more."},
		{"wrapped description", "=== A ===\nTags: a\n\nOne line\nand another.\n", short, "One line and another."},
		{"description with a colon", "=== A ===\nTags: a\n\nNote: this is a sentence.\n", short, "Note: this is a sentence."},
		{"rule above the description", "=== A ===\nTags: a\n\n-----\n\nThe text.\n", short, "The text."},
		{"rule below the description", "=== A ===\nTags: a\n\nThe text.\n-----\nMore.\n", short, "The text."},
		{"heading is no description", "=== A ===\nTags: a\n\n= Heading =\n\nThe text.\n", short, "The text."},
		{"label is no description", "=== A ===\nTags: a\n\nFeatures:\n\nThe text.\n", short, "The text."},
		{"link is no description", "=== A ===\nTags: a\n\nhttps://example.com\n\nThe text.\n", short, "The text."},
		{"sentence that starts with a link", "=== A ===\nTags: a\n\nhttps://example.com is supported.\n", short, "https://example.com is supported."},
		{"headers are no description", "=== A ===\nTags: a\n\nWebsite: https://example.com\nSupport: https://example.com/support\n\nThe text.\n", short, "The text."},
		{"label above the first paragraph", "Instructions:\nCall the function.\n", short, "Instructions: Call the function."},
		{"dashes are no description", "=== A ===\nTags: a\n\n-by Jane\n\nThe text.\n", short, "The text."},
		{"hashes are no description", "=== A ===\nTags: a\n\n#### Heading ####\n\nThe text.\n", short, "The text."},
		{"list is no description", "=== A ===\nTags: a\n\n* Item one\n* Item two\n", short, ""},
		{"description header is a fallback", "=== A ===\nDescription: From the header.\nTags: a\n\nThe text.\n", short, "The text."},
		{"description header alone", "=== A ===\nDescription: From the header.\nTags: a\n", short, "From the header."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.get(ParseReadme([]byte(tt.input))); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseReadmeHeaderNames(t *testing.T) {
	for _, tt := range []struct {
		line string
		want headerKey
	}{
		{"Contributors: a", headerReadme},
		{"Donate link: a", headerReadme},
		{"Stable tag: a", headerReadme},
		{"Requires: a", headerRequires},
		{"Tested: a", headerTested},
		{"Requires PHP: a", headerRequiresPHP},
		{" **Requires PHP : ** a", headerRequiresPHP},
		{"- TAGS: a", headerTags},
		{"License URI: a", headerForeign},
		{"Short Description: a", headerDescription},
		{"Description: a", headerDescription},
		{"Theme Name: a", headerForeign},
		{"Author: a", headerForeign},
		{"Author URI: a", headerForeign},
		{"WC tested up to: a", headerUnknown},
		{"Requires-at-least: a", headerUnknown},
		{"PHP Version: a", headerUnknown},
		{"Tags: //a", headerTags},
		{"See https://example.com", headerNone},
		{"== Tested: a ==", headerNone},
		{"  # Tested: a", headerNone},
		{"Tested", headerNone},
	} {
		if got, _ := parseHeader(tt.line); got != tt.want {
			t.Errorf("parseHeader(%q) = %d, want %d", tt.line, got, tt.want)
		}
	}
}

func TestParseReadmeHasHeaders(t *testing.T) {
	for input, want := range map[string]bool{
		"":         false,
		"\x00\xff": false,
		"# My project\n\nHow to build: run make.\n":      false,
		"# My project\n\nLicense: MIT\nAuthor: Jane\n":   false,
		"# My project\n\nText.\n\nStable tag: 1.0\n":     true,
		"# My project\nContributors: jane\nVersion: 1\n": true,
	} {
		if got := ParseReadme([]byte(input)).HasHeaders(); got != want {
			t.Errorf("HasHeaders() = %v for %q, want %v", got, input, want)
		}
	}
}

// The text before the first section must not get lost. It is only left out of
// the body when all of it fits in the short description.
func TestParseReadmeIntroPlacement(t *testing.T) {
	const body = "\n\n== Description ==\nBody.\n"
	fits, tooLong := strings.Repeat("x", 512), strings.Repeat("x", 513)
	for _, tt := range []struct {
		name  string
		input string
		text  string
		want  bool
	}{
		{"short description", "=== A ===\nTags: a\n\nThe text." + body, "The text.", false},
		{"no Description section", "=== A ===\nTags: a\n\nThe text.\n", "The text.", true},
		{"longest short description", "=== A ===\nTags: a\n\n" + fits + body, fits, false},
		{"too long for a short description", "=== A ===\nTags: a\n\n" + tooLong + body, tooLong, true},
		{"empty Description section", "=== A ===\nTags: a\n\nThe text.\n\n== Description ==\n\n== Usage ==\nMore.\n", "The text.", true},
		{"section that starts with a header", "# A\n\nThe text.\n\n## License\nLicense: MIT\n", "## License", true},
		{"title", "# My Plugin\n\nThe text.\n", "My Plugin", false},
		{"list alone", "=== A ===\nTags: a\n\n* Item" + body, "Item", true},
		{"goes above other sections", "=== A ===\nTags: a\n\nThe text.\n\n== Usage ==\nMore.\n", "The text.\n\n## Usage", true},
		{"second paragraph", "=== A ===\nTags: a\n\nThe text.\n\nMore." + body, "More.", true},
		{"list above the description", "=== A ===\nTags: a\n\n* Item\n\nThe text." + body, "Item", true},
		{"text above the title", "Copyright Jane.\n\n=== A ===\nTags: a\n\nThe text." + body, "The text.", true},
		{"nothing but text above the title", "\uFEFFCopyright Jane.\r\nGNU GPL\r\n\r\n=== A ===\r\nTags: a" + body, "Copyright Jane.  \nGNU GPL\n\nBody.", true},
		{"heading right below the headers", "=== A ===\nTags: a\n== Usage: basics ==\nText\n", "## Usage: basics", true},
		{"label on the first line", "Instructions:\n\nCall the function." + body, "Instructions:", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			md := string(ParseReadme([]byte(tt.input)).Markdown())
			if got := strings.Contains(md, tt.text); got != tt.want {
				t.Errorf("body contains %q = %v, want %v:\n%s", tt.text, got, tt.want, md)
			}
		})
	}
}

func TestParseReadmeHeadersAreLinear(t *testing.T) {
	for _, unit := range []string{"a,\n", "Tags: a,\n", "Plugin Name\n---\n", "=== Plugin Name ===\n", "A:\n\n", "a\n---\n"} {
		input := []byte("=== A ===\nTags: a,\n" + strings.Repeat(unit, 1<<20/len(unit)))
		for _, input := range [][]byte{input, input[len("=== A ===\nTags: a,\n"):]} {
			start := time.Now()
			ParseReadme(input)
			// Takes well below 0.1s. Quadratic behavior takes minutes.
			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("%q took %s", unit, took)
			}
		}
	}
}

func TestParseList(t *testing.T) {
	got := parseList(` one, "two" ,, #three, <b>four</b>,five six;`)
	if want := "one|two|three|four|five six"; strings.Join(got, "|") != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestKeepIntro(t *testing.T) {
	const input = "=== A ===\nTags: a\n\nThe text.\n\n== Description ==\nBody.\n"
	r := ParseReadme([]byte(input))
	if got := string(r.Markdown()); got != "## Description\n\nBody.\n" {
		t.Errorf("the short description is repeated in the body: %q", got)
	}
	r.KeepIntro()
	r.KeepIntro() // a second call adds nothing
	if got := string(r.Markdown()); got != "## Description\n\nThe text.\n\nBody.\n" {
		t.Errorf("KeepIntro did not put the short description into the body: %q", got)
	}
}

func TestSentenceIsNoLateHeader(t *testing.T) {
	const input = "=== A ===\nTags: a\n\nSome text here.\n\nRequires: a working cron job.\n\n== Description ==\nBody.\n"
	r := ParseReadme([]byte(input))
	if got := string(r.Markdown()); !strings.Contains(got, "Requires: a working cron job.") || r.Requires != "" {
		t.Errorf("Requires = %q, body:\n%s", r.Requires, got)
	}
	late := ParseReadme([]byte(strings.Replace(input, "a working cron job.", "5.0", 1)))
	if late.Requires != "5.0" {
		t.Errorf("late header: Requires = %q, want 5.0", late.Requires)
	}
}
