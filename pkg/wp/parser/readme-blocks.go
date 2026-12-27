package parser

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxOpenHeading separates headings that lack their closing marker from prose
// that happens to start with an equals sign.
const maxOpenHeading = 120

type blockKind uint8

const (
	blockText blockKind = iota
	blockBlank
	blockHeading
	blockRule
	blockItem
	blockFence
	blockIndented  // code by indentation
	blockDelimited // code or a comment, up to a closing delimiter
	blockHTML
)

// block is what a source line starts.
type block struct {
	kind   blockKind
	indent int
	text   string // line without indentation and opening delimiter
	rest   string // text following a closed heading on the same line
	marker string // list marker
	level  int    // heading level

	closer string // delimiter that ends the block, or the fence that opened it
}

// closers tells which delimiters can be closed on the lines after a line.
type closers struct {
	backtick, comment, pre, code bool

	fence, tildeFence int // length of the longest closing fence
}

// closersAfter returns what can be closed after line i. An opening delimiter
// without a counterpart in its section is ordinary text. One pass over the
// section answers that for all of its lines, which keeps the run time linear.
func (w *mdWriter) closersAfter(i int) closers {
	if len(w.closers) == 0 {
		w.closers = slices.Grow(w.closers, len(w.lines))[:len(w.lines)]
		var after closers
		for j, line := range slices.Backward(w.lines) {
			w.closers[j] = after
			after.add(line)
		}
	}
	return w.closers[i]
}

func (c *closers) add(line string) {
	c.comment = c.comment || strings.Contains(line, "-->")
	c.pre = c.pre || strings.Contains(line, "</pre>")
	c.code = c.code || strings.Contains(line, "</code>")
	if len(line) > 2 && line[0] == '=' && line[len(line)-1] == '=' {
		c.backtick = false // a stray backtick must not swallow a heading
	} else if strings.Count(line, "`")%2 == 1 {
		c.backtick = true
	}
	if line = strings.TrimSpace(line); isRuleOf(line, "`") {
		c.fence = max(c.fence, len(line))
	} else if isRuleOf(line, "~") {
		c.tildeFence = max(c.tildeFence, len(line))
	}
}

// classify determines which block line i starts. inParagraph is set when the
// previous line is paragraph text that this line would otherwise continue.
func (w *mdWriter) classify(i int, inParagraph bool) (b block) {
	b.indent, b.text = indentation(w.lines[i])
	if b.text == "" || isRuleOf(b.text, "-*_+=# \t") { // or a stray character
		b.kind = blockBlank
		if len(b.text) >= 3 && strings.IndexByte("=#", b.text[0]) < 0 {
			b.kind = blockRule
		}
		return b
	}
	if n := w.itemMarker(i, b.text, inParagraph && w.depth == 0); n > 0 {
		b.kind, b.marker, b.text = blockItem, b.text[:n], strings.TrimSpace(b.text[n:])
		return b
	}
	if !inParagraph && w.isIndentedCode(&b) {
		b.kind = blockIndented
		return b
	}

	switch b.text[0] {
	case '=':
		classifyEquals(&b)
	case '#':
		classifyHash(&b)
	case '`', '~':
		w.classifyCode(i, &b)
	case '<':
		w.classifyHTML(i, &b)
	case '*':
		if w.boldHeadings && isBold(b.text) {
			b.kind, b.level, b.text = blockHeading, subheadingLevel, strings.Trim(b.text, "* \t")
		}
	}
	return b
}

// isIndentedCode reports whether the line starts a code block by indentation.
// Indented headings, sentences and parts of an HTML block are the result of
// careless formatting and are not code.
func (w *mdWriter) isIndentedCode(b *block) bool {
	if b.indent < w.codeIndent() || b.text[0] == '=' || w.openTags > 0 {
		return false
	}
	if w.trimmed {
		return strings.IndexByte(";{", b.text[len(b.text)-1]) >= 0 || strings.HasPrefix(b.text, "<?")
	}
	return !isSentence(b.text)
}

// codeIndent returns the indentation that turns text into code.
func (w *mdWriter) codeIndent() int {
	if w.depth > 0 {
		return w.lists[w.depth-1].indent + 8
	}
	return 4
}

// isSentence tells indented prose from code.
func isSentence(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsUpper(r) && strings.Count(s, " ") >= 3 && !strings.ContainsAny(s, "{}$;=<>\\")
}

// classifyEquals handles "= Title =" and its variants without blanks, without a
// closing marker and with text after it.
func classifyEquals(b *block) {
	open := strings.TrimLeft(b.text, "= \t")
	title, rest := strings.TrimRight(open, "= \t"), ""
	if title == open {
		title, rest, _ = strings.Cut(open, " =")
		if len(title) > maxOpenHeading {
			return
		}
	}
	b.kind, b.level, b.text, b.rest = blockHeading, subheadingLevel, title, strings.TrimSpace(rest)
}

func classifyHash(b *block) {
	title := strings.TrimLeft(b.text, "#")
	hashes := len(b.text) - len(title)
	if hashes == 1 && title[0] != ' ' && title[0] != '\t' {
		return // a hashtag or a number sign
	}
	b.kind, b.level, b.text = blockHeading, min(max(hashes, subheadingLevel), 6), strings.Trim(title, "# \t")
}

