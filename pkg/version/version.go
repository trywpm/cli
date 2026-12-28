package version

import (
	"cmp"
	"errors"
	"fmt"
	"strings"

	"github.com/Masterminds/semver/v3"
)

const (
	maxVersionLength = 64

	// maxDigits is the most digits a number of a version may have.
	// JavaScript rounds larger numbers.
	maxDigits = 15
)

// Normalize converts a WordPress version into strict semver of at most 64
// characters.
//
// It reads the version as PHP version_compare does. The characters ".", "-",
// "_" and "+" separate parts, and so does a change between digits and letters.
// A leading "v" or "V" and surrounding whitespace are dropped.
//
// A version is one or more numbers. Up to three numbers may be followed by
// alpha, a, beta, b, rc or RC and further numbers. Normalize returns an error
// for any other version.
//
// The first three numbers become X.Y.Z, with 0 for a missing one. Further
// numbers become build metadata. The word becomes alpha, beta or rc.
//
//	1.2        1.2.0
//	4.6.5.2    4.6.5+2
//	1.2b3      1.2.0-beta.3
//
// Compare orders two results as version_compare orders the versions they come
// from. Two results are equal if and only if version_compare holds the versions
// equal. Normalize returns a result unchanged.
func Normalize(version string) (string, error) {
	trimmed := strings.TrimSpace(version)
	for trimmed != "" && trimmed[0]|0x20 == 'v' {
		trimmed = trimmed[1:]
	}

	var result buffer
	if err := result.writeVersion(trimmed); err != nil {
		return "", &normalizeError{version, err}
	}
	if string(result.text()) == trimmed {
		return trimmed, nil
	}
	return string(result.text()), nil
}

// normalizeError reports a version that Normalize rejects.
type normalizeError struct {
	version string
	reason  error
}

func (e *normalizeError) Error() string {
	return fmt.Sprintf("cannot normalize %q to semver: %v", e.version, e.reason)
}

func (e *normalizeError) Unwrap() error {
	return e.reason
}

var (
	errNoNumber     = errors.New("it does not start with a number")
	errEmptyPart    = errors.New("it has an empty part")
	errUnknownWord  = errors.New("it has a word that is not alpha, a, beta, b, rc or RC")
	errSecondWord   = errors.New("it has a word after the pre-release")
	errManyNumbers  = errors.New("a version with more than three numbers cannot be a pre-release")
	errLongNumber   = fmt.Errorf("it has a number of more than %d digits", maxDigits)
	errLongResult   = fmt.Errorf("its result is longer than %d characters", maxVersionLength)
	errOtherLetters = errors.New("it has a character that is no letter, digit or separator")
)

// buffer holds a result while it is written. bytes[0] is a separator that is not
// part of the result.
type buffer struct {
	bytes  [1 + maxVersionLength]byte
	length int
	isFull bool
}

func (b *buffer) write(separator byte, part string) {
	if b.length+1+len(part) > len(b.bytes) {
		b.isFull = true
		return
	}
	b.bytes[b.length] = separator
	b.length += 1 + copy(b.bytes[b.length+1:], part)
}

func (b *buffer) text() []byte {
	return b.bytes[1:b.length]
}

// writeVersion writes version as semver. It returns an error for a version that
// Normalize rejects.
func (b *buffer) writeVersion(version string) error {
	const coreNumbers = 3
	numbers := 0
	isPrerelease := false
	for version != "" {
		var part string
		var err error
		if part, version, err = cutPart(version); err != nil {
			return err
		}
		switch {
		case !isDigit(part[0]):
			word := prereleaseWord(part)
			switch {
			case numbers == 0:
				return errNoNumber
			case isPrerelease:
				return errSecondWord
			case word == "":
				return errUnknownWord
			case numbers > coreNumbers:
				return errManyNumbers
			}
			for ; numbers < coreNumbers; numbers++ {
				b.write('.', "0")
			}
			b.write('-', word)
			isPrerelease = true
		case len(part) > maxDigits:
			return errLongNumber
		case isPrerelease:
			b.write('.', part)
		default:
			separator := byte('.')
			if numbers == coreNumbers {
				separator = '+'
			}
			b.write(separator, part)
			numbers++
		}
	}
	if numbers == 0 {
		return errNoNumber
	}
	for ; numbers < coreNumbers; numbers++ {
		b.write('.', "0")
	}
	if b.isFull {
		return errLongResult
	}
	return nil
}

