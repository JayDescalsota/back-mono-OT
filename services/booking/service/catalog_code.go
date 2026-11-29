package service

import (
	"regexp"
	"strings"
)

// catalogCodePattern is the shape of generated catalog codes: lowercase words
// joined by underscores. A branch service combines a therapy type with a
// discipline using one hyphen, e.g. "regular_therapy-physical_therapy".
var (
	catalogCodePattern       = regexp.MustCompile(`^[a-z0-9]+(?:_[a-z0-9]+)*$`)
	catalogCodeSeparator     = regexp.MustCompile(`[^a-z0-9]+`)
	catalogCodeParenthetical = regexp.MustCompile(`\([^)]*\)`)
)

const maxCatalogCodeLength = 80

// normalizeCatalogCode turns a display name into its stable code, e.g.
// "Physical Therapy (PT)" -> "physical_therapy".
func normalizeCatalogCode(name string) string {
	name = catalogCodeParenthetical.ReplaceAllString(name, " ")
	code := catalogCodeSeparator.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "_")
	code = strings.Trim(code, "_")
	if len(code) > maxCatalogCodeLength {
		code = strings.Trim(code[:maxCatalogCodeLength], "_")
	}
	return code
}
