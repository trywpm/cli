package version

import (
	"cmp"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Masterminds/semver/v3"
)

func TestNormalize(t *testing.T) {
	for _, tt := range []struct{ name, in, want string }{
		{"three numbers", "1.2.3", "1.2.3"},
		{"two numbers", "1.2", "1.2.0"},
		{"one number", "1", "1.0.0"},
		{"zero", "0", "0.0.0"},
		{"leading zeros", "01.002.0003", "1.2.3"},
		{"zeros only", "00.00.00", "0.0.0"},
		{"many leading zeros", "v" + strings.Repeat("0", 60) + "1.2.3", "1.2.3"},
		{"largest number", "999999999999999.999999999999999.999999999999999", "999999999999999.999999999999999.999999999999999"},
		{"a date", "2024.01.15", "2024.1.15"},
		{"spaces", "  1.2.3  ", "1.2.3"},
		{"tabs and line ends", "\t\n1.2.3\r\n", "1.2.3"},
		{"v", "v1.2.3", "1.2.3"},
		{"V", "V1.2", "1.2.0"},
		{"several v", "vV1.2.3", "1.2.3"},
		{"v after spaces", "  v1  ", "1.0.0"},
		{"four numbers", "4.6.5.2", "4.6.5+2"},
		{"fourth is zero", "1.0.0.0", "1.0.0+0"},
		{"five numbers", "1.4.7.4.1", "1.4.7+4.1"},
		{"many numbers", "1.2.3.4.5.6.7.8.9", "1.2.3+4.5.6.7.8.9"},
		{"leading zeros in further numbers", "1.0.0.01.000", "1.0.0+1.0"},
		{"hyphen", "5.2.0-1", "5.2.0+1"},
		{"hyphens only", "2005-05-12-2000", "2005.5.12+2000"},
		{"underscore", "1_2_3_4", "1.2.3+4"},
		{"plus", "1.2+3", "1.2.3"},
		{"mixed", "1-2_3+4.5", "1.2.3+4.5"},
		{"beta", "1.2.3-beta", "1.2.3-beta"},
		{"beta with a number", "1.2.3-beta.1", "1.2.3-beta.1"},
		{"b", "1.0b2", "1.0.0-beta.2"},
		{"alpha", "1.2alpha", "1.2.0-alpha"},
		{"a", "3.0a", "3.0.0-alpha"},
		{"rc", "2.1rc1", "2.1.0-rc.1"},
		{"RC", "2.1RC1", "2.1.0-rc.1"},
		{"numbers compare as numbers", "4.0.0-rc10", "4.0.0-rc.10"},
		{"one number and a word", "1beta", "1.0.0-beta"},
		{"word after a separator", "1.2_beta+1", "1.2.0-beta.1"},
		{"several numbers", "1.2.3-beta.1.2", "1.2.3-beta.1.2"},
		{"word after a dot", "1.2.3.alpha.1", "1.2.3-alpha.1"},
		{"hyphen before the number", "1.2.3-rc-1", "1.2.3-rc.1"},
		{"leading zeros in a pre-release", "1.0.0beta007", "1.0.0-beta.7"},
		{"zero in a pre-release", "1.0.0-beta.00", "1.0.0-beta.0"},
		{"v and a pre-release", "v1.2.3-rc.1", "1.2.3-rc.1"},
		{"result with further numbers", "4.6.5+2", "4.6.5+2"},
		{"result with a pre-release", "2.1.0-rc.1", "2.1.0-rc.1"},
		{"64 characters", "1.2.3." + strings.Repeat("1.", 28) + "12", "1.2.3+" + strings.Repeat("1.", 28) + "12"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Normalize(tt.in)
			if err != nil || got != tt.want {
				t.Errorf("Normalize(%q) = %q, %v, want %q", tt.in, got, err, tt.want)
			}
		})
	}
}

