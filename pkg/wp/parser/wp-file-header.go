package parser

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

const (
	phpFileExtension = ".php"
	cssFileExtension = ".css"
	maxHeaderBytes   = 8 * 1024
)

type PluginFileHeaders struct {
	Name            string
	Author          string
	Description     string
	License         string
	PluginURI       string
	Version         string
	RequiresPHP     string
	RequiresWP      string
	RequiresPlugins []string
	Tags            []string
}

var pluginFileHeaders = map[string]string{
	"Name":            "Plugin Name",
	"Author":          "Author",
	"Description":     "Description",
	"License":         "License",
	"PluginURI":       "Plugin URI",
	"Version":         "Version",
	"RequiresPHP":     "Requires PHP",
	"RequiresWP":      "Requires at least",
	"RequiresPlugins": "Requires Plugins",
	"Tags":            "Tags",
}

type ThemeFileHeaders struct {
	Name        string
	Author      string
	Description string
	License     string
	ThemeURI    string
	Version     string
	RequiresWP  string
	RequiresPHP string
	Tags        []string
}

var themeFileHeaders = map[string]string{
	"Name":        "Theme Name",
	"Author":      "Author",
	"Description": "Description",
	"License":     "License",
	"ThemeURI":    "Theme URI",
	"Version":     "Version",
	"RequiresWP":  "Requires at least",
	"RequiresPHP": "Requires PHP",
	"Tags":        "Tags",
}

var headerCleanupRe = regexp.MustCompile(`\s*(?:\*\/|\?>).*`)

// platformVersionRe captures the version at the start of a header value.
// Text after it is ignored, so "6.0 or higher" gives 6.0.
var platformVersionRe = regexp.MustCompile(`(?i)^\s*(?:>=\s*)?(?:(?:wordpress|wp|php)\s*)?v?\s*(\d+(?:\.\d+){0,2})`)

// parsePlatformVersion returns the version in a WordPress or PHP version header,
// or an empty string when there is none.
func parsePlatformVersion(value string) string {
	match := platformVersionRe.FindStringSubmatch(value)
	if match == nil {
		return ""
	}
	return match[1]
}

// getRawFileHeaders reads the first part of a file and extracts raw header values.
// Returns nil map if filePath has wrong extension or does not exist.
func getRawFileHeaders(filePath, expectedExtension string, headerSpecs map[string]string) map[string]string {
	if len(filePath) < len(expectedExtension)+1 || filePath[len(filePath)-len(expectedExtension):] != expectedExtension {
		return nil
	}

	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return nil
	}

	file, err := os.Open(filePath) //nolint:gosec // filePath is supplied by the caller for header inspection
	if err != nil {
		// Mimic PHP's behavior of proceeding with empty data on most read failures.
		return processHeaderData("", headerSpecs)
	}
	defer func() { _ = file.Close() }()

	buffer := make([]byte, maxHeaderBytes)
	n, readErr := file.Read(buffer)
	if readErr != nil && readErr != io.EOF {
		// Process whatever was read, even on error.
		return processHeaderData(string(buffer[:n]), headerSpecs)
	}

	return processHeaderData(string(buffer[:n]), headerSpecs)
}

// processHeaderData extracts and cleans header values from a given string content.
func processHeaderData(fileDataString string, headerSpecs map[string]string) map[string]string {
	fileDataString = strings.ReplaceAll(fileDataString, "\r", "\n")
	extractedValues := make(map[string]string)

	for fieldName, headerTextInFile := range headerSpecs {
		pattern := fmt.Sprintf(`(?im)^(?:[ \t]*<\?php)?[ \t/*#@]*%s:(.*)$`, regexp.QuoteMeta(headerTextInFile))

		// Compile regex per iteration. For typical header counts, this is acceptable.
		// If performance critical with many headers, consider pre-compiling or a single complex regex.
		re, err := regexp.Compile(pattern)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error compiling regex for field %s (header: '%s'): %v. Pattern: %s\n", fieldName, headerTextInFile, err, pattern)
			extractedValues[fieldName] = "" // Set to empty on regex compilation error
			continue
		}

		matches := re.FindStringSubmatch(fileDataString)
		var extractedVal string
		if len(matches) > 1 && matches[1] != "" {
			extractedVal = matches[1]
			extractedVal = headerCleanupRe.ReplaceAllString(extractedVal, "")
			extractedVal = strings.TrimSpace(extractedVal)
		} else {
			extractedVal = ""
		}
		extractedValues[fieldName] = extractedVal
	}

	return extractedValues
}

// GetPluginHeaders retrieves headers for a WordPress plugin file.
func GetPluginHeaders(filePath string) (PluginFileHeaders, error) {
	rawHeaders := getRawFileHeaders(filePath, phpFileExtension, pluginFileHeaders)
	if rawHeaders == nil {
		return PluginFileHeaders{}, nil
	}

	headers := PluginFileHeaders{
		Name:            rawHeaders["Name"],
		Author:          rawHeaders["Author"],
		Description:     rawHeaders["Description"],
		License:         rawHeaders["License"],
		PluginURI:       rawHeaders["PluginURI"],
		Version:         rawHeaders["Version"],
		RequiresWP:      parsePlatformVersion(rawHeaders["RequiresWP"]),
		RequiresPHP:     parsePlatformVersion(rawHeaders["RequiresPHP"]),
		Tags:            parseCommaSeparatedList(rawHeaders["Tags"]),
		RequiresPlugins: parseCommaSeparatedList(rawHeaders["RequiresPlugins"]),
	}

	return headers, nil
}

// GetThemeHeaders retrieves headers for a WordPress theme stylesheet.
func GetThemeHeaders(filePath string) (ThemeFileHeaders, error) {
	rawHeaders := getRawFileHeaders(filePath, cssFileExtension, themeFileHeaders)
	if rawHeaders == nil {
		return ThemeFileHeaders{}, nil
	}

	headers := ThemeFileHeaders{
		Name:        rawHeaders["Name"],
		Author:      rawHeaders["Author"],
		Description: rawHeaders["Description"],
		License:     rawHeaders["License"],
		ThemeURI:    rawHeaders["ThemeURI"],
		Version:     rawHeaders["Version"],
		RequiresWP:  parsePlatformVersion(rawHeaders["RequiresWP"]),
		RequiresPHP: parsePlatformVersion(rawHeaders["RequiresPHP"]),
		Tags:        parseCommaSeparatedList(rawHeaders["Tags"]),
	}

	return headers, nil
}
