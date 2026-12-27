package validator

import (
	"strings"
	"testing"
)

func TestIsValidPackageName(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"too short", "ab", true},
		{"too long", strings.Repeat("a", 165), true},
		{"valid name", "my-plugin", false},
		{"uppercase rejected", "My-Plugin", true},
		{"underscore rejected", "my_plugin", true},
		{"leading hyphen rejected", "-plugin", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := IsValidPackageName(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("IsValidPackageName(%q) error = %v, wantErr %v", tc.input, err, tc.wantErr)
			}
		})
	}
}

func TestIsValidDistTag(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"too long", strings.Repeat("a", 65), true},
		{"too short", "ab", true},
		{"plain tag", "latest", false},
		{"hyphenated tag", "next-major", false},
		{"uppercase rejected", "Latest", true},
		{"resembles range two digits", "12", true},
		{"resembles range bare number", "100", true},
		{"resembles range hyphen version", "1-0-0", true},
		{"resembles range v prefix", "v10", true},
		{"too short wildcard", "1x", true},
		{"exact version", "1.2.3", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := IsValidDistTag(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("IsValidDistTag(%q) error = %v, wantErr %v", tc.input, err, tc.wantErr)
			}
		})
	}
}

func TestIsValidVersionWhitespace(t *testing.T) {
	if err := IsValidVersion(" 1.0.0"); err == nil {
		t.Fatal("expected error for leading whitespace")
	}
	if err := IsValidVersion("1.0.0 "); err == nil {
		t.Fatal("expected error for trailing whitespace")
	}
	if err := IsValidVersion("1.0.0"); err != nil {
		t.Fatalf("unexpected error for valid version: %v", err)
	}
}

func TestIsValidVersion(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"v prefix", "v1.2.3", true},
		{"uppercase V prefix", "V1.2.3", true},
		{"v in pre-release", "1.2.3-v2", false},
		{"pre-release ending in tarball extension", "1.2.3-a.tar.zst", true},
		{"build ending in tarball extension", "1.2.3+a.tar.zst", true},
		{"tar.zst without a leading dot", "1.2.3-tar.zst", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := IsValidVersion(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("IsValidVersion(%q) error = %v, wantErr %v", tc.input, err, tc.wantErr)
			}
		})
	}
}

func TestIsValidConstraint(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"empty", "", true},
		{"v prefix", "v1.0.0", false},
		{"v prefix in range", ">=v6.0 <v7.0", false},
		{"uppercase V prefix", ">=V6.0", true},
		{"range", ">=1.0.0 <2.0.0", false},
		{"leading whitespace", " >=1.0.0", true},
		{"too long", strings.Repeat("1.0.0 ||", 12), true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := IsValidConstraint(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("IsValidConstraint(%q) error = %v, wantErr %v", tc.input, err, tc.wantErr)
			}
		})
	}
}

func TestErrorListCount(t *testing.T) {
	var errs ErrorList
	errs.AddMsg("name", "is bad")
	if got := errs.Error(); !strings.Contains(got, "(1 error):") {
		t.Errorf("one error: got %q", got)
	}

	errs.AddMsg("version", "is bad")
	if got := errs.Error(); !strings.Contains(got, "(2 errors):") {
		t.Errorf("two errors: got %q", got)
	}
}

func TestValidateDependencyMessages(t *testing.T) {
	tests := []struct{ name, version, want string }{
		{"akismet", "v", `dependencies[akismet]: version "v" must be a semantic version (X.Y.Z) without a 'v' prefix`},
		{"akismet", "v1.2.3", `dependencies[akismet]: version "v1.2.3" must be a semantic version (X.Y.Z) without a 'v' prefix`},
		{"akismet", "1.0", `dependencies[akismet]: version "1.0" must be a valid semantic version (X.Y.Z)`},
		{"akismet", "", `dependencies[akismet]: version "" cannot be empty`},
		{"ab", "1.0.0", `dependencies[ab]: package name must be at least 3 characters`},
	}

	for _, tc := range tests {
		t.Run(tc.name+"@"+tc.version, func(t *testing.T) {
			err := ValidateDependency("dependencies", tc.name, tc.version)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
		})
	}
}

