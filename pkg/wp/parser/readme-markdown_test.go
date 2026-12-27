package parser

import (
	"strings"
	"testing"
)

// renderBody renders body as the Description section and returns the output
// without the section heading.
func renderBody(t *testing.T, body string) string {
	t.Helper()
	md := string(ParseReadme([]byte("=== A ===\nTags: a\n\n== Description ==\n" + body)).Markdown())
	rest, ok := strings.CutPrefix(md, "## Description\n\n")
	if !ok {
		t.Fatalf("output has no Description heading: %q", md)
	}
	return strings.TrimSuffix(rest, "\n")
}

type blockTest struct{ name, input, want string }

func testBlocks(t *testing.T, tests []blockTest) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderBody(t, tt.input); got != tt.want {
				t.Errorf("input:\n%s\n\ngot:\n%s\n\nwant:\n%s", tt.input, got, tt.want)
			}
		})
	}
}

func TestMarkdownDocument(t *testing.T) {
	const want = `## Description

Shows a gallery.

A *simple* gallery.

## Changelog

### 1.4.0

* Added captions
`
	// The short description is metadata when it is all there is.
	if got := string(ParseReadme([]byte(sampleReadme)).Markdown()); got != strings.Replace(want, "Shows a gallery.\n\n", "", 1) {
		t.Errorf("got:\n%s", got)
	}
	// Any further text before the first section must not be lost.
	input := strings.Replace(sampleReadme, "Shows a gallery.", "Shows a gallery.\n\nAnd more.", 1)
	if got := string(ParseReadme([]byte(input)).Markdown()); got != strings.Replace(want, "gallery.\n\nA *", "gallery.\n\nAnd more.\n\nA *", 1) {
		t.Errorf("got:\n%s", got)
	}
}

func TestMarkdownEmpty(t *testing.T) {
	for _, input := range []string{"", "\n\n", "=== A ===\nTags: a\n", "=== A ===\n\n== Description ==\n\n== Installation ==\n"} {
		if got := ParseReadme([]byte(input)).Markdown(); len(got) != 0 {
			t.Errorf("Markdown() of %q = %q, want nothing", input, got)
		}
	}
}

