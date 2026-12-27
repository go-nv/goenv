package shims

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-nv/goenv/internal/cmdtest"
	"github.com/go-nv/goenv/internal/utils"
	"github.com/go-nv/goenv/testing/testutil"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
)

// Helper to create an executable in a version's bin directory

func TestWhichCommand(t *testing.T) {
	tests := []struct {
		name           string
		args           []string
		setupVersions  []string
		setupExecs     map[string][]string // version -> executables
		envVersion     string
		expectedOutput string
		expectedError  string
		checkContains  bool
	}{
		{
			name:          "fails when no command argument given",
			args:          []string{},
			expectedError: "usage: goenv which <command>",
		},
		{
			name:          "prints path when GOENV_VERSION set and executable exists",
			args:          []string{"gofmt"},
			setupVersions: []string{"1.10.3"},
			setupExecs: map[string][]string{
				"1.10.3": {"gofmt"},
			},
			envVersion:     "1.10.3",
			checkContains:  true,
			expectedOutput: "/versions/1.10.3/bin/gofmt",
		},
		{
			name:          "prints path from first version when multiple versions specified",
			args:          []string{"gofmt"},
			setupVersions: []string{"1.10.3", "1.11.1"},
			setupExecs: map[string][]string{
				"1.10.3": {"gofmt"},
				"1.11.1": {"gofmt"},
			},
			envVersion:     "1.11.1:1.10.3",
			checkContains:  true,
			expectedOutput: "/versions/1.11.1/bin/gofmt",
		},
		{
			name:          "fails when version not installed",
			args:          []string{"go"},
			envVersion:    "1.10.3",
			expectedError: "is not installed",
		},
		{
			name:          "fails when multiple versions not installed",
			args:          []string{"go"},
			envVersion:    "1.10.3:1.11.1",
			expectedError: "is not installed",
		},
		{
			name:          "fails when executable not found in installed version",
			args:          []string{"gofmt"},
			setupVersions: []string{"1.8.1"},
			setupExecs: map[string][]string{
				"1.8.1": {"go"},
			},
			envVersion:    "1.8.1",
			expectedError: "command not found",
		},
		{
			name:          "shows versions that have executable when not found in current version",
			args:          []string{"gofmt"},
			setupVersions: []string{"1.4.0", "1.10.3", "1.11.1"},
			setupExecs: map[string][]string{
				"1.4.0":  {"go"},
				"1.10.3": {"gofmt"},
				"1.11.1": {"gofmt"},
			},
			envVersion:     "1.4.0",
			expectedError:  "command not found",
			checkContains:  true,
			expectedOutput: "1.10.3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testRoot, cleanup := cmdtest.SetupTestEnv(t)
			defer cleanup()

			// Reset global flags
			whichFlags.complete = false

			// Setup test versions
			for _, version := range tt.setupVersions {
				cmdtest.CreateTestVersion(t, testRoot, version)
			}

			// Setup executables
			for version, execs := range tt.setupExecs {
				for _, exec := range execs {
					cmdtest.CreateExecutable(t, testRoot, version, exec)
				}
			}

			// Set environment version if specified
			if tt.envVersion != "" {
				oldEnv := os.Getenv(utils.GoenvEnvVarVersion.String())
				os.Setenv(utils.GoenvEnvVarVersion.String(), tt.envVersion)
				defer func() {
					if oldEnv != "" {
						os.Setenv(utils.GoenvEnvVarVersion.String(), oldEnv)
					} else {
						os.Unsetenv("GOENV_VERSION")
					}
				}()
			}

			// Create and execute command
			cmd := &cobra.Command{
				Use:  "which",
				Args: cobra.MaximumNArgs(1),
				RunE: func(cmd *cobra.Command, args []string) error {
					return runWhich(cmd, args)
				},
			}

			output := &strings.Builder{}
			errOutput := &strings.Builder{}
			cmd.SetOut(output)
			cmd.SetErr(errOutput)
			cmd.SetArgs(tt.args)

			err := cmd.Execute()

			// Verify results
			if tt.expectedError != "" {
				if err == nil {
					t.Errorf("Expected error containing '%s', got nil", tt.expectedError)
				} else if !strings.Contains(err.Error(), tt.expectedError) {
					t.Errorf("Expected error containing '%s', got '%s'", tt.expectedError, err.Error())
				}

				// Check error output for additional messages
				if tt.checkContains && tt.expectedOutput != "" {
					combined := err.Error() + errOutput.String()
					assert.Contains(t, combined, tt.expectedOutput)
				}
				return
			}

			assert.NoError(t, err, "Unexpected error: \\nStderr")

			got := strings.TrimSpace(output.String())

			if tt.checkContains {
				// Normalize paths for cross-platform comparison
				normalizedGot := filepath.ToSlash(got)
				normalizedExpected := filepath.ToSlash(tt.expectedOutput)
				assert.Contains(t, normalizedGot, normalizedExpected)
			} else {
				assert.Equal(t, tt.expectedOutput, got)
			}
		})
	}
}

