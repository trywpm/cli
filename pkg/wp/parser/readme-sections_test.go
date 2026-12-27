package parser

import (
	"slices"
	"testing"
)

func TestParseReadmeSections(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input string
		want  []string
	}{
		{"source order", "== Changelog ==\na\n== Description ==\nb\n", []string{"Changelog", "Description"}},
		{"aliases", "== FAQ ==\na\n== Change log ==\nb\n== Screen Shots ==\nc\n", []string{"Frequently Asked Questions", "Changelog", "Screenshots"}},
		{
			"every known title",
			"== FAQs ==\na\n== frequently asked questions ==\nb\n== Screenshot ==\nc\n== upgrade notice ==\nd\n",
			[]string{"Frequently Asked Questions", "Frequently Asked Questions", "Screenshots", "Upgrade Notice"},
		},
		{"versions stay in the upgrade notice", "== Upgrade Notice ==\n== v1.1 ==\na\n", []string{"Upgrade Notice"}},
		{"indented Markdown", "   ## FAQ\na\n", []string{"Frequently Asked Questions"}},
		{"no title", "== Description ==\na\n== * ==\nb\n", []string{"Description"}},
		{"custom sections", "== Description ==\na\n== Privacy Policy ==\nb\n", []string{"Description", "Privacy Policy"}},
		{"unclosed", "== Description\na\n== Installation\nb\n", []string{"Description", "Installation"}},
		{"too many markers", "=== Description ===\na\n==== FAQ ====\nb\n", []string{"Description", "Frequently Asked Questions"}},
		{"markdown", "## Description\na\n## FAQ\nb\n", []string{"Description", "Frequently Asked Questions"}},
		{"decorated titles", "== 📌 F.A.Q. ==\na\n== Change-log: ==\nb\n", []string{"Frequently Asked Questions", "Changelog"}},
		{"other headings", "== Description ==\na\n\n    ## code\n### FAQ\nb\n\nFAQ\n===\nc\n# FAQ\nd\n", []string{"Description"}},
		{"versions stay in the changelog", "== Changelog ==\n== 1.1 ==\na\n== Version 1.0 ==\nb\n== FAQ ==\nc\n", []string{"Changelog", "Frequently Asked Questions"}},
		{"versions are sections elsewhere", "== Description ==\na\n== 1.1 ==\nb\n", []string{"Description", "1.1"}},
		{"unclosed fence", "== Description ==\n```\ncode\n== FAQ ==\nb\n```\nc\n```\n", []string{"Description", "Frequently Asked Questions"}},
		{"text only", "Just some text here.\n", []string{"Description"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, s := range ParseReadme([]byte("=== A ===\nTags: a\n\n" + tt.input)).Sections {
				got = append(got, s.Title)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestChangelogEntries(t *testing.T) {
	const input = "== Changelog ==\n== v2 ==\na\n== [1.0] ==\nb\n== 2020-01-02 ==\nc\n== 3rd Party Services ==\nd\n== 24/7 Support ==\ne\n"
	sections := ParseReadme([]byte(input)).Sections
	got := make([]string, 0, len(sections))
	for _, s := range sections {
		got = append(got, s.Title)
	}
	// Versions and dates are entries of the changelog; other titles that start
	// with a digit are sections.
	if want := []string{"Changelog", "3rd Party Services", "24/7 Support"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