func TestNormalizeRejects(t *testing.T) {
	for name, in := range map[string]string{
		"empty":                        "",
		"spaces":                       "   ",
		"v":                            "v",
		"several v":                    "vvv",
		"no number":                    "beta",
		"v and a word":                 "vbeta",
		"trunk":                        "trunk",
		"word first":                   "release-1.0",
		"dev":                          "1.2-dev",
		"patch level":                  "1.2pl1",
		"p":                            "1.2.3p1",
		"capital Beta":                 "1.4-Beta",
		"capital Alpha":                "1.4Alpha1",
		"Rc":                           "1.0-Rc1",
		"post":                         "1.4.3-post",
		"other word":                   "5.8.1-debug",
		"a word that starts like beta": "1.0-build",
		"wildcard":                     "1.2.x",
		"word after the pre-release":   "1.0.0-beta-3b",
		"two words":                    "1.0-beta-rc",
		"two words without a number":   "1.0alpha.beta",
		"pre-release after four":       "1.2.3.4-rc",
		"word glued to a fourth":       "1.2.3.4beta",
		"consecutive dots":             "1..0",
		"dot and hyphen":               "1.2.-3",
		"leading dot":                  ".5",
		"trailing dot":                 "1.2.",
		"trailing hyphen":              "1.2.3-",
		"trailing plus":                "1.2.3+",
		"space inside":                 "1.4 Beta",
		"space before a number":        "1.2. 3",
		"comma":                        "1,2,3",
		"tilde":                        "1.0~rc1",
		"parenthesis":                  "1.2.3 (beta)",
		"slash":                        "1.2/3",
		"NUL":                          "1.2.3\x00",
		"invalid UTF-8":                "1.2.3\xff",
		"other digits":                 "١.٢.٣",
		"other letters":                "1.2.3-α",
		"zero-width space":             "1.2.3\u200b",
		"sixteen digits":               "1.2.1000000000000000",
		"sixteen digits further on":    "1.2.3.1000000000000000",
		"sixteen digits in a release":  "1.2.3-rc.1000000000000000",
		"65 characters":                "1.2.3." + strings.Repeat("1.", 28) + "123",
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := Normalize(in); err == nil {
				t.Errorf("Normalize(%q) = %q, want an error", in, got)
			}
		})
	}
}

func TestNormalizeTellsWhy(t *testing.T) {
	for in, want := range map[string]error{
		"":                     errNoNumber,
		"beta":                 errNoNumber,
		"1..2":                 errEmptyPart,
		".5":                   errEmptyPart,
		"1.2.":                 errEmptyPart,
		"1.2-dev":              errUnknownWord,
		"1.4-Beta":             errUnknownWord,
		"1.0-beta-rc":          errSecondWord,
		"1.2.3.4-rc":           errManyNumbers,
		"1.2.1000000000000000": errLongNumber,
		"1." + longNumbers:     errLongResult,
		"1.4 beta":             errOtherLetters,
		"1.2.3\xff":            errOtherLetters,
	} {
		_, err := Normalize(in)
		if !errors.Is(err, want) {
			t.Errorf("Normalize(%q): got error %v, want %v", in, err, want)
		}
		if message := "cannot normalize " + strconv.Quote(in) + " to semver: " + want.Error(); err == nil || err.Error() != message {
			t.Errorf("Normalize(%q): got error %v, want %s", in, err, message)
		}
	}
}

var longNumbers = strings.Repeat("1.", 40) + "1"

// TestPHPVersionCompare checks phpVersionCompare against answers of PHP.
func TestPHPVersionCompare(t *testing.T) {
	data, err := os.ReadFile("testdata/version_compare.txt")
	if err != nil {
		t.Fatal(err)
	}
	pairs := 0
	for line := range strings.Lines(string(data)) {
		if strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(fields) != 3 {
			t.Fatalf("malformed line %q", line)
		}
		want, err := strconv.Atoi(fields[2])
		if err != nil {
			t.Fatal(err)
		}
		if got := phpVersionCompare(fields[0], fields[1]); got != want {
			t.Errorf("phpVersionCompare(%q, %q) = %d, PHP says %d", fields[0], fields[1], got, want)
		}
		pairs++
	}
	if pairs < 1000 {
		t.Errorf("only %d pairs", pairs)
	}
}

// phpVersionCompare returns what version_compare of PHP returns.
func phpVersionCompare(version1, version2 string) int {
	if version1 == "" || version2 == "" {
		return cmp.Compare(len(version1), 0) - cmp.Compare(len(version2), 0)
	}
	if version1[0] != '#' {
		version1 = phpCanonicalize(version1)
	}
	if version2[0] != '#' {
		version2 = phpCanonicalize(version2)
	}

	rest1, rest2 := version1, version2
	more1, more2 := true, true
	for rest1 != "" && more1 && rest2 != "" && more2 {
		var part1, part2, after1, after2 string
		part1, after1, more1 = strings.Cut(rest1, ".")
		part2, after2, more2 = strings.Cut(rest2, ".")
		if c := phpCompareParts(part1, part2); c != 0 {
			return c
		}
		if more1 {
			rest1 = after1
		}
		if more2 {
			rest2 = after2
		}
	}

	switch {
	case more1:
		return phpCompareRest(rest1, "#N#", 1)
	case more2:
		return phpCompareRest("#N#", rest2, -1)
	}
	return 0
}

