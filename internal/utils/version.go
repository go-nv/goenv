package utils

import (
	"cmp"
	"fmt"
	"strings"
)

// CompareGoVersions compares two Go version strings.
// Returns: 1 if v1 > v2, -1 if v1 < v2, 0 if equal
//
// This function handles:
//   - Version prefixes (e.g., "go1.21.0" vs "1.21.0")
//   - Semantic versioning (e.g., "1.21.0" vs "1.20.5")
//   - Pre-release versions (e.g., "1.22beta1" vs "1.21.5")
//   - Release candidates (e.g., "1.22rc2" vs "1.22rc1")
//
// Comparison rules:
//   - Stable versions > pre-release versions (1.22.0 > 1.22rc1 > 1.22beta1)
//   - RC versions > beta versions (1.22rc1 > 1.22beta1)
//   - Numeric comparison for version parts comes first (1.22rc1 > 1.21.5 > 1.21.0)
func CompareGoVersions(v1, v2 string) int {
	// Remove "go" prefix if present
	v1 = strings.TrimPrefix(v1, "go")
	v2 = strings.TrimPrefix(v2, "go")

	// Split versions into parts
	parts1 := strings.Split(v1, ".")
	parts2 := strings.Split(v2, ".")

	// The numbers decide first, so 1.22rc1 is newer than 1.21.5
	for i := 0; i < max(len(parts1), len(parts2)); i++ {
		var n1, n2 int
		if i < len(parts1) {
			fmt.Sscanf(parts1[i], "%d", &n1)
		}
		if i < len(parts2) {
			fmt.Sscanf(parts2[i], "%d", &n2)
		}
		if c := cmp.Compare(n1, n2); c != 0 {
			return c
		}
	}

	// Same numbers: alpha < beta < rc < stable, then rc1 < rc2
	stage1, number1 := parsePrerelease(v1)
	stage2, number2 := parsePrerelease(v2)
	return cmp.Or(cmp.Compare(stage1, stage2), cmp.Compare(number1, number2))
}

// stableStage is the stage of a version without a pre-release suffix
const stableStage = 3

// parsePrerelease returns the stage of a version (0 alpha, 1 beta, 2 rc, 3 stable)
// and the number of the pre-release.
// Examples: "1.22rc2" -> (2, 2), "1.22beta1" -> (1, 1), "1.22.0" -> (3, 0)
func parsePrerelease(version string) (stage, number int) {
	for i, name := range []string{"alpha", "beta", "rc"} {
		if _, rest, found := strings.Cut(version, name); found {
			fmt.Sscanf(rest, "%d", &number)
			return i, number
		}
	}
	return stableStage, 0
}

// LatestGoVersion returns the newest stable version in the list, or the newest
// pre-release if the list has no stable version. It returns "" for an empty list.
func LatestGoVersion(versions []string) string {
	var latestStable, latest string
	for _, v := range versions {
		if latest == "" || CompareGoVersions(v, latest) > 0 {
			latest = v
		}
		if stage, _ := parsePrerelease(v); stage != stableStage {
			continue
		}
		if latestStable == "" || CompareGoVersions(v, latestStable) > 0 {
			latestStable = v
		}
	}
	return cmp.Or(latestStable, latest)
}

// ExtractMajorMinor extracts the major.minor version from a version string
// Examples: "1.21.5" -> "1.21", "go1.22.0" -> "1.22", "1.23rc1" -> "1.23"
func ExtractMajorMinor(version string) string {
	// Remove any prefix like "go" or "v"
	version = strings.TrimPrefix(version, "go")
	version = strings.TrimPrefix(version, "v")

	// Split by dots
	parts := strings.Split(version, ".")
	if len(parts) < 2 {
		return ""
	}

	// Validate major is a number
	var major int
	if _, err := fmt.Sscanf(parts[0], "%d", &major); err != nil {
		return ""
	}

	// Handle minor version with suffixes like "21-rc1" or "21beta1"
	minorStr := parts[1]
	minorParts := strings.FieldsFunc(minorStr, func(r rune) bool {
		return r == '-' || r == '+' || r == '~' || !('0' <= r && r <= '9')
	})

	if len(minorParts) == 0 {
		return ""
	}

	var minor int
	if _, err := fmt.Sscanf(minorParts[0], "%d", &minor); err != nil {
		return ""
	}

	return fmt.Sprintf("%d.%d", major, minor)
}

// SplitVersions splits a colon-delimited version string into individual versions
// Examples: "1.21.0:1.20.5" → ["1.21.0", "1.20.5"], "1.21.0" → ["1.21.0"]
// Empty strings and empty segments are filtered out
func SplitVersions(version string) []string {
	if version == "" {
		return []string{}
	}

	result := []string{}
	current := ""

	for _, ch := range version {
		if ch == ':' {
			if current != "" {
				result = append(result, current)
				current = ""
			}
		} else {
			current += string(ch)
		}
	}

	if current != "" {
		result = append(result, current)
	}

	return result
}

// ParseVersionTuple parses a version string into (major, minor, patch) components.
// Returns an error if the version string is invalid.
// Examples:
//   - "1.21.5" → (1, 21, 5, nil)
//   - "go1.21.5" → (1, 21, 5, nil)
//   - "1.21" → (1, 21, 0, nil)
//   - "invalid" → (0, 0, 0, error)
func ParseVersionTuple(ver string) (major, minor, patch int, err error) {
	// Remove common prefixes
	ver = strings.TrimPrefix(ver, "go")
	ver = strings.TrimPrefix(ver, "v")

	// Try to parse all three components
	n, _ := fmt.Sscanf(ver, "%d.%d.%d", &major, &minor, &patch)

	if n == 0 {
		return 0, 0, 0, fmt.Errorf("invalid version format: %q", ver)
	}

	// Two components is valid (e.g., "1.21")
	if n >= 2 {
		return major, minor, patch, nil
	}

	// Only one component is invalid for Go versions
	return 0, 0, 0, fmt.Errorf("invalid version format: %q (need at least major.minor)", ver)
}

// NormalizeGoVersion removes the "go" prefix from a version string if present.
// This is a very common operation throughout the codebase (19+ occurrences).
//
// Examples:
//   - "go1.21.0" → "1.21.0"
//   - "1.21.0" → "1.21.0"
//   - "go1.22rc1" → "1.22rc1"
func NormalizeGoVersion(version string) string {
	return strings.TrimPrefix(version, "go")
}

// FormatGoVersion ensures a version string has the "go" prefix.
// This is the inverse of NormalizeGoVersion.
//
// Examples:
//   - "1.21.0" → "go1.21.0"
//   - "go1.21.0" → "go1.21.0"
func FormatGoVersion(version string) string {
	if strings.HasPrefix(version, "go") {
		return version
	}
	return "go" + version
}

// MatchesVersion checks if a version string matches a target version,
// handling both "go" prefixed and non-prefixed formats.
//
// Examples:
//   - MatchesVersion("1.21.0", "go1.21.0") → true
//   - MatchesVersion("go1.21.0", "1.21.0") → true
//   - MatchesVersion("1.21.0", "1.21.0") → true
func MatchesVersion(v1, v2 string) bool {
	return NormalizeGoVersion(v1) == NormalizeGoVersion(v2)
}
