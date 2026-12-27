package parser

import (
	"strings"
	"testing"
)

func TestAppendInline(t *testing.T) {
	for _, tt := range []struct{ name, input, want string }{
		{"plain text", "a_b & c > d # e", "a_b & c > d # e"},

		// "[text] (url)".
		{"space in link", "See [this] (https://example.com).", "See [this](https://example.com)."},
		{"bracket at the start", "] (https://example.com)", "](https://example.com)"},
		{"link without a text", "See [] (https://example.com).", "See [] (https://example.com)."},
		{"brackets without URL", "See [this] (or that)", "See [this] (or that)"},

		// Emphasis is copied.
		{"emphasis", "**Note:**text a*(b)*c ***d:***e", "**Note:**text a*(b)*c ***d:***e"},

		// Code spans.
		{"tag in code", "Use `<head>` here.", "Use `<head>` here."},
		{"markup in code", "``a ` **b:**c`` d", "``a ` **b:**c`` d"},
		{"unclosed code", "wp-content/plugins/` and ``", "wp-content/plugins/\\` and \\`\\`"},
		{"backslash escape", "\\`<head>\\` \\<b> \\", "\\`&lt;head>\\` &lt;b> \\"},
		{"escaped tag with an end tag", "\\<b>a</b> C:\\dir", "&lt;b>a</b> C:\\dir"},

		// Tags that are used.
		{"inline tag", "A <strong>b</strong> c", "A <strong>b</strong> c"},
		{"upper case", "A <B>b</b> c", "A <B>b</b> c"},
		{"nested", "<b>a <b>b</b></b>", "<b>a <b>b</b></b>"},
		{"void tags", "a<br>b<br />c<img src=\"x.png\">", "a<br>b<br />c<img src=\"x.png\">"},
		{"link closed on another line", "<a href=\"https://example.com\">a", "<a href=\"https://example.com\">a"},
		{"inline tag before a word", "a <b>Note that", "a <b>Note that"},
		{"code closed on another line", "- <code>add_filter( 'a',", "- <code>add_filter( 'a',"},
		{"tag that ends on another line", "<a href=\"https://example.com\"", "<a href=\"https://example.com\""},
		{"closing tag", "b</a>", "b</a>"},
		{"code element", "<code>a &lt;b&gt; c</code>", "<code>a &lt;b&gt; c</code>"},

		// Tags that are mentioned.
		{"unsupported tag", "Add it to <head> please.", "Add it to &lt;head> please."},
		{"doctype", "a <!DOCTYPE html> line", "a &lt;!DOCTYPE html> line"},
		{"name that begins like a tag", "a<br-x>b", "a&lt;br-x>b"},
		{"unfinished tag", "less <b", "less &lt;b"},
		{"block end tag after an inline tag", "<b>a</b></div>", "<b>a</b>&lt;/div>"},
		{"php", "<?php echo 1; ?>", "&lt;?php echo 1; ?>"},
		{"block tag", "* native <details> element", "* native &lt;details> element"},
		{"inline tag without end", "an extra <a> tag", "an extra &lt;a> tag"},
		{"inline tags without end", "from <b>, '<i>' or <em>", "from &lt;b>, '&lt;i>' or &lt;em>"},
		{"block tag before a word", "whose key is not <table>id", "whose key is not &lt;table>id"},
		{"tag that readmes do not use", "<kbd>a</kbd>", "&lt;kbd>a&lt;/kbd>"},
		{"block end tag without start", "Fixed orphaned </div> in <h2>a</h2></h2>", "Fixed orphaned &lt;/div> in <h2>a</h2>&lt;/h2>"},
		{"one end for two tags", "<b>a <b> b</b>", "<b>a &lt;b> b</b>"},
		{"tag in code element", "<code><div></code>", "<code>&lt;div></code>"},
		{"less-than sign", "a < b <3 <", "a < b <3 <"},

		// Autolinks.
		{"autolink", "<https://a.example/b**c> <me@example.com>", "<https://a.example/b**c> <me@example.com>"},
		{"autolinks by scheme", "<http://a.example> <mailto:a>", "<http://a.example> <mailto:a>"},
		{"script link", "<javascript://%0aalert(1)>", "&lt;javascript://%0aalert(1)>"},

		// Comments.
		{"comment", "a<!-- <b> `x -->b", "ab"},
		{"unclosed comment", "a <!-- b", "a &lt;!-- b"},

		// Lines that renderers read as HTML.
		{"block tag at the start", "<h4>A [b] (http://c) **d:**e `<head>`</h4>", "<h4>A [b] (http://c) **d:**e `&lt;head>`</h4>"},
		{"block tag later on", "a <p>b [c] (http://d)", "a <p>b [c](http://d)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(appendInline(nil, tt.input)); got != tt.want {
				t.Errorf("appendInline(%q)\n got %q\nwant %q", tt.input, got, tt.want)
			}
		})
	}
}

