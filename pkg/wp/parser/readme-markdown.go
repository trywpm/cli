package parser

import (
	"bytes"
	"cmp"
	"html"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Markdown renders the body of the readme as CommonMark with GFM tables.
//
// Sections keep their source order. The title and headers are not included;
// they are package metadata. Quotes, tables and link references mean the same in
// Markdown and are written like any other text.
func (r *Readme) Markdown() []byte {
	size := 0
	for i := range r.Sections {
		for _, line := range r.Sections[i].lines {
			size += len(line) + 2
		}
	}

	w := mdWriter{buf: make([]byte, 0, size+size/8)}
	for i := range r.Sections {
		w.section(&r.Sections[i])
	}
	if w.buf = bytes.TrimRight(w.buf, " \n"); len(w.buf) > 0 {
		w.buf = append(w.buf, '\n')
	}
	return w.buf
}

const (
	subheadingLevel = 3

	// blockMarkers are the characters that put a block into a quote or a list.
	blockMarkers = "> \t*-+.)0123456789"

	// maxScreenshots bounds the output. Real packages have up to 41.
	maxScreenshots = 60
)

// mdWriter renders sections block by block.
type mdWriter struct {
	buf []byte

	lines   []string  // lines of the current section
	closers []closers // what the lines after each of them close, see closersAfter

	// lists is the stack of open lists. Deeper nesting is flattened.
	lists [8]listLevel
	depth int

	gap          bool // a blank line or another block separates the next block from the open list
	answers      bool // the section consists of questions and answers
	trimmed      bool // the next text is trimmed, so that its indentation has no meaning
	boldHeadings bool // lines that are bold as a whole act as headings
	openTags     int  // HTML block elements that are not closed yet
	screenshots  int  // number of screenshots in the current section
}

// listLevel describes an open list.
type listLevel struct {
	indent  int // source column of the marker
	column  int // output column of the marker
	content int // output column of the item text
}

func (w *mdWriter) section(s *Section) {
	if len(s.lines) == 0 && s.Kind != SectionOther {
		return
	}
	w.lines, w.closers, w.openTags, w.screenshots = s.lines, w.closers[:0], 0, 0
	w.answers = s.Kind == SectionFAQ || s.Kind == SectionUpgradeNotice
	w.boldHeadings = w.answers && !hasHeadings(s.lines)

	w.heading(2, s.Title)
	if s.Kind == SectionScreenshots {
		w.screenshotList()
		return
	}
	for i := 0; i < len(w.lines); {
		i = w.block(i)
	}
}

func hasHeadings(lines []string) bool {
	return slices.ContainsFunc(lines, func(line string) bool {
		_, t := indentation(line)
		return t != "" && (t[0] == '=' || t[0] == '#')
	})
}

// block renders the block starting at line i and returns the index of the line
// after it.
func (w *mdWriter) block(i int) int {
	b := w.classify(i, false)
	afterHeading := w.trimmed
	if b.kind != blockBlank {
		w.trimmed = false
	}

	switch b.kind {
	case blockBlank:
		w.gap = true
	case blockHeading:
		w.heading(b.level, b.text)
		if b.rest != "" {
			return w.text(i, &block{text: b.rest})
		}
	case blockRule:
		if !afterHeading {
			column := w.enter(b.indent)
			w.startBlock()
			w.buf = append(appendRepeat(w.buf, ' ', column), "---\n"...)
		}
		w.gap = true
	case blockItem:
		return w.item(i, &b)
	case blockFence:
		// classify made sure that there is a closing fence.
		end := i + 1 + slices.IndexFunc(w.lines[i+1:], func(line string) bool {
			return strings.HasPrefix(strings.TrimSpace(line), b.closer) && isRuleOf(strings.TrimSpace(line), b.closer[:1])
		})
		w.code(w.lines[i+1:end], b.text, b.indent, w.codeColumn(b.indent))
		return end + 1
	case blockIndented:
		return w.indentedCode(i, &b)
	case blockDelimited:
		return w.delimited(i, &b)
	case blockHTML:
		return w.html(i)
	case blockText:
		return w.text(i, &b)
	}
	return i + 1
}

// startBlock separates the next block from the previous one, which ended its line.
func (w *mdWriter) startBlock() {
	if len(w.buf) > 0 && !bytes.HasSuffix(w.buf, []byte("\n\n")) {
		w.buf = append(w.buf, '\n')
	}
}

// enter closes the lists that content indented by indent does not belong to and
// returns the output column for it.
func (w *mdWriter) enter(indent int) int {
	for w.depth > 0 && indent < w.lists[w.depth-1].indent+2 {
		w.depth--
	}
	if w.depth == 0 {
		return 0
	}
	return w.lists[w.depth-1].content
}

func (w *mdWriter) heading(level int, title string) {
	w.depth = 0
	w.startBlock()
	w.buf = appendRepeat(w.buf, '#', level)
	w.buf = append(w.buf, ' ')
	w.buf = appendInline(w.buf, title)
	w.buf = append(w.buf, '\n')
	// WordPress.org trims sections and answers.
	w.trimmed = level < subheadingLevel || w.answers
}

// text renders a paragraph, or a heading if it is underlined.
func (w *mdWriter) text(i int, b *block) int {
	column := w.enter(b.indent)
	end := w.paragraphEnd(i)
	if end == i+1 && end < len(w.lines) && isUnderlined(b.text, strings.TrimSpace(w.lines[end])) {
		w.heading(subheadingLevel, b.text)
		return end + 1
	}
	w.startBlock()
	w.buf = appendRepeat(w.buf, ' ', column)
	w.paragraph(b.text, i, end, column)
	return end
}

// isUnderlined reports whether under turns the single line text into a heading.
func isUnderlined(text, under string) bool {
	return len(text) <= maxOpenHeading && !strings.HasPrefix(text, "http") &&
		(isRuleOf(under, "=") || isRuleOf(under, "-") && len(under) > 1)
}

// paragraphEnd returns the index after the last line of the paragraph starting
// at line i.
func (w *mdWriter) paragraphEnd(i int) int {
	end := i + 1
	for end < len(w.lines) && w.classify(end, true).kind == blockText {
		end++
	}
	return end
}

// paragraph writes the text of the lines from i up to end, of which line is what
// remains of the first one. As the readme standard demands, every line break in
// the source is a line break in the output.
func (w *mdWriter) paragraph(line string, i, end, column int) {
	table, start := false, true
	for ; ; i++ {
		table = table || i+1 < end && isRuleOf(w.lines[i+1], "|:- \t")
		w.textLine(i, line, table)
		// A tag at the start of a paragraph or quote needs a blank line below it.
		start = (start || strings.HasPrefix(line, ">")) && startsHTML(strings.TrimLeft(line, blockMarkers))
		if i+1 >= end {
			break
		}
		if start {
			w.buf = append(w.buf, '\n')
		} else if !endsWithLineBreak(line) {
			w.buf = append(w.buf, "  "...)
		}
		w.buf = append(w.buf, '\n')
		w.buf = appendRepeat(w.buf, ' ', column)
		line = strings.TrimSpace(w.lines[i+1])
	}
	w.buf = append(w.buf, '\n')
	w.gap = start
}

// textLine writes line i of a paragraph. An opening delimiter at its start, or
// behind the markers of quotes and lists, is ordinary text and must not open a
// block here. appendInline escapes unclosed backticks, comments and tags without
// attributes.
func (w *mdWriter) textLine(i int, line string, table bool) {
	for line != "" && strings.IndexByte(blockMarkers, line[0]) >= 0 {
		w.buf, line = append(w.buf, line[0]), line[1:]
	}
	if strings.HasPrefix(line, "~~~") {
		w.buf = append(w.buf, '\\')
	}
	if startsWithPre(line) && !strings.Contains(line, "</pre>") ||
		codeTagLen(line) > 0 && !strings.Contains(line, "</code>") && !w.closersAfter(i).code {
		w.buf = append(w.buf, "&lt;"...)
		line = line[1:]
	}
	if url, ok := videoURL(line); ok {
		w.buf = append(w.buf, url...)
		return
	}
	// Renderers split table cells before they look at anything else.
	for at := 0; table && at < len(line); at++ {
		if line[at] == '|' && (at == 0 || line[at-1] != '\\') {
			w.buf = append(appendInline(w.buf, line[:at]), '|')
			line, at = line[at+1:], -1
		}
	}
	w.buf = appendInline(w.buf, line)
}

// item renders a list item up to the end of its first paragraph.
func (w *mdWriter) item(i int, b *block) int {
	if w.depth == 0 || w.gap {
		w.startBlock()
	}
	level := w.openItem(b.indent, len(b.marker)+1)
	w.buf = appendRepeat(w.buf, ' ', level.column)
	w.buf = append(append(w.buf, b.marker...), ' ')

	end := w.paragraphEnd(i)
	w.paragraph(b.text, i, end, level.content)
	return end
}

// openItem updates the list stack for an item whose marker, including the space,
// is width columns wide. Sources rarely indent nested lists the way CommonMark
// requires, so the output columns are computed from the nesting alone.
func (w *mdWriter) openItem(indent, width int) listLevel {
	for w.depth > 0 && indent < w.lists[w.depth-1].indent {
		w.depth--
	}
	level := listLevel{indent: indent}
	switch {
	case w.depth == 0:
		w.depth++
	case indent > w.lists[w.depth-1].indent && w.depth < len(w.lists):
		level.column = w.lists[w.depth-1].content
		w.depth++
	default:
		level.indent = w.lists[w.depth-1].indent
		level.column = w.lists[w.depth-1].column
	}
	level.content = level.column + width
	w.lists[w.depth-1] = level
	return level
}

// code writes a fenced code block.
func (w *mdWriter) code(lines []string, info string, indent, column int) {
	w.gap = true
	lines = trimBlank(lines)
	if len(lines) == 0 {
		return
	}
	if info == "" && strings.HasPrefix(strings.TrimSpace(lines[0]), "<?php") {
		info = "php"
	}
	fence := 3
	for _, line := range lines {
		fence = max(fence, longestRun(line, '`')+1)
	}

	w.startBlock()
	w.buf = appendRepeat(w.buf, ' ', column)
	w.buf = appendRepeat(w.buf, '`', fence)
	w.buf = append(append(w.buf, info...), '\n')
	for _, line := range lines {
		if line != "" {
			w.buf = appendRepeat(w.buf, ' ', column)
			w.buf = append(w.buf, trimRight(stripIndent(line, indent))...)
		}
		w.buf = append(w.buf, '\n')
	}
	w.buf = appendRepeat(w.buf, ' ', column)
	w.buf = appendRepeat(w.buf, '`', fence)
	w.buf = append(w.buf, '\n')
}

// codeColumn returns the output column of a code block, which belongs to the
// preceding list item if it follows immediately.
func (w *mdWriter) codeColumn(indent int) int {
	if w.depth > 0 && !w.gap {
		return w.lists[w.depth-1].content
	}
	return w.enter(indent)
}

func (w *mdWriter) indentedCode(i int, b *block) int {
	column := w.enter(b.indent)
	limit := w.codeIndent()
	base, end := b.indent, i+1
	for j := i + 1; j < len(w.lines); j++ {
		indent, text := indentation(w.lines[j])
		if text == "" {
			continue
		}
		if indent < limit || text[0] == '=' && text[len(text)-1] == '=' {
			break // an indented heading is no code
		}
		base, end = min(base, indent), j+1
	}
	w.code(w.lines[i:end], "", base, column)
	return end
}

// delimited renders the content of a backtick block, <pre> or <code> element as
// fenced code and drops comments. Text after the closing delimiter is kept.
func (w *mdWriter) delimited(i int, b *block) int {
	var code []string
	last, rest, closed := strings.Cut(b.text, b.closer)
	for !closed {
		code = append(code, last)
		i++
		last, rest, closed = strings.Cut(w.lines[i], b.closer)
		if b.closer == "`" && strings.Count(w.lines[i], "`")%2 == 0 {
			last, closed = w.lines[i], false // holds code spans
		}
	}
	code = append(code, trimRight(last))

	switch b.closer {
	case "`":
		w.code(code, "", b.indent, w.codeColumn(b.indent))
	case "</pre>", "</code>":
		text := strings.TrimSuffix(trimRight(strings.Join(code, "\n")), "</code>")
		// Entities can stand for line breaks and invisible characters, too.
		w.code(splitLines(dropControls(html.UnescapeString(text))), "", b.indent, w.codeColumn(b.indent))
	}
	w.gap = true
	if rest = strings.TrimSpace(rest); rest == "" {
		return i + 1
	}
	return w.text(i, &block{text: rest})
}

// dropControls removes control characters other than whitespace and those that
// reorder text.
func dropControls(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s)
}