// which has to look in the same version that exec runs, also when the version
// file names a partial version or go.mod only asks for a minimum.
func TestWhichUsesResolvedVersion(t *testing.T) {
	tests := []struct {
		name           string
		file           string
		content        string
		command        string
		expectedOutput string
		expectedError  string
	}{
		{
			name:           "go with a partial version",
			file:           ".go-version",
			content:        "1.22\n",
			command:        "go",
			expectedOutput: "/versions/1.22.10/bin/go",
		},
		{
			name:           "tool from GOPATH with a partial version",
			file:           ".go-version",
			content:        "1.22\n",
			command:        "gopls",
			expectedOutput: "/versions/1.22.10/gopath/bin/gopls",
		},
		{
			name:           "go with a newer patch than in go.mod",
			file:           "go.mod",
			content:        "module test\n\ngo 1.22.9\n",
			command:        "go",
			expectedOutput: "/versions/1.22.10/bin/go",
		},
		{
			name:           "tool from GOPATH with a newer patch than in go.mod",
			file:           "go.mod",
			content:        "module test\n\ngo 1.22.9\n",
			command:        "gopls",
			expectedOutput: "/versions/1.22.10/gopath/bin/gopls",
		},
		{
			name:          "missing tool with a newer patch than in go.mod",
			file:          "go.mod",
			content:       "module test\n\ngo 1.22.9\n",
			command:       "staticcheck",
			expectedError: "'staticcheck' command not found",
		},
		{
			name:          "no installed version is new enough for go.mod",
			file:          "go.mod",
			content:       "module test\n\ngo 1.24.0\n",
			command:       "go",
			expectedError: "'1.24.0' is not installed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testRoot, cleanup := cmdtest.SetupTestEnv(t)
			defer cleanup()

			whichFlags.complete = false

			for _, version := range []string{"1.22.2", "1.22.10", "1.23.1"} {
				cmdtest.CreateTestVersion(t, testRoot, version)
				cmdtest.CreateToolExecutable(t, filepath.Join(testRoot, "versions", version, "gopath", "bin"), "gopls")
			}

			// SetupTestEnv has changed to an empty home directory
			testutil.WriteTestFile(t, tt.file, []byte(tt.content), utils.PermFileDefault)

			cmd := &cobra.Command{Use: "which", RunE: runWhich}
			output := &strings.Builder{}
			cmd.SetOut(output)
			cmd.SetErr(&strings.Builder{})
			cmd.SetArgs([]string{tt.command})

			err := cmd.Execute()

			if tt.expectedError != "" {
				assert.ErrorContains(t, err, tt.expectedError)
				return
			}
			assert.NoError(t, err)
			assert.Contains(t, filepath.ToSlash(output.String()), tt.expectedOutput)
		})
	}
}

// The system version is not in a goenv directory, which has to search PATH.
func TestWhichSystemVersion(t *testing.T) {
	for _, version := range []string{"system", "sys"} {
		t.Run(version, func(t *testing.T) {
			testRoot, cleanup := cmdtest.SetupTestEnv(t)
			defer cleanup()

			whichFlags.complete = false

			cmdtest.CreateTestVersion(t, testRoot, "1.22.10")
			cmdtest.CreateTestAlias(t, testRoot, "sys", "system")
			t.Setenv(utils.GoenvEnvVarVersion.String(), version)

			shimsDir := filepath.Join(testRoot, "shims")
			systemDir := filepath.Join(t.TempDir(), "system-bin")
			cmdtest.CreateToolExecutable(t, shimsDir, "gopls")
			cmdtest.CreateToolExecutable(t, shimsDir, "staticcheck")
			cmdtest.CreateToolExecutable(t, systemDir, "gopls")
			t.Setenv(utils.EnvVarPath, shimsDir+string(os.PathListSeparator)+systemDir)

			run := func(command string) (string, error) {
				cmd := &cobra.Command{Use: "which", RunE: runWhich}
				output := &strings.Builder{}
				cmd.SetOut(output)
				cmd.SetErr(&strings.Builder{})
				cmd.SetArgs([]string{command})
				err := cmd.Execute()
				return strings.TrimSpace(output.String()), err
			}

			got, err := run("gopls")
			assert.NoError(t, err)
			assert.Equal(t, systemDir, filepath.Dir(got))

			_, err = run("staticcheck")
			assert.ErrorContains(t, err, "'staticcheck' command not found")
		})
	}
}
