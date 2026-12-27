package parser

import "strings"

// tagClass tells how the text behind a '<' is meant.
type tagClass uint8

const (
	tagNone     tagClass = iota // a plain less-than sign
	tagMarkup                   // HTML that Markdown renderers support
	tagLiteral                  // a tag that is mentioned, not used, such as <head>
	tagAutolink                 // <https://example.com> or <me@example.com>
	tagComment                  // <!-- ... -->
)

type tagInfo uint8

const (
	tagInline tagInfo = iota + 1
	tagVoid           // inline without a closing tag
	tagBlock          // starts an HTML block that has to be closed
	tagPart           // like tagBlock, but the closing tag is optional
)

// markupTags lists the tags that real readmes use; they are passed through.
// Everything else would silently disappear when rendered, so it is escaped.
var markupTags = map[string]tagInfo{
	"a": tagInline, "b": tagInline, "cite": tagInline, "code": tagInline, "del": tagInline, "em": tagInline,
	"font": tagInline, "i": tagInline, "small": tagInline, "span": tagInline, "strong": tagInline,
	"sup": tagInline, "u": tagInline,

	"br": tagVoid, "img": tagVoid,

	"blockquote": tagBlock, "center": tagBlock, "div": tagBlock, "dl": tagBlock, "h1": tagBlock, "h2": tagBlock,
	"h3": tagBlock, "h4": tagBlock, "h5": tagBlock, "h6": tagBlock, "iframe": tagBlock, "ol": tagBlock,
	"pre": tagBlock, "table": tagBlock, "ul": tagBlock,

	"dd": tagPart, "dt": tagPart, "hr": tagPart, "li": tagPart, "p": tagPart, "tbody": tagPart, "td": tagPart,
	"th": tagPart, "thead": tagPart, "tr": tagPart,
}

// tagName returns the lowercase name of the tag s starts with, or "" if it is
// not a well-formed tag. s must begin with '<'.
func tagName(s string) (name string, closing bool) {
	s, closing = strings.CutPrefix(s[1:], "/")
	n := 0
	for n < len(s) && isAlnum(s[n]) {
		n++
	}
	if n < len(s) && strings.IndexByte(" \t/>", s[n]) < 0 {
		return "", closing
	}
	return strings.ToLower(s[:n]), closing
}

// parseTag looks up the tag s starts with. s must begin with '<'.
func parseTag(s string) (info tagInfo, closing bool) {
	name, closing := tagName(s)
	return markupTags[name], closing
}

// classifyTag classifies the text following a '<', with which s must begin.
func classifyTag(s string) tagClass {
	if len(s) < 2 {
		return tagNone
	}
	switch c := s[1]; {
	case strings.HasPrefix(s, "<!--"):
		return tagComment
	case c == '?', c == '!':
		return tagLiteral
	case c != '/' && !isLetter(c):
		return tagNone
	}
	if info, _ := parseTag(s); info != 0 {
		return tagMarkup
	}
	// Scripts such as <javascript://...> are no links either.
	end := strings.IndexAny(s[1:], " \t<>`") + 1
	if s[end] == '>' {
		target := s[1:end]
		if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") ||
			strings.HasPrefix(target, "mailto:") || strings.IndexByte(target, '@') > 0 {
			return tagAutolink
		}
	}
	return tagLiteral
}

// inliner converts one line of text to inline Markdown. Text is copied as is,
// except for constructs that WordPress.org renders but CommonMark does not, and
// for tags that would make text disappear. The result is untrusted Markdown with
// raw HTML in it: escaping tags repairs the display, it does not sanitize.
//
// All searches either consume what they scan or fail at most once per delimiter,
// which keeps the conversion linear.
type inliner struct {
	dst []byte
	s   string

	noCodeEnd    uint32 // bit n: no run of n backticks follows
	noCommentEnd bool

	closers    map[string]int // unclaimed closing tags in the rest of the line
	openBlocks int
}

func appendInline(dst []byte, s string) []byte {
	// Most lines have none of these, and IndexByte is much faster than IndexAny. A
	// backslash matters only in front of them.
	if strings.IndexByte(s, '<') < 0 && strings.IndexByte(s, '`') < 0 && strings.IndexByte(s, ']') < 0 {
		return append(dst, s...)
	}
	in := inliner{dst: dst, s: s}
	for {
		next := strings.IndexAny(in.s, "<`]\\")
		if next < 0 {
			return append(in.dst, in.s...)
		}
		in.copy(next)
		switch in.s[0] {
		case '\\':
			if strings.HasPrefix(in.s, `\<`) {
				in.s = in.s[1:]
				in.escape() // goldmark can miss the backslash after a line break
			} else {
				in.copy(min(2, len(in.s)))
			}
		case '`':
			in.backticks()
		case ']':
			in.copy(1)
			// Repairs "[text] (https://...)". Without a text the link would be invisible.
			if n := len(in.dst); strings.HasPrefix(in.s, " (http") && (n < 2 || in.dst[n-2] != '[') {
				in.s = in.s[1:]
			}
		case '<':
			in.lessThan(len(in.dst) == len(dst))
		}
	}
}

// copy moves n bytes to the output unchanged.
func (in *inliner) copy(n int) {
	in.dst = append(in.dst, in.s[:n]...)
	in.s = in.s[n:]
}