func TestMarkdownBlocks(t *testing.T) {
	testBlocks(t, []blockTest{
		// Headings.
		{"heading", "= Title =\nText", "### Title\n\nText"},
		{"heading without closing marker", "= Title\nText", "### Title\n\nText"},
		{"heading without spaces", "=Title=\nText", "### Title\n\nText"},
		{"heading and answer on one line", "= Is it free? = Yes, it is.", "### Is it free?\n\nYes, it is."},
		{"heading glued to its text", "= Title =Some text.", "### Title\n\nSome text."},
		{"heading with an equals sign", "= What is a = b ? =\nText", "### What is a = b ?\n\nText"},
		{"longest heading without closing marker", "= " + strings.Repeat("a", maxOpenHeading), "### " + strings.Repeat("a", maxOpenHeading)},
		{"prose with an equals sign", "= a" + strings.Repeat("a", maxOpenHeading), "= a" + strings.Repeat("a", maxOpenHeading)},
		{"long closed heading", "= a" + strings.Repeat("a", maxOpenHeading) + " =", "### a" + strings.Repeat("a", maxOpenHeading)},
		{"markdown heading", "###Title###\nText", "### Title\n\nText"},
		{"deep heading", "##### Title\nText", "##### Title\n\nText"},
		{"underlined heading", "Title\n-----\nText", "### Title\n\nText"},
		{"underlined heading in a list", "* Item\n\n  Title\n  -----\n  Text", "* Item\n\n### Title\n\nText"},
		{"longest underlined heading", strings.Repeat("a", maxOpenHeading) + "\n---", "### " + strings.Repeat("a", maxOpenHeading)},
		{"rule below a long line", "a" + strings.Repeat("a", maxOpenHeading) + "\n---", "a" + strings.Repeat("a", maxOpenHeading) + "\n\n---"},
		{"rule below two lines", "One\nTwo\n---", "One  \nTwo\n\n---"},
		{"hashtag", "#wordpress is great", "#wordpress is great"},
		{"equals sign in prose", "Use a = b here.", "Use a = b here."},
		{"decoration", "=====\nText\n*", "Text"},
		{"decoration between texts", "One\n--\n\nTwo\n*\nThree\n===\n", "### One\n\nTwo\n\n### Three"},
		{"lines of equals signs are no rules", "One\nTwo\n====\nThree\n####\nFour", "One  \nTwo\n\nThree\n\nFour"},
		{"address above a line", "https://example.com\n---", "https://example.com\n\n---"},
		{"double underline", "Title\n===\nText", "### Title\n\nText"},
		{"heading after tab", "#\tTitle", "### Title"},
		{"heading that is too deep", "######## Title", "###### Title"},

		// Lists.
		{"list after text", "Features:\n* One\n* Two", "Features:\n\n* One\n* Two"},
		{"list without spaces", "*One\n*Two", "* One\n* Two"},
		{"single line without space", "-One\n\nTwo", "-One\n\nTwo"},
		{"negative numbers", "-1 or\n-2", "-1 or  \n-2"},
		{"typographic bullets", "• One\n• Two", "• One  \n• Two"},
		{"emphasis is no list", "*One* and *two*", "*One* and *two*"},
		{"bold is no list", "**One** and two", "**One** and two"},
		{"nested list", "* One\n    * Two\n* Three", "* One\n  * Two\n* Three"},
		{"list nested by one space", "* One\n * Two\n * Three\n* Four", "* One\n  * Two\n  * Three\n* Four"},
		{"text indented by one space is no list content", "* One\n\n Two", "* One\n\nTwo"},
		{"tab nested list", "* One\n\t* Two", "* One\n  * Two"},
		{"numbered list", "1. One\n2. Two", "1. One\n2. Two"},
		{"numbered list without spaces", "1.One\n2.Two", "1. One\n2. Two"},
		{"version is no list", "1.0 is out", "1.0 is out"},
		{"numbered bold text", "1.**One**\n2.été", "1. **One**\n2. été"},
		{"number glued to its text", "100.One\n1.one\n1.©", "100.One  \n1.one  \n1.©"},
		{"numbers with parentheses", "1)\tOne\n2) Two", "1) One\n2) Two"},
		{"list after text starts with one", "Steps:\n1. One\n2. Two\n\nOr\n12", "Steps:\n\n1. One\n2. Two\n\nOr  \n12"},
		{"long number is no list", "1234567890. One", "1234567890. One"},
		{"other markers", "+ One\n+ Two", "+ One\n+ Two"},
		{"plus signs are no list", "+One\n+Two", "+One  \n+Two"},
		{"marker with a tab", "*\tOne", "* One"},
		{
			"flattened list",
			"* 1\n * 2\n  * 3\n   * 4\n    * 5\n     * 6\n      * 7\n       * 8\n        * 9",
			"* 1\n  * 2\n    * 3\n      * 4\n        * 5\n          * 6\n            * 7\n              * 8\n              * 9",
		},
		{"less indented item", "  * One\n * Two\n* Three", "* One\n* Two\n* Three"},
		{"mixed tabs", "* One\n \t * Two", "* One\n  * Two"},
		{"list with blank lines", "* One\n\n* Two", "* One\n\n* Two"},
		{"year is no list", "It was made in\n2024. It works.", "It was made in  \n2024. It works."},

		// HTML, tables and other blocks.
		{"comment", "One.\n\n<!-- hidden\ntext -->\n\nTwo.", "One.\n\nTwo."},
		{"text after a comment", "<!-- hidden\ntext --> One.", "One."},
		{"comment above another block", "<!-- a\nb\nc -->\n\n* One\n<!-- d -->\n* Two", "* One\n\n* Two"},
		{"unclosed comment", "<!-- One.\n\nTwo.", "&lt;!-- One.\n\nTwo."},
		{"html", "<h3>Title</h3>\nSome **text**.", "<h3>Title</h3>\n\nSome **text**."},
		{"html with text", "<ul>\n  <li>One\n  two</li>\n</ul>\nThree", "<ul>\n<li>One\ntwo</li>\n</ul>\n\nThree"},
		{
			"html with blank lines",
			"<ul>\n\n    <li>One<br>\n    two;</li>\n\n</ul>",
			"<ul>\n\n<li>One<br>\n\ntwo;</li>\n\n</ul>",
		},
		{"html in a list item", "* One\n    <p>Two</p>\n    <p>Three;</p>", "* One\n\n<p>Two</p>\n<p>Three;</p>"},
		{"tag on a line of its own", "</b>\nOne\n\n* <b class=\"x\">\n  Two", "</b>\n\nOne\n\n* <b class=\"x\">\n\n  Two"},
		{"items below a tag", "* </b>\n  * One", "* </b>\n\n  * One"},
		{"tag in a quote", "One\n> <b class=\"x\">\n> > Two", "One  \n> <b class=\"x\">\n\n> > Two"},
		{"code behind tags in a quote", "> <p>One `<x>`\n> `<x>`", "> <p>One `&lt;x>`\n\n> `<x>`"},
		{"code below a tag in an item", "* <p>One\n  `<x>`", "* <p>One\n\n  `<x>`"},
		{"unknown tag on a line of its own", "<x>\n<x>", "&lt;x>  \n&lt;x>"},
		{"line break element", "One\n<br />\nTwo", "One\n\nTwo"},
		{"table", "| a | b |\n|---|---|\n| 1 | 2 |", "| a | b |  \n|---|---|  \n| 1 | 2 |"},
		{
			// A renderer splits cells before it looks for code.
			"code across table cells", "a | b\n--- | ---\n`<x> | <x>` | `\\|`",
			"a | b  \n--- | ---  \n\\`&lt;x> | &lt;x>\\` | `\\|`",
		},
		{"code with a pipe", "Use `<x>|<y>` here.", "Use `<x>|<y>` here."},
		{"quote", "> One\n> Two", "> One  \n> Two"},
		{"quote with a lazy line", "> One\nTwo\n\nThree", "> One  \nTwo\n\nThree"},
		{"link reference", "See [this][1].\n\n[1]: https://example.com", "See [this][1].\n\n[1]: https://example.com"},
		{"video", "[youtube https://www.youtube.com/watch?v=abc123]", "https://www.youtube.com/watch?v=abc123"},

		// Inline.
		{"space in link", "See [this] (https://example.com).", "See [this](https://example.com)."},
		{"escaped tag", "Add it to <head> please.", "Add it to &lt;head> please."},
		{"tag in code", "Use `<head>` here.", "Use `<head>` here."},
		{"markup is kept", "A <strong>b</strong> c", "A <strong>b</strong> c"},
	})
}