// phpCompareRest compares the parts that only one version has with "#N#", which
// stands in for the other. It returns number if those parts start with a digit.
func phpCompareRest(rest1, rest2 string, number int) int {
	if startsWithDigit(rest1) || startsWithDigit(rest2) {
		return number
	}
	return phpVersionCompare(rest1, rest2)
}

// phpCompareParts compares two parts. Numbers compare by value. Other parts
// compare by rank, and a number has the rank of "#".
func phpCompareParts(part1, part2 string) int {
	switch number1, number2 := startsWithDigit(part1), startsWithDigit(part2); {
	case number1 && number2:
		return cmp.Compare(phpInteger(part1), phpInteger(part2))
	case number1:
		return cmp.Compare(phpForm("#N#"), phpForm(part2))
	case number2:
		return cmp.Compare(phpForm(part1), phpForm("#N#"))
	}
	return cmp.Compare(phpForm(part1), phpForm(part2))
}

// phpCanonicalize returns version with a dot between its parts. version must not
// be empty.
func phpCanonicalize(version string) string {
	isOther := func(c byte) bool { return !isDigit(c) && c != '.' }

	canonical := []byte{version[0]}
	for i := 1; i < len(version); i++ {
		last, c := version[i-1], version[i]
		isSeparator := c == '-' || c == '_' || c == '+'
		isBoundary := !isSeparator && (isOther(last) && isDigit(c) || isDigit(last) && isOther(c))
		isKept := isBoundary || !isSeparator && (isDigit(c) || isLetter(c))
		if (isBoundary || !isKept) && canonical[len(canonical)-1] != '.' {
			canonical = append(canonical, '.')
		}
		if isKept {
			canonical = append(canonical, c)
		}
	}
	return string(canonical)
}

// phpForm returns the rank of a part that is not a number, or -1. A part has the
// rank of the first name that it starts with.
func phpForm(part string) int {
	for _, form := range []struct {
		name string
		rank int
	}{{"dev", 0}, {"alpha", 1}, {"a", 1}, {"beta", 2}, {"b", 2}, {"RC", 3}, {"rc", 3}, {"#", 4}, {"pl", 5}, {"p", 5}} {
		if strings.HasPrefix(part, form.name) {
			return form.rank
		}
	}
	return -1
}

// phpInteger returns the number that part starts with. A number that does not
// fit in 64 bits becomes the largest that does.
func phpInteger(part string) int64 {
	const largest = 1<<63 - 1
	var n int64
	for i := 0; i < len(part) && isDigit(part[i]); i++ {
		digit := int64(part[i] - '0')
		if n > (largest-digit)/10 {
			return largest
		}
		n = n*10 + digit
	}
	return n
}

func startsWithDigit(s string) bool {
	return s != "" && isDigit(s[0])
}

// padded returns version without a leading "v" and surrounding whitespace, and
// with 0 for each missing one of its first three numbers. PHP orders 1.0 before
// 1.0.0. Normalize makes them equal.
func padded(version string) string {
	version = strings.TrimLeft(strings.TrimSpace(version), "vV")
	end, numbers := 0, 0
	for end < len(version) && isDigit(version[end]) {
		for end < len(version) && isDigit(version[end]) {
			end++
		}
		numbers++
		if end+1 >= len(version) || !strings.ContainsRune(".-_+", rune(version[end])) || !isDigit(version[end+1]) {
			break
		}
		end++
	}
	return version[:end] + strings.Repeat(".0", max(3-numbers, 0)) + version[end:]
}

type accepted struct {
	raw    string
	result string
	parsed *semver.Version
}