// backticks copies a code span. Unclosed backticks are escaped, or a renderer
// would pair them with backticks on another line.
func (in *inliner) backticks() {
	run := len(in.s) - len(strings.TrimLeft(in.s, "`"))
	if run < 32 && in.noCodeEnd&(1<<run) == 0 {
		if size := codeSpanLen(in.s, run); size > 0 {
			in.copy(size)
			return
		}
		in.noCodeEnd |= 1 << run
	}
	for range run {
		in.dst = append(in.dst, "\\`"...)
	}
	in.s = in.s[run:]
}

// codeSpanLen returns the length of the code span that a run of backticks opens
// at the start of s, or 0 if it is not closed.
func codeSpanLen(s string, run int) int {
	for end := run; ; {
		at := strings.Index(s[end:], s[:run])
		if at < 0 {
			return 0
		}
		closer := s[end+at:]
		size := len(closer) - len(strings.TrimLeft(closer, "`"))
		end += at + size
		if size == run {
			return end
		}
	}
}

func (in *inliner) lessThan(lineStart bool) {
	switch classifyTag(in.s) {
	case tagComment:
		in.comment()
	case tagMarkup:
		in.markup(lineStart)
	case tagAutolink:
		in.copy(strings.IndexByte(in.s, '>') + 1)
	case tagLiteral:
		in.escape()
	case tagNone:
		in.copy(1)
	}
}

func (in *inliner) escape() {
	in.dst = append(in.dst, "&lt;"...)
	in.s = in.s[1:]
}

// comment drops an HTML comment, as WordPress.org does.
func (in *inliner) comment() {
	if !in.noCommentEnd {
		if _, after, ok := strings.Cut(in.s, "-->"); ok {
			in.s = after
			return
		}
		in.noCommentEnd = true
	}
	in.escape()
}

// markup copies a supported tag, or escapes it if it is only mentioned.
func (in *inliner) markup(lineStart bool) {
	end := strings.IndexAny(in.s[1:], "<>`") + 1
	if end == 0 && strings.IndexByte(in.s, '=') > 0 {
		in.copy(1) // the tag continues on the next line
		return
	}
	name, closing := tagName(in.s)
	info := markupTags[name]
	if in.s[end] != '>' || in.isMention(name, in.s[:end], closing) {
		in.escape()
		return
	}
	in.copy(end + 1)
	if lineStart && (info == tagBlock || info == tagPart) {
		// Renderers read the rest of the line as HTML.
		in.dst = appendHTML(in.dst, in.s)
		in.s = ""
	}
}

// isMention tells "Fixed the <div> wrapper" from HTML that is used: a tag is a
// mention if it has no attributes, its counterpart is missing on the line, and it
// is not an inline tag directly in front of a word, as in "<b>Note that".
func (in *inliner) isMention(name, tag string, closing bool) bool {
	switch info := markupTags[name]; {
	case info != tagInline && info != tagBlock:
		return false
	case !closing:
		if !in.claimCloser(name) && strings.IndexByte(tag, '=') < 0 {
			after := in.s[len(tag)+1:]
			return info == tagBlock || after == "" || !isAlnum(after[0])
		}
		if info == tagBlock {
			in.openBlocks++
		}
	case info == tagBlock:
		if in.openBlocks == 0 {
			return true
		}
		in.openBlocks--
	}
	return false
}

// claimCloser reports whether the element that opens at the start of the
// remaining line is closed there. Every closing tag counts for one element.
func (in *inliner) claimCloser(name string) bool {
	if in.closers == nil {
		in.closers = map[string]int{}
		for s := in.s; ; s = s[2:] {
			at := strings.Index(s, "</")
			if at < 0 {
				break
			}
			s = s[at:]
			closer, _ := tagName(s)
			in.closers[closer]++
		}
	}
	in.closers[name]--
	return in.closers[name] >= 0
}

// appendHTML appends a line of raw HTML. Markdown is not interpreted there, but
// tags that are only mentioned still have to be escaped.
func appendHTML(dst []byte, s string) []byte {
	// A comment that is not closed on the line would hide the rest of the page.
	closed := len(s) - strings.LastIndex(s, "-->")
	for {
		at := strings.IndexByte(s, '<')
		if at < 0 {
			return append(dst, s...)
		}
		dst = append(dst, s[:at]...)
		s = s[at:]
		comment := len(s) > closed && strings.HasPrefix(s, "<!--")
		if info, _ := parseTag(s); info != 0 || comment {
			dst = append(dst, '<')
		} else {
			dst = append(dst, "&lt;"...)
		}
		s = s[1:]
	}
}

// codeTagLen returns the length of the <code> start tag s begins with, or 0.
func codeTagLen(s string) int {
	if !strings.HasPrefix(s, "<code>") && !strings.HasPrefix(s, "<code ") {
		return 0
	}
	return strings.IndexByte(s, '>') + 1
}

// longestRun returns the length of the longest run of c in s.
func longestRun(s string, c byte) int {
	longest, run := 0, 0
	for i := range len(s) {
		if s[i] != c {
			run = 0
			continue
		}
		run++
		longest = max(longest, run)
	}
	return longest
}

func appendRepeat(dst []byte, c byte, n int) []byte {
	for range n {
		dst = append(dst, c)
	}
	return dst
}

// videoURL converts a line such as "[youtube https://...]" to the URL.
func videoURL(line string) (string, bool) {
	url, ok := strings.CutPrefix(line, "[youtube ")
	if !ok {
		url, ok = strings.CutPrefix(line, "[vimeo ")
	}
	url, closed := strings.CutSuffix(url, "]")
	url = strings.TrimSpace(url)
	return url, ok && closed && strings.HasPrefix(url, "http") && !strings.ContainsAny(url, " \t[]<>`")
}