func TestMarkdownLineBreaks(t *testing.T) {
	testBlocks(t, []blockTest{
		{"paragraphs", "One.\n\n\n\nTwo.", "One.\n\nTwo."},
		{"line breaks are kept", "First line.  \r\nSecond line,\nand more.", "First line.  \nSecond line,  \nand more."},
		{"line breaks in items", "* One\n  and more", "* One  \n  and more"},
		{"break element", "One<br />\nTwo", "One<br />\nTwo"},
		{"short break elements", "One<br>\nTwo<br/>\nThree<b>", "One<br>\nTwo<br/>\nThree&lt;b>"},
		{"classic Mac files", "One \r\rTwo\r", "One\n\nTwo"},
		{"Unicode spaces", "One\u00a0\n\u3000Two\u2003", "One  \nTwo"},
	})
}

func TestMarkdownCode(t *testing.T) {
	const (
		source = "if a {\n\tb()\n\n\t\tc()\n    d()\n  e()\n}"
		block  = "```\n" + source + "\n```"
	)
	testBlocks(t, []blockTest{
		{"fence", "```\n" + source + "\n```", block},
		{"tildes", "~~~php\n" + source + "\n~~~", "```php" + strings.TrimPrefix(block, "```")},
		{"backtick block", "`" + source + "`", block},
		{"pre", "<pre>\n" + source + "\n</pre>", block},
		{"code in pre", "<pre class=\"x\"><code>" + source + "\n</code></pre>", block},
		{"code element", "<code>\n" + source + "\n</code>", block},
		{"backtick on its own line", "  `\n  a\n    b\n  `", "```\na\n  b\n```"},
		{"text after a block", "`a\nb` and more", "```\na\nb\n```\n\nand more"},
		{"indented code", "Text\n\n    $a = 1;\n\n\t$b = 2;\n      $c = 3;", "Text\n\n```\n$a = 1;\n\n$b = 2;\n  $c = 3;\n```"},
		{"tab beyond the indentation", "Text\n\n     a();\n\t\tb();", "Text\n\n```\na();\n   b();\n```"},
		{"fence in a list item", "* One\n  ```\n  a\n    b\n  ```", "* One\n\n  ```\n  a\n    b\n  ```"},

		{"markup in a fence", "```\n= not a heading =\n* a\n```", "```\n= not a heading =\n* a\n```"},
		{"info string", "```php title=\"a.php\"\na\n```", "```php title=\"a.php\"\na\n```"},
		{"fence in a fence", "```\n```php\n```\nText", "````\n```php\n````\n\nText"},
		{"tildes in a paragraph", "One\n<b>Two</b> ~~~", "One  \n<b>Two</b> ~~~"},
		{"stray backtick before a heading", "`a\n= b =\nc", "\\`a\n\n### b\n\nc"},
		{"backtick block with an equals sign", "`a\nb =\n=> c`", "```\na\nb =\n=> c\n```"},
		{"list after code", "* One\n```\na\n```\n* Two", "* One\n\n  ```\n  a\n  ```\n\n* Two"},
		{"longer fence", "````\n```\n````", "````\n```\n````"},
		{"fence in code", "Text\n\n    ```\n    a\n    ```", "Text\n\n````\n```\na\n```\n````"},
		{"php", "`<?php\necho 1;\n?>`", "```php\n<?php\necho 1;\n?>\n```"},
		{"tag in indented code", "Use:\n\n\t<pre class=\"x\">\n\ta\n\t</pre>", "Use:\n\n```\n<pre class=\"x\">\na\n</pre>\n```"},
		{"indented code in a list item", "* One\n\n        call();\n\nText", "* One\n\n  ```\n  call();\n  ```\n\nText"},
		{"text in a list item is less indented than code", "* One\n\n       call();", "* One\n\n  call();"},
		{"code ends at the next text", "Text\n\n    a();\n\nMore\n\n    b();", "Text\n\n```\na();\n```\n\nMore\n\n```\nb();\n```"},
		{"php at the start of a section", "    <?php a()\n", "```php\n<?php a()\n```"},
		{"code after a list", "* One\n\n```\na\n```", "* One\n\n```\na\n```"},
		{"empty fence", "One\n```\n```\nTwo", "One\n\nTwo"},
		{"info string is kept", "~~~sh\n<?php\n~~~", "```sh\n<?php\n```"},
		{"two backticks open no block", "``a\nb`", "\\`\\`a  \nb\\`"},
		{"code element in a line", "<code>a</code> and\n<code>b</code>", "<code>a</code> and  \n<code>b</code>"},
		{"tab beyond spaces", "```\n  \ta\n```", "```\n  \ta\n```"},
		{"entities", "<pre>\na &lt; b\n</pre>", "```\na < b\n```"},
		{
			// Escaped line breaks must not end the list item, and the fence with it.
			"escaped line breaks", "* One\n<pre>a&#10;&#10;&lt;script&gt;&#13;&#10;```</pre>",
			"* One\n\n  ````\n  a\n\n  <script>\n  ```\n  ````",
		},
		{"escaped control characters", "<pre>a&#1;&#127;&#x202e;b</pre>", "```\nab\n```"},
		{"code spans in a backtick block", "`a\n`b` c\nd`", "```\na\n`b` c\nd\n```"},
		{"backtick behind tildes", "~~~ a`b\n~~~", "\\~~~ a\\`b  \n\\~~~"},
		{"decoration of tildes", "~~~ Thank you ~~~\n\nText\n~~~", "\\~~~ Thank you ~~~\n\nText  \n\\~~~"},
	})
}