// cutPart returns the first part of version and what follows it. A part is a run
// of digits, returned without leading zeros, or a run of letters. One separator
// after the part is dropped. cutPart returns an error if version starts with
// another character or ends in a separator. version must not be empty.
func cutPart(version string) (part, rest string, err error) {
	first := version[0]
	if !isDigit(first) && !isLetter(first) {
		if isSeparator(first) {
			return "", "", errEmptyPart
		}
		return "", "", errOtherLetters
	}
	isOfPart := isLetter
	if isDigit(first) {
		isOfPart = isDigit
	}
	end := 1
	for end < len(version) && isOfPart(version[end]) {
		end++
	}
	part, rest = version[:end], version[end:]
	if rest != "" && isSeparator(rest[0]) {
		if rest = rest[1:]; rest == "" {
			return "", "", errEmptyPart
		}
	}
	if isDigit(first) {
		// The last digit stays.
		part = part[len(part)-1-len(strings.TrimLeft(part[:len(part)-1], "0")):]
	}
	return part, rest, nil
}

// prereleaseWord returns the semver spelling of a pre-release word, or "" for
// any other word. The match is case-sensitive.
func prereleaseWord(word string) string {
	switch word {
	case "alpha", "a":
		return "alpha"
	case "beta", "b":
		return "beta"
	case "rc", "RC":
		return "rc"
	}
	return ""
}

// Compare returns -1, 0 or 1 if a is before, equal to or after b.
//
// It orders by semver precedence. Versions of the same precedence are ordered by
// their build metadata, identifier by identifier. Numbers compare by value and
// come before words. Words compare in ASCII order. Fewer identifiers come before
// more. Of two numbers of the same value, the one with fewer leading zeros comes
// first.
//
//	4.6.5-rc.1 < 4.6.5 < 4.6.5+1 < 4.6.5+2 < 4.6.5+2.1 < 4.6.5+10 < 4.6.6
//
// The result is 0 for identical versions only. Compare does not allocate.
func Compare(a, b *semver.Version) int {
	if c := cmp.Compare(a.Major(), b.Major()); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Minor(), b.Minor()); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Patch(), b.Patch()); c != 0 {
		return c
	}
	if c := comparePrereleases(a.Prerelease(), b.Prerelease()); c != 0 {
		return c
	}
	return compareIdentifierLists(a.Metadata(), b.Metadata())
}

// comparePrereleases compares two pre-release strings. An empty one comes last.
func comparePrereleases(a, b string) int {
	switch {
	case a == b:
		return 0
	case a == "":
		return 1
	case b == "":
		return -1
	}
	return compareIdentifierLists(a, b)
}

// compareIdentifierLists compares two lists of identifiers that are separated by
// dots.
func compareIdentifierLists(a, b string) int {
	for a != "" && b != "" {
		var x, y string
		x, a, _ = strings.Cut(a, ".")
		y, b, _ = strings.Cut(b, ".")
		if c := compareIdentifiers(x, y); c != 0 {
			return c
		}
	}
	// At most one of a and b has identifiers left.
	return cmp.Compare(len(a), len(b))
}

func compareIdentifiers(x, y string) int {
	if x == y {
		return 0
	}
	switch isNumberX, isNumberY := isNumber(x), isNumber(y); {
	case isNumberX && isNumberY:
		// Without leading zeros the longer number is the larger one.
		valueX, valueY := strings.TrimLeft(x, "0"), strings.TrimLeft(y, "0")
		if c := cmp.Compare(len(valueX), len(valueY)); c != 0 {
			return c
		}
		if c := cmp.Compare(valueX, valueY); c != 0 {
			return c
		}
		return cmp.Compare(len(x), len(y))
	case isNumberX:
		return -1
	case isNumberY:
		return 1
	}
	return cmp.Compare(x, y)
}

func isNumber(s string) bool {
	for i := range len(s) {
		if !isDigit(s[i]) {
			return false
		}
	}
	return true
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func isLetter(c byte) bool {
	return c|0x20 >= 'a' && c|0x20 <= 'z'
}

func isSeparator(c byte) bool {
	return c == '.' || c == '-' || c == '_' || c == '+'
}