// accept normalizes raw and reports whether Normalize accepts it. It fails the
// test if the result is not strict semver, changes when it is normalized again,
// or is not equal to raw for PHP.
func accept(t *testing.T, raw string) (accepted, bool) {
	t.Helper()
	result, err := Normalize(raw)
	if err != nil {
		return accepted{}, false
	}
	parsed, err := semver.StrictNewVersion(result)
	if err != nil || len(result) > maxVersionLength {
		t.Fatalf("Normalize(%q) = %q, which is not strict semver of at most %d characters: %v", raw, result, maxVersionLength, err)
	}
	if again, err := Normalize(result); err != nil || again != result {
		t.Errorf("Normalize(%q) = %q, but Normalize of that is %q, %v", raw, result, again, err)
	}
	if c := phpVersionCompare(padded(raw), result); c != 0 {
		t.Errorf("Normalize(%q) = %q, which WordPress does not hold equal to it: %d", raw, result, c)
	}
	return accepted{raw, result, parsed}, true
}

// checkWordPressOrder fails the test if Compare orders the results of a and b
// differently than PHP orders the versions, or if the results are equal and the
// versions are not.
func checkWordPressOrder(t *testing.T, a, b accepted) {
	t.Helper()
	want := phpVersionCompare(padded(a.raw), padded(b.raw))
	if got := Compare(a.parsed, b.parsed); got != want {
		t.Errorf("%q and %q compare as %d in WordPress, but their results %s and %s as %d", a.raw, b.raw, want, a.result, b.result, got)
	}
	if (a.result == b.result) != (want == 0) {
		t.Errorf("%q and %q compare as %d in WordPress, but their results are %s and %s", a.raw, b.raw, want, a.result, b.result)
	}
}

// wordPressVersions returns every version of one to five numbers out of 0, 1 and
// 10, and every pre-release of up to three of them.
func wordPressVersions() []string {
	numbers := []string{"0", "1", "10"}
	const mostNumbers = 5
	releases := make([][]string, 0, 363) // 3 + 9 + 27 + 81 + 243
	level := [][]string{nil}
	for range mostNumbers {
		next := make([][]string, 0, len(level)*len(numbers))
		for _, prefix := range level {
			for _, number := range numbers {
				next = append(next, append(slices.Clone(prefix), number))
			}
		}
		releases = append(releases, next...)
		level = next
	}

	// All notations mean the same version.
	notations := []func(numbers []string, word string, tail []string) string{
		func(numbers []string, word string, tail []string) string {
			version := strings.Join(numbers, ".")
			if word != "" {
				version += "-" + strings.Join(append([]string{word}, tail...), ".")
			}
			return version
		},
		func(numbers []string, word string, tail []string) string {
			return strings.Join(numbers, ".") + word + strings.Join(tail, ".")
		},
		func(numbers []string, word string, tail []string) string {
			version := "v0" + strings.Join(numbers, "_00")
			if word != "" {
				version += "+" + word
			}
			if len(tail) > 0 {
				version += "-0" + strings.Join(tail, "-0")
			}
			return version
		},
	}
	versions := make([]string, 0, 1533)
	add := func(numbers []string, word string, tail []string) {
		versions = append(versions, notations[len(versions)%len(notations)](numbers, word, tail))
	}
	for _, release := range releases {
		add(release, "", nil)
		if len(release) > 3 {
			continue
		}
		for _, word := range []string{"alpha", "a", "beta", "b", "rc", "RC"} {
			for _, tail := range [][]string{nil, {"0"}, {"1"}, {"10"}, {"1", "0"}} {
				add(release, word, tail)
			}
		}
	}
	return versions
}

// TestNormalizeKeepsWordPressOrder checks every pair of wordPressVersions.
func TestNormalizeKeepsWordPressOrder(t *testing.T) {
	raws := wordPressVersions()
	versions := make([]accepted, 0, len(raws))
	for _, raw := range raws {
		version, ok := accept(t, raw)
		if !ok {
			t.Fatalf("Normalize does not accept %q", raw)
		}
		version.raw = padded(raw)
		versions = append(versions, version)
	}
	for _, a := range versions {
		for _, b := range versions {
			checkWordPressOrder(t, a, b)
		}
		if t.Failed() {
			break
		}
	}
}

// FuzzNormalize looks for two versions that fail accept or checkWordPressOrder.
func FuzzNormalize(f *testing.F) {
	f.Add("4.6.5.2", "4.6.5")
	f.Add("v1.0b2", "1.0.0-beta.10")
	f.Add("1.2-RC1", "1_2+rc-01")
	f.Add("2005-05-12-2000", "1.2.3.4.5")
	f.Add("1.2.3-rc.1", "1.2.3.0")
	f.Add("1..2", "1.2pl1")
	f.Fuzz(func(t *testing.T, rawA, rawB string) {
		a, okA := accept(t, rawA)
		b, okB := accept(t, rawB)
		if okA && okB {
			checkWordPressOrder(t, a, b)
		}
	})
}