// An opening delimiter without a counterpart in its section is ordinary text and
// must not affect what follows it.
func TestMarkdownUnclosed(t *testing.T) {
	const end = "\n\n### Title\n\n```\na\nb\n```"
	for _, tt := range []blockTest{
		{input: "`stray", want: "\\`stray"},
		{input: "```php", want: "\\`\\`\\`php"},
		{input: "~~~ php", want: "\\~~~ php"},
		{input: "* ~~~ php", want: "* \\~~~ php"},
		{input: "> 1. ~~~ php", want: "> 1. \\~~~ php"},
		{input: "````\n```", want: "\\`\\`\\`\\`  \n\\`\\`\\`"},
		{input: "<pre>", want: "&lt;pre>"},
		{input: "<pre", want: "&lt;pre"},
		{input: "<PRE>", want: "&lt;PRE>"},
		{input: "* <Pre class=\"x\">", want: "* &lt;Pre class=\"x\">"},
		{input: "Text\n<pre class=\"x\">", want: "Text  \n&lt;pre class=\"x\">"},
		{input: "<code>a", want: "&lt;code>a"},
		{input: "* <code>a\nb", want: "* &lt;code>a  \n  b"},
		{input: "<code class=\"x\">a", want: "&lt;code class=\"x\">a"},
		{input: "<!-- a", want: "&lt;!-- a"},
	} {
		if got := renderBody(t, tt.input+"\n\n= Title =\n`a\nb`"); got != tt.want+end {
			t.Errorf("%q: got\n%s", tt.input, got)
		}
	}

	// A counterpart in another section does not count.
	const input = "=== X ===\n\n== A ==\n```\na\n\n== B ==\n```\n"
	if got, want := string(ParseReadme([]byte(input)).Markdown()), "## A\n\n\\`\\`\\`  \na\n\n## B\n\n\\`\\`\\`\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMarkdownIndentedProse(t *testing.T) {
	testBlocks(t, []blockTest{
		{"sentence", "One.\n\n    This is a plain sentence.", "One.\n\nThis is a plain sentence."},
		{"sentence in another script", "One.\n\n    Это просто обычное предложение.", "One.\n\nЭто просто обычное предложение."},
		{"code", "One.\n\n    call this function", "One.\n\n```\ncall this function\n```"},
		{"sentence with code", "One.\n\n    Foo bar = baz qux;", "One.\n\n```\nFoo bar = baz qux;\n```"},
		{"heading", "One.\n\n    = Title =", "One.\n\n### Title"},
		{"rule", "* One\n  two\n    -----\n  Three", "* One  \n  two\n\n  ---\n\n  Three"},
		{"list", "One.\n\n    * a\n    * b", "One.\n\n* a\n* b"},
		{"heading behind Unicode spaces", "\u3000= Title =", "### Title"},
		{"few words", "One.\n\n    Two words here", "One.\n\n```\nTwo words here\n```"},
		{"first text of a section", "    yes; go to Menu > Settings", "yes; go to Menu > Settings"},
		{"code at the start of a section", "    call();", "```\ncall();\n```"},
	})

	got := string(ParseReadme([]byte("== FAQ ==\n= Is it free? =\n    yes, it costs $0\n")).Markdown())
	if want := "## Frequently Asked Questions\n\n### Is it free?\n\nyes, it costs $0\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	// The same holds for upgrade notices. A line below a heading is decoration.
	got = string(ParseReadme([]byte("== Upgrade Notice ==\n**1.0**\n\n    fixes a() bug\n\n**0.9**\n---\nb\n")).Markdown())
	if want := "## Upgrade Notice\n\n### 1.0\n\nfixes a() bug\n\n### 0.9\n\nb\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMarkdownScreenshots(t *testing.T) {
	const (
		one = "### First\n<img id=\"screenshot-1\" src=\"/screenshot-1.png\" alt=\"First\" />"
		two = "### Second\n<img id=\"screenshot-2\" src=\"/screenshot-2.png\" alt=\"Second\" />"
	)
	for _, tt := range []struct{ name, input, want string }{
		{"numbered", "1. First\n2. Second", one + "\n\n" + two},
		{"all numbered one", "1. First\n1. Second", one + "\n\n" + two},
		{"blank lines", "1. First\n\n2. Second", one + "\n\n" + two},
		{"bullets", "* First\n* Second", one + "\n\n" + two},
		{"intro", "How it looks:\n\n1. First", "How it looks:\n\n" + one},
		{"wrapped caption", "1. First\n   caption", strings.ReplaceAll(one, "First", "First caption")},
		{"file name", "1. screenshot-1.jpg - First", strings.Replace(one, ".png", ".jpg", 1)},
		{"file name in upper case", "1. Screenshot-1.jpg", strings.NewReplacer("First", "Screenshot 1", ".png", ".jpg").Replace(one)},
		{"file name with another extension", "1. Screenshot-2.GIF", "### Screenshot-2.GIF\n<img id=\"screenshot-1\" src=\"/screenshot-1.png\" alt=\"Screenshot-2.GIF\" />"},
		{"GIF", "1. screenshot-1.gif First", strings.Replace(one, ".png", ".gif", 1)},
		{"number and bullets", "1. First\n\n* Note", one + "\n\n* Note"},
		{"image addresses", "* Photo https://example.com/a.jpg\n* Logo", "* Photo https://example.com/a.jpg\n* Logo"},
		{"PNG and JPEG", "1. `screenshot-1.png` First\n2. screenshot-2.jpeg: Second", one + "\n\n" + strings.Replace(two, ".png", ".jpeg", 1)},
		{"another file name", "1. screenshot-a.png", "### screenshot-a.png\n<img id=\"screenshot-1\" src=\"/screenshot-1.png\" alt=\"screenshot-a.png\" />"},
		{"list below a caption", "1. First\n  * More", one + "\n\n* More"},
		{"bullets above numbers", "* Note\n\n1. First", "* Note\n\n" + one},
		{"own image element", "1. <img src=\"a.png\">\n   text", "<img src=\"a.png\"> text"},
		{"license only", "* Made by me, licensed freely\n* b", "* Made by me, licensed freely\n* b"},
		{"no captions", "1.\n2.", strings.NewReplacer("First", "Screenshot 1", "Second", "Screenshot 2").Replace(one + "\n\n" + two)},
		{"own image", "1. ![First](a.png)", "![First](a.png)"},
		{"text between", "1. First\n\n   More.\n\n2. Second", one + "\n\nMore.\n\n" + two},
		{"quotes and markup", "1. **\"Best\"** <x>", "### **\"Best\"** &lt;x>\n<img id=\"screenshot-1\" src=\"/screenshot-1.png\" alt=\"&#34;Best&#34; &lt;x&gt;\" />"},
		{"no list", "None yet.", "None yet."},
		{"image credits", "* https://example.com/a.jpg\n* License: CC0", "* https://example.com/a.jpg\n* License: CC0"},
		{
			// Looking for the first entry must not affect how the intro is read.
			"fence before the list", "```\na\n```\n\n1. First", "```\na\n```\n\n" + one,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := string(ParseReadme([]byte("== Screenshots ==\n" + tt.input)).Markdown())
			if want := "## Screenshots\n\n" + tt.want + "\n"; got != want {
				t.Errorf("input:\n%s\n\ngot:\n%s\n\nwant:\n%s", tt.input, got, want)
			}
		})
	}
}