// TestInertStaysInert checks that text which is not live HTML in the source does
// not become live HTML, whatever a Markdown renderer makes of the line.
func TestInertStaysInert(t *testing.T) {
	for _, tt := range []struct{ name, input, want string }{
		{
			"newline entities in code",
			"<code>x&#10;&#10;&lt;script&gt;alert(1)&lt;/script&gt;</code>",
			"<code>x&#10;&#10;&lt;script&gt;alert(1)&lt;/script&gt;</code>",
		},
		{"control entities", "<code>&#27;[2J&#0;&#13;&#x202e;</code>", "<code>&#27;[2J&#0;&#13;&#x202e;</code>"},
		{
			"code in an HTML block",
			"<div><code>&lt;script&gt;alert(1)&lt;/script&gt;</code></div>",
			"<div><code>&lt;script&gt;alert(1)&lt;/script&gt;</code></div>",
		},
		{"code span in an HTML block", "<div>`<script>alert(1)</script>`</div>", "<div>`&lt;script>alert(1)&lt;/script>`</div>"},
		{"code span in HTML after a comment", "<!-- a --><p>`<head>`", "<p>`&lt;head>`"},
		{"code span over a table cell", "`x ", "\\`x "},
		{"backticks of two lines", "`` x ` <script>alert(1)</script> ` y", "\\`\\` x ` <script>alert(1)</script> ` y"},
		{"tag in an unfinished tag", "<b <script>alert(1)</script>", "&lt;b &lt;script>alert(1)&lt;/script>"},
		{"backtick in a tag", "<img alt=`> <script>` <script>", "&lt;img alt=`> <script>` &lt;script>"},
		{"backtick in an autolink", "<https://a`b> <script>`<script>", "&lt;https://a`b> <script>`&lt;script>"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(appendInline(nil, tt.input)); got != tt.want {
				t.Errorf("appendInline(%q)\n got %q\nwant %q", tt.input, got, tt.want)
			}
		})
	}
}

// TestMarkupTags checks how every supported tag is treated at the start of a line:
// after a block tag renderers read the rest of the line as HTML, where a link is
// no autolink, and after an inline tag they do not.
func TestMarkupTags(t *testing.T) {
	for class, names := range map[tagInfo]string{
		tagInline: "a b cite code del em font i small span strong sup u",
		tagVoid:   "br img",
		tagBlock:  "blockquote center div dl h1 h2 h3 h4 h5 h6 iframe ol pre table ul",
		tagPart:   "dd dt hr li p tbody td th thead tr",
	} {
		for name := range strings.FieldsSeq(names) {
			input := "<" + name + " x=y><me@example.com>"
			want := input
			if class == tagBlock || class == tagPart {
				want = "<" + name + " x=y>&lt;me@example.com>"
			}
			if got := string(appendInline(nil, input)); got != want {
				t.Errorf("appendInline(%q) = %q, want %q", input, got, want)
			}
			// Only the end tag of a block needs a start tag on the line.
			input = "x </" + name + ">"
			want = input
			if class == tagBlock {
				want = "x &lt;/" + name + ">"
			}
			if got := string(appendInline(nil, input)); got != want {
				t.Errorf("appendInline(%q) = %q, want %q", input, got, want)
			}
		}
	}
}