func TestCompare(t *testing.T) {
	// Every version is older than the next one.
	ordered := []string{
		"4.6.5-0",
		"4.6.5-2",
		"4.6.5-99999999999999999999",
		"4.6.5-100000000000000000000",
		"4.6.5-0a",
		"4.6.5-alpha",
		"4.6.5-beta.2",
		"4.6.5-beta.10",
		"4.6.5-rc.1",
		"4.6.5-rc.1+1",
		"4.6.5",
		"4.6.5+0",
		"4.6.5+1",
		"4.6.5+1.0",
		"4.6.5+1.5",
		"4.6.5+01", // equal to 1 in value, with one more zero
		"4.6.5+01.0",
		"4.6.5+001",
		"4.6.5+2",
		"4.6.5+2.1",
		"4.6.5+10",
		"4.6.5+99999999999999999999999",
		"4.6.5+99999999999999999999999.1",
		"4.6.5+1a", // a word
		"4.6.5+A",
		"4.6.5+a",
		"4.6.5+a.1",
		"4.6.5+b",
		"4.6.6-beta.1",
		"4.6.6-beta.1+5",
		"4.6.6",
		"4.6.6+1",
		"4.7.0",
		"5.0.0",
		"10.0.0",
	}
	versions := make([]*semver.Version, len(ordered))
	for i, s := range ordered {
		versions[i] = mustParse(t, s)
	}
	for i, a := range versions {
		for j, b := range versions {
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := Compare(a, b); got != want {
				t.Errorf("Compare(%s, %s) = %d, want %d", a, b, got, want)
			}
		}
	}
}

func mustParse(t *testing.T, version string) *semver.Version {
	t.Helper()
	v, err := semver.StrictNewVersion(version)
	if err != nil {
		t.Fatalf("%s: %v", version, err)
	}
	return v
}

// otherLibraryOrder returns the versions of testdata/semver_order.txt, which are
// in ascending order.
func otherLibraryOrder(t *testing.T) []*semver.Version {
	t.Helper()
	data, err := os.ReadFile("testdata/semver_order.txt")
	if err != nil {
		t.Fatal(err)
	}
	versions := make([]*semver.Version, 0, 1700)
	for line := range strings.Lines(string(data)) {
		if !strings.HasPrefix(line, "#") {
			versions = append(versions, mustParse(t, strings.TrimSuffix(line, "\n")))
		}
	}
	if len(versions) < 1000 {
		t.Fatalf("only %d versions", len(versions))
	}
	return versions
}

func TestCompareMatchesOtherLibraries(t *testing.T) {
	versions := otherLibraryOrder(t)
	for i, a := range versions {
		for j, b := range versions {
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := Compare(a, b); got != want {
				t.Fatalf("Compare(%s, %s) = %d, want %d", a.Original(), b.Original(), got, want)
			}
		}
	}
}

// TestCompareOnlyOrdersWhatSemverLeavesEqual checks that Compare agrees with
// semver for versions of different precedence, and that it returns 0 for
// identical versions only.
func TestCompareOnlyOrdersWhatSemverLeavesEqual(t *testing.T) {
	versions := otherLibraryOrder(t)
	ties := 0
	for _, a := range versions {
		for _, b := range versions {
			got, plain := Compare(a, b), a.Compare(b)
			switch {
			case plain != 0 && got != plain:
				t.Fatalf("Compare(%s, %s) = %d, semver says %d", a.Original(), b.Original(), got, plain)
			case (got == 0) != (a.Original() == b.Original()):
				t.Fatalf("Compare(%s, %s) = %d", a.Original(), b.Original(), got)
			case got != -Compare(b, a):
				t.Fatalf("Compare(%s, %s) = %d, but the other way round it is %d", a.Original(), b.Original(), got, Compare(b, a))
			case plain == 0 && got != 0:
				ties++
			}
		}
	}
	if ties == 0 {
		t.Error("semver leaves no two of the versions equal, so the test shows nothing")
	}
}