// html copies an HTML block. Markdown renderers treat everything up to the next
// blank line as HTML, so one is inserted as soon as the markup is complete.
func (w *mdWriter) html(i int) int {
	w.depth = 0
	w.startBlock()
	open := 0
	for ; i < len(w.lines) && w.lines[i] != ""; i++ {
		line := strings.TrimSpace(w.lines[i])
		if line[0] == '=' || open <= 0 && w.classify(i, true).kind != blockHTML {
			break
		}
		w.buf = append(appendHTML(w.buf, line), '\n')
		open += openTags(line)
	}
	w.openTags = max(w.openTags+open, 0)
	return i
}

// openTags returns the number of block elements s opens minus those it closes.
func openTags(s string) int {
	open := 0
	for i := range len(s) {
		if s[i] != '<' {
			continue
		}
		if info, closing := parseTag(s[i:]); info == tagBlock && closing {
			open--
		} else if info == tagBlock {
			open++
		}
	}
	return open
}

// screenshotList renders a Screenshots section. As on WordPress.org, the position
// in the list and not the written number selects the image, because authors tend
// to number every entry "1.".
func (w *mdWriter) screenshotList() {
	start, first := w.firstScreenshot()
	for i := 0; i < len(w.lines); {
		b := w.classify(i, false)
		if b.kind == blockItem && i >= start && isDigit(b.marker[0]) == isDigit(first.marker[0]) &&
			b.indent < first.indent+2 && w.screenshots < maxScreenshots {
			i = w.screenshot(i, &b)
		} else {
			i = w.block(i)
		}
	}
}