func TestValidateDependencies(t *testing.T) {
	if err := ValidateDependencies(map[string]string{"akismet": "1.2.3"}, "dependencies"); err != nil {
		t.Fatalf("expected exact semver dependency to be valid, got %v", err)
	}
	if err := ValidateDependencies(map[string]string{"akismet": "*"}, "dependencies"); err == nil {
		t.Fatal("expected wildcard dependency version to be rejected")
	}
	if err := ValidateDependencies(map[string]string{"akismet": ">=1.0.0"}, "dependencies"); err == nil {
		t.Fatal("expected range dependency version to be rejected")
	}
}

// withRune is a helper to create test strings containing specific runes.
func withRune(cp rune) string {
	return "a" + string(cp) + "b"
}

func TestIsSafeString(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"plain ascii", "hello world", false},
		{"tab and newline allowed", "a\tb\nc", false},
		{"zwj allowed", withRune(0x200D), false},              // ZWJ
		{"zwnj allowed", withRune(0x200C), false},             // ZWNJ
		{"zero width space rejected", withRune(0x200B), true}, // Cf format char
		{"soft hyphen rejected", withRune(0x00AD), true},      // Cf format char
		{"line separator rejected", withRune(0x2028), true},
		{"replacement char rejected", withRune(0xFFFD), true},
		{"hangul filler rejected", withRune(0x3164), true},
		{"null byte rejected", "a\x00b", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := IsSafeString(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("IsSafeString(%q) error = %v, wantErr %v", tc.input, err, tc.wantErr)
			}
		})
	}
}

func TestIsValidHomepage(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"valid", "https://example.com/plugin", false},
		{"unicode path", "https://example.com/プラグイン", false},
		{"other scheme", "ftp://example.com/plugin", true},
		{"bidi override", "https://example.com/" + withRune(0x202E), true},
		{"zero width space", "https://example.com/" + withRune(0x200B), true},
		{"zero width joiner", "https://example.com/" + withRune(0x200D), true},
		{"hangul filler", "https://example.com/" + withRune(0x3164), true},
		{"c1 control", "https://example.com/" + withRune(0x85), true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := IsValidHomepage(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("IsValidHomepage(%q) error = %v, wantErr %v", tc.input, err, tc.wantErr)
			}
		})
	}
}

func TestIsValidAuthor(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"valid", "Jane Doe", false},
		{"too short", "a", true},
		{"too long", strings.Repeat("a", 165), true},
		{"max length ok", strings.Repeat("a", 164), false},
		{"unsafe char", "Jane" + string(rune(0x2028)) + "Doe", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := IsValidAuthor(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("IsValidAuthor(%q) error = %v, wantErr %v", tc.input, err, tc.wantErr)
			}
		})
	}
}

func TestValidateDependencyIntegrity(t *testing.T) {
	t.Run("self dependency in deps", func(t *testing.T) {
		err := ValidateDependencyIntegrity("my-pkg", map[string]string{"my-pkg": "1.0.0"}, nil)
		if err == nil || !strings.Contains(err.Error(), "depend on itself") {
			t.Fatalf("expected self-dependency error, got %v", err)
		}
	})

	t.Run("self dependency in devDeps", func(t *testing.T) {
		err := ValidateDependencyIntegrity("my-pkg", nil, map[string]string{"my-pkg": "1.0.0"})
		if err == nil || !strings.Contains(err.Error(), "depend on itself") {
			t.Fatalf("expected self-dependency error, got %v", err)
		}
	})

	t.Run("listed in both", func(t *testing.T) {
		err := ValidateDependencyIntegrity(
			"my-pkg",
			map[string]string{"shared-dep": "1.0.0"},
			map[string]string{"shared-dep": "1.0.0"},
		)
		if err == nil || !strings.Contains(err.Error(), "both dependencies and devDependencies") {
			t.Fatalf("expected both-lists error, got %v", err)
		}
	})

	t.Run("no conflict", func(t *testing.T) {
		err := ValidateDependencyIntegrity(
			"my-pkg",
			map[string]string{"dep-a": "1.0.0"},
			map[string]string{"dep-b": "2.0.0"},
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
