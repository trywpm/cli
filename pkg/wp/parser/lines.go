package parser

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// isRuleOf reports whether s consists of characters from set only.
func isRuleOf(s, set string) bool {
	for i := range len(s) {
		if strings.IndexByte(set, s[i]) < 0 {
			return false
		}
	}
	return s != ""
}

// trimBlank drops leading and trailing blank lines.
func trimBlank(lines []string) []string {
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// splitLines splits s on LF, CRLF and CR line endings and drops trailing
// whitespace from every line. The lines share memory with s.
func splitLines(s string) []string {
	lines := make([]string, 0, strings.Count(s, "\n")+1)
	for line := range strings.SplitSeq(s, "\n") {
		// After trimming only classic Mac files still hold a CR.
		for part := range strings.SplitSeq(trimRight(line), "\r") {
			lines = append(lines, trimRight(part))
		}
	}
	return lines
}

func trimRight(s string) string {
	if s == "" || s[len(s)-1] > ' ' && s[len(s)-1] < utf8.RuneSelf {
		return s // nearly every line
	}
	return strings.TrimRightFunc(s, unicode.IsSpace)
}

// indentation returns the width of the leading whitespace of line, with tabs
// expanded to four columns, and the remaining text.
func indentation(line string) (width int, text string) {
	for i := range len(line) {
		switch line[i] {
		case ' ':
			width++
		case '\t':
			width += 4 - width%4
		default:
			line = line[i:]
			if line[0] >= utf8.RuneSelf {
				// Unicode spaces are decoration, not indentation.
				line = strings.TrimLeftFunc(line, unicode.IsSpace)
			}
			return width, line
		}
	}
	return width, ""
}

// stripIndent removes up to width columns of leading whitespace from line.
func stripIndent(line string, width int) string {
	col := 0
	for ; col < width && line != ""; line = line[1:] {
		switch line[0] {
		case ' ':
			col++
		case '\t':
			col += 4 - col%4
		default:
			return line
		}
	}
	if col > width { // the last tab reaches beyond the indentation
		return strings.Repeat(" ", col-width) + line
	}
	return line
}
