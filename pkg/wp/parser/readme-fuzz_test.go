package parser

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// hostileReadmes returns inputs that make backtracking parsers quadratic: a
// repeated unit, alone and followed by a tail that closes it far away.
func hostileReadmes(size int) map[string][]byte {
	const (
		description = "=== A ===\nTags: a\n\n== Description ==\n"
		screenshots = "=== A ===\nTags: a\n\n== Screenshots ==\n"
	)
	inputs := map[string][]byte{}
	for _, shape := range []struct{ name, unit, tail string }{
		{"asterisks", "**a ", "b**"},
		{"backticks", "`a\n", ""},
		{"backticks and headings", "`a\n= b =\n", "`"},
		{"backticks on one line", "\\```a", ""},
		{"brackets", "[a](", ")"},
		{"code", "<code>\n", "</code>"},
		{"comments", "<!-- a\n", "-->"},
		{"captions", "a\n", ""},
		{"double backticks", "``a\n", "`"},
		{"equals", "=== a\n", ""},
		{"fences", "```a\n", "```"},
		{"fences of two sizes", "```a\n````a\n", "`````"},
		{"fences and headings", "```a\n= b =\n", "```"},
		{"fences in lists", "1. a\n```a\n;", "```"},
		{"fences indented below html", "<h2>a</h2>\n\t````a\n", "`````"},
		{"fences indented in a quote", "> a\n\t````a\n<b>\n", ""},
		{"html", "<div>\n\n", "</div>"},
		{"images", "* ![a](b\n", ")"},
		{"inline comments", "<!-- ", "-->"},
		{"items", "* a\n  ", ""},
		{"nested", "\t* a\n", ""},
		{"numbers", "1.\n", ""},
		{"pre", "<pre>\n", "</pre>"},
		{"pre in text", "a\n<pre>\n", "</pre>"},
		{"quotes", "> ", ""},
		{"rows", "`a|", "\n|-|-\n"},
		{"sections", "```a\n== FAQ ==\n", "```"},
		{"tables", "|a|b\n|-|-\n", ""},
		{"tags", "<section ", ">"},
		{"tildes", "~~~a\n", "~~~"},
		{"tildes of two sizes", "~~~~\n~~~a\n", "~~~"},
		{"underlines", "a\n===\n\n", ""},
		{"underscores", "_a__b ", ""},
	} {
		body := strings.Repeat(shape.unit, size/len(shape.unit))
		inputs[shape.name] = []byte(screenshots + "1. a\n" + body)
		inputs[shape.name+" closed in a list"] = []byte(screenshots + "1. a\n" + body + "\n" + shape.tail)
		inputs[shape.name+" closed after a section"] = []byte(description + body + "\n== Changelog ==\n" + shape.tail)
	}
	return inputs
}

func TestParseReadmeIsLinear(t *testing.T) {
	const (
		size  = 8 << 10
		scale = 16
		limit = scale * 5 // quadratic behavior takes scale*scale times as long
	)
	parseTime := func(input []byte) time.Duration {
		fastest := time.Duration(1<<63 - 1)
		for range 3 {
			start := time.Now()
			ParseReadme(input).Markdown()
			fastest = min(fastest, time.Since(start))
		}
		return fastest
	}
	large := hostileReadmes(size * scale)
	for name, input := range hostileReadmes(size) {
		t.Run(name, func(t *testing.T) {
			// Times below 50 microseconds are mostly noise.
			before, after := max(parseTime(input), 50*time.Microsecond), parseTime(large[name])
			// Scheduling delays on a busy machine are in the tens of milliseconds.
			if after > limit*before && after > 100*time.Millisecond {
				t.Errorf("%d times the input takes %d times as long: %s and %s", scale, after/before, before, after)
			}
		})
	}
}

func FuzzParseReadme(f *testing.F) {
	f.Add([]byte(sampleReadme))
	for _, input := range hostileReadmes(64) {
		f.Add(input)
	}
	f.Add([]byte("=== A\n\n1. a\n   * b\n\n        code\n\n`x\ny`\n<pre>\n&lt;</pre>\n| a |\n|---|\n"))
	f.Add([]byte("\xff\xfe=\x00=\x00 \x00\x96"))

	f.Fuzz(func(t *testing.T, input []byte) {
		r := ParseReadme(input)
		md := r.Markdown()
		if !utf8.Valid(md) || !utf8.ValidString(r.ShortDescription+r.License+strings.Join(r.Tags, "")) {
			t.Error("output is not valid UTF-8")
		}
		if len(md) > 0 && (!strings.HasPrefix(string(md), "## ") || md[len(md)-1] != '\n' || strings.HasSuffix(string(md), "\n\n")) {
			t.Errorf("output is not framed by a heading and a single newline: %q", md)
		}
		if again := r.Markdown(); string(again) != string(md) {
			t.Errorf("second call differs: %q and %q", md, again)
		}
	})
}

func BenchmarkParseReadme(b *testing.B) {
	input := []byte(sampleReadme + strings.Repeat("\n= 1.3 =\n* Fixed **a bug** in `code`, see [the issue](https://example.com)\n* Added <b>something</b>\n", 100))
	b.SetBytes(int64(len(input)))
	b.ReportAllocs()
	for b.Loop() {
		ParseReadme(input).Markdown()
	}
}
