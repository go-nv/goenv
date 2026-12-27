// Package testutil provides low-level test utilities with zero internal dependencies.
// This package can be safely imported by any test file without causing import cycles.
package testutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// WriteTestFile writes a file for testing purposes with standardized error handling.
// If the write fails, it immediately fails the test with t.Fatalf.
// The optional msg parameter allows specifying a custom error message context.
// If not provided, defaults to "Failed to write test file <path>".
//
// This helper reduces test code boilerplate and provides consistent error messages.
// Unlike internal/cmdtest helpers, this has zero internal dependencies and can be
// used by any test package without creating import cycles.
//
// Accepts testing.TB so it works with both *testing.T and *testing.B.
//
// Example:
//
//	WriteTestFile(t, path, data, utils.PermFileDefault)  // Default error message
//	WriteTestFile(t, path, data, utils.PermFileDefault, "Failed to create config file")  // Custom message
func WriteTestFile(tb testing.TB, path string, content []byte, perm os.FileMode, msg ...string) {
	tb.Helper()
	if err := os.WriteFile(path, content, perm); err != nil {
		if len(msg) > 0 && msg[0] != "" {
			tb.Fatalf("%s: %v", msg[0], err)
		} else {
			tb.Fatalf("Failed to write test file %s: %v", path, err)
		}
	}
}

// DisableGoTelemetry turns Go telemetry off for the go commands that a test runs
// with home as its home directory. Call it after HOME is set.
//
// Without this, a go command can leave a background process behind that still
// writes to the telemetry directory in home. If home is a t.TempDir(), new files
// can appear while it is being removed, and the test fails at random with
// "TempDir RemoveAll cleanup: ... directory not empty".
//
// Nothing is written if the configuration directory is not in home, as with
// XDG_CONFIG_HOME on Linux and AppData on Windows. That one is not temporary and
// belongs to the developer.
func DisableGoTelemetry(tb testing.TB, home string) {
	tb.Helper()
	configDir, err := os.UserConfigDir()
	if err != nil || !strings.HasPrefix(configDir, home+string(filepath.Separator)) {
		return
	}
	dir := filepath.Join(configDir, "go", "telemetry")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		tb.Fatalf("Failed to create the telemetry directory: %v", err)
	}
	WriteTestFile(tb, filepath.Join(dir, "mode"), []byte("off"), 0o644)
}

// StripDeprecationWarning removes deprecation warnings from command output.
// This is useful for testing legacy commands that now show deprecation warnings.
// The deprecation warning format is:
//
//	Deprecation warning: ...
//	  Modern command: ...
//	  See: ...
//	[blank line]
//	[actual output]
//
// This function removes the warning block and returns only the actual output.
func StripDeprecationWarning(output string) string {
	// Check if output contains a deprecation warning
	if !strings.Contains(output, "Deprecation warning:") {
		return strings.TrimSpace(output)
	}

	lines := strings.Split(output, "\n")

	// Find the blank line that separates warning from actual output
	// The warning block is: "Deprecation warning:" + 2 indent lines + blank line
	blankLineIdx := -1
	for i, line := range lines {
		if i > 0 && strings.HasPrefix(lines[0], "Deprecation warning:") && strings.TrimSpace(line) == "" {
			blankLineIdx = i
			break
		}
	}

	if blankLineIdx == -1 {
		// No blank line found, warning only
		return ""
	}

	// Return everything after the blank line
	if blankLineIdx+1 >= len(lines) {
		return ""
	}

	result := strings.Join(lines[blankLineIdx+1:], "\n")
	// Only trim trailing whitespace to preserve formatting of the output
	return strings.TrimRight(result, " \t\n\r")
}

// ClearCIEnvironment temporarily clears CI-related environment variables for testing.
// This ensures tests behave consistently regardless of whether they run locally or in CI.
//
// The function saves all CI environment variables, unsets them, and returns a cleanup
// function that should be deferred to restore the original state.
//
// Accepts testing.TB so it works with both *testing.T and *testing.B.
//
// Example:
//
//	func TestSomething(t *testing.T) {
//	    cleanup := testutil.ClearCIEnvironment(t)
//	    defer cleanup()
//	    // Test code here will run in non-CI mode
//	}
func ClearCIEnvironment(tb testing.TB) func() {
	tb.Helper()

	ciEnvVars := []string{
		"GITHUB_ACTIONS",
		"CI",
		"GITLAB_CI",
		"CIRCLECI",
		"TRAVIS",
		"BUILD_ID",
		"BUILDKITE",
		"DRONE",
		"TEAMCITY_VERSION",
	}

	savedEnv := make(map[string]string)
	for _, envVar := range ciEnvVars {
		savedEnv[envVar] = os.Getenv(envVar)
		os.Unsetenv(envVar)
	}

	return func() {
		tb.Helper()
		for envVar, value := range savedEnv {
			if value != "" {
				os.Setenv(envVar, value)
			}
		}
	}
}