// classifyCode recognizes fenced code and the WordPress.org code block syntax, a
// code span that covers several lines.
func (w *mdWriter) classifyCode(i int, b *block) {
	info := strings.TrimLeft(b.text, b.text[:1])
	fence := b.text[:len(b.text)-len(info)]
	longest := w.closersAfter(i).fence
	if fence[0] == '~' {
		longest = w.closersAfter(i).tildeFence
	}
	switch {
	case len(fence) >= 3 && len(fence) <= longest && !strings.ContainsAny(info, "`~"):
		b.kind, b.text, b.closer = blockFence, strings.TrimSpace(info), fence
	case strings.Count(b.text, "`") == 1 && fence == "`" && w.closersAfter(i).backtick:
		b.kind, b.text, b.closer = blockDelimited, info, "`"
	}
}

func (w *mdWriter) classifyHTML(i int, b *block) {
	var closer string
	var closes bool
	text := b.text
	switch {
	case isLineBreak(b.text):
		b.kind = blockBlank
		return
	case strings.HasPrefix(b.text, "<!--"):
		closer, closes = "-->", w.closersAfter(i).comment
	case startsWithPre(b.text):
		closer, closes = "</pre>", w.closersAfter(i).pre
		if _, after, ok := strings.Cut(text, ">"); ok {
			text = after
		}
		text = text[codeTagLen(text):]
	case codeTagLen(b.text) > 0 && !strings.Contains(b.text, "</code>"):
		closer, closes = "</code>", w.closersAfter(i).code
		text = text[codeTagLen(text):]
	default:
		if info, _ := parseTag(b.text); info == tagBlock || info == tagPart {
			b.kind = blockHTML
		}
		return
	}
	if closes || strings.Contains(text, closer) {
		b.kind, b.text, b.closer = blockDelimited, text, closer
	}
}

// startsWithPre also accepts an incomplete tag, because renderers do.
func startsWithPre(s string) bool {
	return len(s) > 3 && strings.EqualFold(s[:4], "<pre") && (len(s) == 4 || !isAlnum(s[4]))
}

// isBold reports whether s is bold from start to end.
func isBold(s string) bool {
	return strings.HasPrefix(s, "**") && strings.HasSuffix(s, "**") && strings.Count(s, "**") == 2
}

// startsHTML reports whether renderers read the lines below s, the start of a
// paragraph, as HTML: s starts with a block tag or consists of another tag.
func startsHTML(s string) bool {
	if !strings.HasPrefix(s, "<") {
		return false
	}
	info, _ := parseTag(s)
	return info >= tagBlock || info != 0 && strings.HasSuffix(s, ">") && strings.Count(s, "<") == 1
}

func isLineBreak(s string) bool {
	return s == "<br>" || s == "<br/>" || s == "<br />"
}

func endsWithLineBreak(s string) bool {
	return strings.HasSuffix(s, "<br>") || strings.HasSuffix(s, "<br/>") || strings.HasSuffix(s, "<br />")
}

// itemMarker returns the length of the list marker that s, the text of line i,
// starts with, or 0. Markers that lack the following space are accepted when the
// context confirms the list. inParagraph is set when s continues a paragraph
// outside of any list.
func (w *mdWriter) itemMarker(i int, s string, inParagraph bool) int {
	c := s[0]
	if isDigit(c) {
		number, size := orderedMarker(s)
		if inParagraph && number != 1 {
			return 0 // a sentence may continue with a number and a period
		}
		return size
	}
	if c != '*' && c != '-' && c != '+' {
		return 0
	}
	if s[1] == ' ' || s[1] == '\t' {
		return 1
	}
	r, _ := utf8.DecodeRuneInString(s[1:])
	if c == '+' || c == '*' && strings.Count(s, "*") > 1 || c == '-' && isDigit(s[1]) || !isWordRune(r) || !w.hasSibling(i, s[:1]) {
		return 0
	}
	return 1
}

// hasSibling reports whether a line next to line i uses the same marker.
func (w *mdWriter) hasSibling(i int, marker string) bool {
	return i > 0 && strings.HasPrefix(strings.TrimSpace(w.lines[i-1]), marker) ||
		i+1 < len(w.lines) && strings.HasPrefix(strings.TrimSpace(w.lines[i+1]), marker)
}

// orderedMarker returns the number and the length of an ordered list marker.
func orderedMarker(s string) (number, size int) {
	n := 0
	for n < len(s) && n < 9 && isDigit(s[n]) {
		number = number*10 + int(s[n]-'0')
		n++
	}
	if n == 0 || n == len(s) || s[n] != '.' && s[n] != ')' {
		return 0, 0
	}
	n++
	if n == len(s) || s[n] == ' ' || s[n] == '\t' {
		return number, n
	}
	// "1.Upload the plugin", but not "2.x" or "1.0".
	r, _ := utf8.DecodeRuneInString(s[n:])
	if number < 100 && (unicode.IsUpper(r) || r >= utf8.RuneSelf && unicode.IsLetter(r) || strings.HasPrefix(s[n:], "**")) {
		return number, n
	}
	return 0, 0
}
