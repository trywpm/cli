package parser

import (
	"strings"
	"testing"
	"time"

	"go.wpm.so/cli/pkg/pm/wpmjson/validator"
)

func TestDecodeText(t *testing.T) {
	for _, tt := range []struct{ name, input, want string }{
		{"UTF-8", "Größe – “schön”", "Größe – “schön”"},
		{"UTF-8 with BOM", "\ufeffGröße", "Größe"},
		{"Windows-1252", "Gr\xf6\xdfe \x96 \x93sch\xf6n\x94", "Größe – “schön”"},
		{"one stray byte in UTF-8", "Größe \x96 “sch\xf6n”", "Größe – “schön”"},
		{"replacement character next to a stray byte", "a\ufffd\xf6", "a\ufffdö"},
		{"byte that Windows-1252 does not define", "a\x81b", "a b"},
		{"control characters", "Grö\x00ße\x08\x7f\tund\r\nmehr", "Größe\tund\r\nmehr"},
		{"short value", "Andr\xe9", "André"},
		{"UTF-16 is read as ASCII", "\xff\xfeT\x00h\x00e\x00m\x00e\x00", "Theme"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := decodeText([]byte(tt.input)); got != tt.want {
				t.Errorf("decodeText(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestPlainText(t *testing.T) {
	for _, tt := range []struct{ name, input, want string }{
		{"emphasis", "A *b*, **c**, ***d*** and _e_, __f__", "A b, c, d and e, f"},
		{"no emphasis", "snake_case_name, 2*3*4, 5 * 3 * 2, 3* or *4", "snake_case_name, 2*3*4, 5 * 3 * 2, 3* or *4"},
		{"single markers", "Based on _s, reads *.dcm, $_POST and $_GET, **** a", "Based on _s, reads *.dcm, $_POST and $_GET, **** a"},
		{"one end too many", "*a* b*", "a b*"},
		{"space before the end", "**Sale **now *a *", "Sale now *a *"},
		{"nested", "**A [*b* `c`](https://example.com)** d *e _f_*", "A b c d e f"},
		{"link", "[Docs](https://example.com) [x] (y)", "Docs [x] (y)"},
		{"link without end", "a) [b](c [d]", "a) [b](c [d]"},
		{"parenthesis in the text of no link", "[a)](b", "[a)](b"},
		{"image", "![logo](a.png) Name", "Name"},
		{"code", "Use `<b> *a*` now, `", "Use <b> *a* now, `"},
		{"empty code", "a `` b", "a `` b"},
		{"escape", `\*a\* C:\dir`, `*a* C:\dir`},
		{"escape of punctuation only", `\~ \!a \z \é \ \`, `~ !a \z \é \ \`},
		{"tags", "A <b>b</b><br/> <img src=x> c", "A b c"},
		{"mentioned tags and signs", "Adds <head> if a < b > c", "Adds <head> if a < b > c"},
		{"unfinished tag", "a <b <i>c", "a <b c"},
		{"autolink", "<https://example.com> <me@example.com>", "https://example.com me@example.com"},
		{"entities are decoded once", "a &amp; b &lt;b&gt; &amp;lt;", "a & b <b> &lt;"},
		{"whitespace", " a \t b\u00a0\n c ", "a b c"},
		{"invisible characters", "Fast\u200b cache\x1b plug\u00adin\ufeff\ufffc\u3164\ufffd &#x202e;&#0;", "Fast cache plugin"},
		{"control and bidi entities", "a&#27;[2J&#0;&#127;&#13;&#10;b&#x202e;c&#8232;d", "a[2J bc d"},
		{"emoji joiner", "\U0001f469\u200d\U0001f4bb", "\U0001f469\u200d\U0001f4bb"},
		{"joiners", "\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645", "\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := plainText(tt.input)
			if got != tt.want {
				t.Errorf("plainText(%q) = %q, want %q", tt.input, got, tt.want)
			}
			if err := validator.IsSafeString(got); err != nil {
				t.Errorf("IsSafeString(%q): %v", got, err)
			}
		})
	}
}

func TestPlainTextAllocs(t *testing.T) {
	if n := testing.AllocsPerRun(100, func() { plainText("Adds a contact form to your site (fast, simple).") }); n != 0 {
		t.Errorf("clean text takes %v allocations", n)
	}
}

func TestPlainTextIsLinear(t *testing.T) {
	for _, unit := range []string{"*1 ", " *a", "_a ", "**a ", "[", "[a](", "[a](`\n", "![", "`` ", "<a ", "<!-- ", "\\", "*_a "} {
		t.Run(unit, func(t *testing.T) {
			checkLinear(t, unit, func(s string) { plainText(s) })
			checkLinear(t, unit, func(s string) { plainText(s + ")`>\n") })
		})
	}
}

// checkLinear compares the time f needs for unit repeated to 16 KiB and to eight
// times that size.
func checkLinear(t *testing.T, unit string, f func(string)) {
	t.Helper()
	checkLinearSizes(t, f, strings.Repeat(unit, 16<<10/len(unit)), strings.Repeat(unit, 128<<10/len(unit)))
}

func checkLinearSizes(t *testing.T, f func(string), small, large string) {
	t.Helper()
	measure := func(s string) time.Duration {
		best := time.Hour
		for range 3 {
			start := time.Now()
			f(s)
			best = min(best, time.Since(start))
		}
		return best
	}
	// Quadratic behavior takes about 64 times as long, and far more than 100ms.
	a, b := measure(small), measure(large)
	if b > 24*a && b > 100*time.Millisecond {
		t.Errorf("%d bytes take %s, %d bytes take %s", len(small), a, len(large), b)
	}
}