// FuzzCompare looks for versions for which Compare is not a total order or
// disagrees with semver.
func FuzzCompare(f *testing.F) {
	f.Add("1.0.0+2", "1.0.0", "1.0.0+10")
	f.Add("1.2.3-rc.1+4.5", "1.2.3-rc.1", "1.2.3+01")
	f.Add("1.0.0+a.1", "1.0.0+1.a", "1.0.0+a-b")
	f.Fuzz(func(t *testing.T, x, y, z string) {
		a, errA := semver.StrictNewVersion(x)
		b, errB := semver.StrictNewVersion(y)
		c, errC := semver.StrictNewVersion(z)
		if errA != nil || errB != nil || errC != nil {
			t.Skip()
		}
		ab, bc, ac := Compare(a, b), Compare(b, c), Compare(a, c)
		if Compare(a, a) != 0 || ab != -Compare(b, a) {
			t.Errorf("not antisymmetric: %s, %s", x, y)
		}
		if (ab == 0) != (x == y) {
			t.Errorf("Compare(%s, %s) = %d", x, y, ab)
		}
		// The semver package compares numbers of more than 64 bits as words.
		if plain := a.Compare(b); plain != 0 && ab != plain && fitsUint64(a.Prerelease()) && fitsUint64(b.Prerelease()) {
			t.Errorf("Compare(%s, %s) = %d, semver says %d", x, y, ab, plain)
		}
		if ab <= 0 && bc <= 0 && ac > 0 {
			t.Errorf("not transitive: %s <= %s <= %s, but Compare(%[1]s, %[3]s) = %d", x, y, z, ac)
		}
	})
}

// fitsUint64 reports whether every number among the identifiers fits in 64 bits.
func fitsUint64(identifiers string) bool {
	for identifier := range strings.SplitSeq(identifiers, ".") {
		if _, err := strconv.ParseUint(identifier, 10, 64); errors.Is(err, strconv.ErrRange) {
			return false
		}
	}
	return true
}

func TestAllocations(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want float64
	}{
		{"1.2.3", 0},
		{"4.6.5+2", 0},
		{"1.0.0-beta.2", 0},
		{"  v1.2.3 ", 0},
		{"1.2", 1},
		{"4.6.5.2", 1},
		{"v01.02.03.04.05", 1},
		{"1.0b2", 1},
		{"2005-05-12-2000", 1},
		{"1.2-dev", 1},
		{"", 1},
	} {
		if got := testing.AllocsPerRun(100, func() { _, _ = Normalize(tt.in) }); got != tt.want {
			t.Errorf("Normalize(%q) allocates %v times, want %v", tt.in, got, tt.want)
		}
	}
	for _, pair := range [][2]string{
		{"4.6.5", "4.6.6"},
		{"4.6.5+2", "4.6.5+10"},
		{"4.6.5+2.1", "4.6.5"},
		{"4.6.5-beta.2", "4.6.5-beta.10"},
		{"4.6.5-alpha", "4.6.5-rc.1+3"},
	} {
		a, b := mustParse(t, pair[0]), mustParse(t, pair[1])
		if got := testing.AllocsPerRun(100, func() { _ = Compare(a, b) }); got != 0 {
			t.Errorf("Compare(%s, %s) allocates %v times", a, b, got)
		}
	}
}

func BenchmarkNormalize(b *testing.B) {
	for _, bench := range []struct{ name, in string }{
		{"already normal", "1.2.3"},
		{"two numbers", "1.2"},
		{"v and zeros", "v01.02.03"},
		{"four numbers", "4.6.5.2"},
		{"result with a fourth number", "4.6.5+2"},
		{"pre-release", "1.0b2"},
		{"result with a pre-release", "1.0.0-beta.2"},
		{"rejected", "1.2-dev"},
	} {
		b.Run(bench.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, _ = Normalize(bench.in)
			}
		})
	}
}

func BenchmarkCompare(b *testing.B) {
	for _, bench := range []struct{ name, a, b string }{
		{"releases", "4.6.5", "4.6.6"},
		{"same release", "4.6.5", "4.6.5"},
		{"fourth number", "4.6.5+2", "4.6.5+10"},
		{"fourth number and none", "4.6.5+2", "4.6.5"},
		{"pre-releases", "4.6.5-beta.2", "4.6.5-beta.10"},
		{"pre-release and release", "4.6.5-rc.1", "4.6.5"},
	} {
		b.Run(bench.name, func(b *testing.B) {
			x, y := semver.MustParse(bench.a), semver.MustParse(bench.b)
			b.ReportAllocs()
			for b.Loop() {
				_ = Compare(x, y)
			}
		})
	}
}