func TestAppendHTML(t *testing.T) {
	const input = "<div class=\"a\"><head> **b:**c <me@example.com> &lt;x> a < b <!-- c --></div>"
	const want = "<div class=\"a\">&lt;head> **b:**c &lt;me@example.com> &lt;x> a &lt; b <!-- c --></div>"
	if got := string(appendHTML(nil, input)); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	// A comment that is not closed would hide the rest of the page.
	if got := string(appendHTML(nil, "<div><!-- a <b>x</b>")); got != "<div>&lt;!-- a <b>x</b>" {
		t.Errorf("unclosed comment: got %q", got)
	}
}

func TestLongestRun(t *testing.T) {
	for s, want := range map[string]int{"": 0, "a": 0, "`a`b``c`": 2, "```a": 3} {
		if got := longestRun(s, '`'); got != want {
			t.Errorf("longestRun(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestVideoURL(t *testing.T) {
	for _, tt := range []struct{ input, want string }{
		{"[youtube https://www.youtube.com/watch?v=abc]", "https://www.youtube.com/watch?v=abc"},
		{"[vimeo  https://vimeo.com/12345 ]", "https://vimeo.com/12345"},
		{"[youtube]", ""},
		{"https://a.example/a]", ""},
		{"[youtube a-B_1]", ""},
		{"[youtube https://a.example/<script>]", ""},
		{"[youtube https://a.example/a b]", ""},
		{"[youtube https://a.example/a", ""},
		{"[gallery https://a.example/a]", ""},
		{"See [youtube https://a.example/a]", ""},
	} {
		if got, ok := videoURL(tt.input); ok != (tt.want != "") || ok && got != tt.want {
			t.Errorf("videoURL(%q) = %q, %t, want %q", tt.input, got, ok, tt.want)
		}
	}
}

func TestAppendInlineIsLinear(t *testing.T) {
	for _, unit := range []string{"**a ", "`a``", "<b>", "<b ", "<br ", "<x", "<!-- ", "</b><b>", "[a] (http", "<https://a", "\\", "<!-->"} {
		t.Run(unit, func(t *testing.T) {
			checkLinear(t, unit, func(s string) { appendInline(nil, s) })
		})
	}
	t.Run("comments in html, closed at the end", func(t *testing.T) {
		line := func(size int) string { return strings.Repeat("<!-- ", size/5) + "-->" }
		checkLinearSizes(t, func(s string) { appendHTML(nil, s) }, line(16<<10), line(128<<10))
	})
	t.Run("backtick runs of all lengths", func(t *testing.T) {
		runs := func(size int) string {
			var sb strings.Builder
			for n := 1; sb.Len() < size; n++ {
				sb.WriteString(strings.Repeat("`", n) + "a")
			}
			return sb.String()
		}
		checkLinearSizes(t, func(s string) { appendInline(nil, s) }, runs(16<<10), runs(128<<10))
	})
}

func FuzzAppendInline(f *testing.F) {
	for _, s := range []string{"**a:**b `c` <b>d</b> [e] (http://f)", "<code>&lt;&#10;</code> <!-- a --> \\` ``", "<div><a href=\"b\">", "<https://a@b>"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out := string(appendInline(nil, s))
		// Nothing but the source can open a tag, and nothing else is lost.
		if got, had := strings.Count(out, "<"), strings.Count(s, "<"); got > had {
			t.Errorf("%q has more tags than %q", out, s)
		}
		if !strings.Contains(s, "<!--") && len(out) < len(s)-strings.Count(s, "] (http") {
			t.Errorf("%q lost text of %q", out, s)
		}
		if strings.Count(out, "\n") != strings.Count(s, "\n") && !strings.Contains(s, "<!--") {
			t.Errorf("%q has other lines than %q", out, s)
		}
	})
}