// firstScreenshot returns the first entry and its index, which is the number of
// lines if there is none. Bullets only count as entries if nothing is numbered and
// if they do not credit the images of a theme.
func (w *mdWriter) firstScreenshot() (start int, first block) {
	start = len(w.lines)
	credits := false
	for i := range w.lines {
		b := w.classify(i, false)
		if b.kind != blockItem {
			continue
		}
		if isDigit(b.marker[0]) {
			return i, b
		}
		if first.marker == "" {
			start, first = i, b
		}
		credits = credits || strings.Contains(b.text, "://") || strings.Contains(strings.ToLower(b.text), "licen")
	}
	if credits {
		start = len(w.lines)
	}
	return start, first
}

// screenshot renders the entry b at line i and returns the index of the line
// after its caption.
func (w *mdWriter) screenshot(i int, b *block) int {
	w.depth = 0
	w.openItem(b.indent, 0) // so that the caption ends where the item does
	w.screenshots++
	end := w.paragraphEnd(i)
	caption := b.text
	if end > i+1 {
		caption = strings.Join(strings.Fields(caption+" "+strings.Join(w.lines[i+1:end], " ")), " ")
	}
	n := strconv.Itoa(w.screenshots)
	file, caption := cutScreenshotFile(caption)
	if strings.Contains(caption, "![") || strings.Contains(caption, "<img") {
		w.depth = 0
		w.startBlock()
		w.paragraph(caption, end-1, end, 0) // comes with its own image
		return end
	}
	file = cmp.Or(file, "screenshot-"+n+".png")
	caption = cmp.Or(caption, "Screenshot "+n)
	w.heading(subheadingLevel, caption)
	alt := html.EscapeString(plainText(caption))
	w.buf = append(w.buf, `<img id="screenshot-`+n+`" src="/`+file+`" alt="`+alt+"\" />\n"...)
	return end
}

// cutScreenshotFile splits off a file name such as "screenshot-1.jpg" that some
// authors put in front of the caption.
func cutScreenshotFile(caption string) (file, rest string) {
	const prefix = len("screenshot-")
	name := strings.TrimLeft(caption, "/`*")
	for _, ext := range [...]string{".png", ".jpg", ".jpeg", ".gif"} {
		before, after, ok := strings.Cut(name, ext)
		if ok && len(before) > prefix && strings.EqualFold(before[:prefix], "screenshot-") && isRuleOf(before[prefix:], "0123456789") {
			return "screenshot-" + before[prefix:] + ext, strings.TrimLeft(after, " \t`*:=.-–—")
		}
	}
	return "", caption
}