func TestMarkdownScreenshotCount(t *testing.T) {
	// The numbers start again in a second section, and the output stays bounded.
	got := string(ParseReadme([]byte("== Screenshots ==\n1. a\n\n== Screenshots ==\n" + strings.Repeat("1.\n", 1000) + "b")).Markdown())
	first, second, _ := strings.Cut(got[1:], "## Screenshots\n")
	if n := strings.Count(second, `<img id="screenshot-`); n != maxScreenshots || !strings.Contains(first, `"screenshot-1"`) || !strings.Contains(second, `"screenshot-1"`) {
		t.Errorf("got %d images", n)
	}
	if n := strings.Count(second, "\n1. "); n != 1000-maxScreenshots {
		t.Errorf("got %d other entries", n)
	}
}

func TestMarkdownBoldQuestionsAreHeadings(t *testing.T) {
	for _, tt := range []blockTest{
		{"bold", "**Is it free?**\nYes.", "### Is it free?\n\nYes."},
		{"bold words", "**Is** it **free?**\nYes.", "**Is** it **free?**  \nYes."},
		{"next to headings", "= Is it free? =\n**Yes.**", "### Is it free?\n\n**Yes.**"},
		{"next to Markdown headings", "\n### Is it free?\n**Yes.**", "### Is it free?\n\n**Yes.**"},
		{"bold start", "**Is it free?** Yes.", "**Is it free?** Yes."},
	} {
		got := string(ParseReadme([]byte("== FAQ ==\n" + tt.input)).Markdown())
		if want := "## Frequently Asked Questions\n\n" + tt.want + "\n"; got != want {
			t.Errorf("%s: got %q, want %q", tt.name, got, want)
		}
	}
}

