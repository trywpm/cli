package parser

import (
	"bytes"
	"html"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// decodeText converts raw file bytes to valid UTF-8 text without a BOM or
// control characters.
//
// Bytes that are not valid UTF-8 are read as Windows-1252, the usual encoding of
// legacy readmes, one byte at a time so that a single stray byte does not
// corrupt an otherwise valid file. ASCII text in UTF-16 survives because only its
// BOM and NUL bytes are dropped.
func decodeText(b []byte) string {
	b = bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF"))
	b = bytes.TrimPrefix(b, []byte("\xFF\xFE"))
	s := string(b)
	if !utf8.ValidString(s) {
		s = repairUTF8(s)
	}
	if !hasStrayControl(s) {
		return s
	}
	return string(slices.DeleteFunc([]byte(s), func(c byte) bool { return isStrayControl[c] }))
}

// isStrayControl marks the control characters that are not whitespace in text.
var isStrayControl = func() (stray [256]bool) {
	for c := range ' ' {
		stray[c] = c != '\t' && c != '\n' && c != '\r'
	}
	stray[0x7F] = true
	return stray
}()

func hasStrayControl(s string) bool {
	for i := range len(s) {
		if isStrayControl[s[i]] {
			return true
		}
	}
	return false
}

func repairUTF8(s string) string {
	var sb strings.Builder
	sb.Grow(len(s) + len(s)/8)
	for i, r := range s {
		if r == utf8.RuneError && !strings.HasPrefix(s[i:], "\uFFFD") {
			r = charmap.Windows1252.DecodeByte(s[i])
			if r == utf8.RuneError {
				r = ' '
			}
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

func isAlnum(c byte) bool {
	return isLetter(c) || isDigit(c)
}

func isLetter(c byte) bool {
	return c|0x20 >= 'a' && c|0x20 <= 'z'
}

func isPunct(c byte) bool {
	return c > ' ' && c < 0x7F && !isAlnum(c)
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

// normalizeKey appends the lowercase ASCII letters and digits of s to buf[:0], so
// that "Change Log", "Change-log" and "**Changelog" compare equal.
func normalizeKey(buf []byte, s string) []byte {
	buf = buf[:0]
	for i := range len(s) {
		if c := s[i]; isAlnum(c) {
			buf = append(buf, c|0x20) // digits have this bit set already
		}
	}
	return buf
}

// plainText reduces a metadata value to display text: inline Markdown and HTML
// tags are removed, entities are decoded, whitespace is collapsed and invisible
// characters are dropped. The result is plain text, not safe HTML: "&lt;b>"
// becomes "<b>", and whoever puts the value on a page has to escape it.
func plainText(s string) string {
	if strings.ContainsAny(s, "<*_`[\\") {
		s = stripMarkup(s)
	}
	return cleanSpace(html.UnescapeString(s))
}

// stripMarkup removes inline markup in one pass. Every search either consumes
// what it scans or is known to succeed, which keeps the run time linear.
func stripMarkup(s string) string {
	dst := make([]byte, 0, 512) // on the stack
	var open emphasis
	textEnd, linkEnd, lastParen := -1, 0, strings.LastIndexByte(s, ')')
	before := byte(' ')
	for i := 0; i < len(s); {
		text, size := s[i:i+1], 1
		switch c := s[i]; c {
		case '\\':
			if i+1 < len(s) && isPunct(s[i+1]) {
				text, size = s[i+1:i+2], 2
			}
		case '`':
			if n := strings.IndexByte(s[i+1:], '`'); n > 0 {
				text, size = s[i+1:i+1+n], n+2
			}
		case '<':
			text, size = plainTag(s[i:])
		case '[':
			if i > lastParen {
				break
			}
			if n, end := linkLen(s[i:]); end > 0 {
				text, textEnd, linkEnd = "", i+n, i+end
				if before == '!' { // an image
					dst, size = dst[:len(dst)-1], end
				}
			}
		case ']':
			if i == textEnd {
				text, size = "", linkEnd-i
			}
		case '*', '_':
			size = len(s[i:]) - len(strings.TrimLeft(s[i:], s[i:i+1]))
			text = s[i : i+size]
			if open.closes(dst, text, before, s[min(i+size, len(s)-1)]) {
				text = ""
			}
		}
		dst = append(dst, text...)
		i += size
		before = s[i-1]
	}
	return string(dst)
}

// plainTag returns the text that is left of the tag s starts with, and the
// length of the tag. Tags that are only mentioned are text.
func plainTag(s string) (text string, size int) {
	if end := strings.IndexAny(s[1:], "<>") + 1; s[end] == '>' {
		if class := classifyTag(s); class == tagMarkup {
			return "", end + 1
		} else if class == tagAutolink {
			return s[1:end], end + 1
		}
	}
	return s[:1], 1
}

// linkLen returns the length of "[text" and of the link "[text](url)" that s
// starts with, or 0 if it is not a link.
func linkLen(s string) (text, link int) {
	text = strings.IndexAny(s[1:], "[]") + 1
	if !strings.HasPrefix(s[text:], "](") {
		return 0, 0
	}
	end := strings.IndexByte(s[text:], ')')
	if end < 0 {
		return 0, 0
	}
	return text, text + end + 1
}

// emphasis holds where the last run of each marker that may open emphasis is in
// the output, plus one: '*' first, then '_', by length.
type emphasis [2][4]int

// closes reports whether the marker, a run of asterisks or underscores, ends
// emphasis. The run that began it is overwritten with NUL bytes, which cleanSpace
// drops. A marker inside a word, as in snake_case or 2*3*4, does not start
// emphasis.
func (e *emphasis) closes(dst []byte, marker string, before, after byte) bool {
	if len(marker) > 3 {
		return false
	}
	start := &e[marker[0]&1][len(marker)]
	if *start > 0 && (len(marker) > 1 || before > ' ') && (marker[0] == '*' || !isAlnum(after)) {
		clear(dst[*start-1:][:len(marker)])
		*start = 0
		return true
	}
	if !isAlnum(before) && after > ' ' {
		*start = len(dst) + 1
	}
	return false
}

// cleanSpace collapses runs of whitespace and drops the invisible characters
// with which a value would fail validator.IsSafeString.
func cleanSpace(s string) string {
	afterSpace := true
	s = strings.Map(func(r rune) rune {
		switch {
		case r > ' ' && r < 0x7F:
		case unicode.IsSpace(r):
			if afterSpace {
				return -1
			}
			afterSpace = true
			return ' '
		case r == '\u200C', r == '\u200D': // joiners carry meaning in many scripts
		case unicode.In(r, unicode.C), r == utf8.RuneError, r == '\uFFFC', r == '\u3164':
			return -1
		}
		afterSpace = false
		return r
	}, s)
	return strings.TrimSuffix(s, " ")
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}