// Rules that a review found unpinned.
func TestMarkdownNestingAndCode(t *testing.T) {
	for _, tt := range []struct{ name, input, want string }{
		{"bullet below a numbered item", "1. a\n   * b\n", "1. a\n   * b\n"},
		{"paragraph in a numbered item", "1. a\n\n   para\n", "1. a\n\n   para\n"},
		{"code below a subheading", "= H =\n\n    a b c\n", "### H\n\n```\na b c\n```\n"},
		{
			"indented heading ends code",
			"Text\n\n    $a = 1;\n    = Head =\n    $b = 2;\n",
			"Text\n\n```\n$a = 1;\n```\n\n### Head\n\n```\n$b = 2;\n```\n",
		},
	} {
		got := string(ParseReadme([]byte("== Description ==\n" + tt.input)).Markdown())
		if want := "## Description\n\n" + tt.want; got != want {
			t.Errorf("%s:\ngot  %q\nwant %q", tt.name, got, want)
		}
	}
}

func TestMarkdownScreenshotEntries(t *testing.T) {
	const first = "### a\n<img id=\"screenshot-1\" src=\"/screenshot-1.png\" alt=\"a\" />\n"
	for _, tt := range []struct{ name, input, want string }{
		{"nested bullet is no screenshot", "1. a\n   - b\n", first + "\n- b\n"},
		{"image credits are no screenshots", "* photo.jpg, license CC0\n", "* photo.jpg, license CC0\n"},
	} {
		got := string(ParseReadme([]byte("== Screenshots ==\n" + tt.input)).Markdown())
		if want := "## Screenshots\n\n" + tt.want; got != want {
			t.Errorf("%s:\ngot  %q\nwant %q", tt.name, got, want)
		}
	}
}
