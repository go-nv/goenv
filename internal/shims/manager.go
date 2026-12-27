package shims

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-nv/goenv/internal/config"
	"github.com/go-nv/goenv/internal/errors"
	"github.com/go-nv/goenv/internal/manager"
	"github.com/go-nv/goenv/internal/resolver"
	"github.com/go-nv/goenv/internal/utils"
)

// Manager handles shim operations
type ShimManager struct {
	config   *config.Config
	env      *utils.GoenvEnvironment
	resolver *resolver.Resolver
}

// NewShimManager creates a new shim manager
func NewShimManager(cfg *config.Config, env *utils.GoenvEnvironment) *ShimManager {
	if env == nil {
		env = utils.EnvironmentFromContextOrLoad(context.Background())
	}
	return &ShimManager{
		config:   cfg,
		env:      env,
		resolver: resolver.New(cfg, env),
	}
}

// Rehash creates or updates shims for all installed Go versions
func (s *ShimManager) Rehash() error {
	shimsDir := s.config.ShimsDir()

	// Ensure shims directory exists
	if err := utils.EnsureDirWithContext(shimsDir, "create shims directory"); err != nil {
		return err
	}

	// Clear existing shims
	if err := s.clearShims(); err != nil {
		return errors.FailedTo("clear existing shims", err)
	}

	// Get all installed versions
	mgr := manager.NewManager(s.config, s.env)
	versions, err := mgr.ListInstalledVersions()
	if err != nil {
		return errors.FailedTo("list installed versions", err)
	}

	// Collect all unique binaries across versions
	binaries := make(map[string]bool)

	// Scan each version's directories
	for _, version := range versions {
		dirs := s.resolver.GetBinaryDirectories(version)
		versionBinaries, _ := resolver.CollectBinaries(dirs)
		for binary := range versionBinaries {
			binaries[binary] = true
		}
	}

	// Scan host bin directory (tools shared across all versions)
	if s.resolver.ShouldScanGopath() {
		hostDir := s.resolver.GetHostBinaryDirectory()
		hostBinaries, _ := resolver.CollectBinaries([]string{hostDir})
		for binary := range hostBinaries {
			binaries[binary] = true
		}
	}

	// Create shims for all binaries (except goenv itself to prevent recursion)
	for binary := range binaries {
		// Skip creating a shim for goenv itself to prevent infinite recursion
		if binary == "goenv" {
			continue
		}
		if err := s.createShim(binary); err != nil {
			return fmt.Errorf("failed to create shim for %s: %w", binary, err)
		}
	}

	return nil
}

// ListShims returns all available shim files
func (s *ShimManager) ListShims() ([]string, error) {
	shimsDir := s.config.ShimsDir()

	entries, err := os.ReadDir(shimsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, errors.FailedTo("read shims directory", err)
	}

	var shims []string
	for _, entry := range entries {
		if !entry.IsDir() {
			name := entry.Name()
			// On Windows, strip executable extensions from shim names
			if utils.IsWindows() {
				for _, ext := range utils.WindowsExecutableExtensions() {
					if strings.HasSuffix(name, ext) {
						name = strings.TrimSuffix(name, ext)
						break
					}
				}
			}
			shims = append(shims, name)
		}
	}

	return shims, nil
}

// WhichBinary returns the full path to the binary that would be executed
func (s *ShimManager) WhichBinary(command string) (string, error) {
	mgr := manager.NewManager(s.config, s.env)

	// Get current version with resolution (e.g., "1.25" → "1.25.4") and its source
	version, versionSpec, source, err := mgr.GetCurrentVersionResolved()
	if err != nil {
		if versionSpec == "" {
			return "", fmt.Errorf("no version set: %w", err)
		}
		// Not installed, or several versions separated by ':'
		version = versionSpec
	}

	if version == manager.SystemVersion {
		// Not in a goenv directory, the caller searches PATH
		return "", fmt.Errorf("goenv: '%s' is not managed by goenv, the system version is set", command)
	}

	// Use resolver to find the binary (passes source to determine if host bin should be checked)
	return s.resolver.ResolveBinary(command, version, source)
}

// WhenceVersions returns all versions that contain the specified command
func (s *ShimManager) WhenceVersions(command string) ([]string, error) {
	mgr := manager.NewManager(s.config, s.env)
	allVersions, err := mgr.ListInstalledVersions()
	if err != nil {
		return nil, errors.FailedTo("list versions", err)
	}

	// Use resolver to find which versions have the binary
	return s.resolver.FindVersionsWithBinary(command, allVersions)
}

// clearShims removes all existing shim files
func (s *ShimManager) clearShims() error {
	shimsDir := s.config.ShimsDir()

	entries, err := os.ReadDir(shimsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // Nothing to clear
		}
		return err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			if err := os.Remove(filepath.Join(shimsDir, entry.Name())); err != nil {
				return err
			}
		}
	}

	return nil
}

// Shim markers. Every shim goenv generates carries one of these on its own
// line, so a shim can be positively identified rather than guessed at from its
// contents.
//
// This matters because identifying a shim gates a destructive operation:
// leftover "goenv" shims are deleted automatically. Detecting them by looking
// for a substring like "goenv exec" would also match the compiled goenv binary,
// which embeds these very templates — and goenv would delete itself.
//
// internal/migration matches these markers. Changing them is a breaking change
// for shims already on disk: bump the version suffix and keep matching the old
// one rather than editing in place.
const (
	UnixShimMarker    = "# goenv-shim v1"
	WindowsShimMarker = "REM goenv-shim v1"
)

// WindowsShimExtension is the extension createWindowsShim writes. Anything that
// needs to find a generated shim by name must use this rather than hardcoding
// ".bat", so the generator and its consumers cannot disagree about the name.
const WindowsShimExtension = ".bat"

// createShim creates a shim file for the specified binary
func (s *ShimManager) createShim(binaryName string) error {
	if utils.IsWindows() {
		return s.createWindowsShim(binaryName)
	}
	return s.createUnixShim(binaryName)
}

// createUnixShim creates a Unix/bash shim script
func (s *ShimManager) createUnixShim(binaryName string) error {
	shimPath := filepath.Join(s.config.ShimsDir(), binaryName)

	// Create the shim script
	shimContent := fmt.Sprintf(`#!/usr/bin/env bash
%s
# goenv shim for %s
set -e
[ -n "$GOENV_DEBUG" ] && set -x

program="${0##*/}"

# For go commands, detect file arguments
if [[ "$program" = "go"* ]]; then
  for arg; do
    case "$arg" in
    -c* | -- ) break ;;
    */* )
      if [ -f "$arg" ]; then
        export GOENV_FILE_ARG="$arg"
        break
      fi
      ;;
    esac
  done
fi

if [ "$program" = "goenv" ]; then
  case "$1" in
  "" )
    echo "goenv: no command specified" >&2
    exit 1
    ;;
  * )
    exec goenv exec "$@"
    ;;
  esac
else
  exec goenv exec "$program" "$@"
fi
`, UnixShimMarker, binaryName)

	return utils.WriteFileWithContext(shimPath, []byte(shimContent), utils.PermFileExecutable, "write shim file")
}

// createWindowsShim creates a Windows batch file shim
func (s *ShimManager) createWindowsShim(binaryName string) error {
	shimPath := filepath.Join(s.config.ShimsDir(), binaryName+WindowsShimExtension)

	// Create the batch file shim
	// Note: Uses a subroutine for file arg detection to avoid goto/label issues
	// inside parenthesized blocks, which break CMD batch file parsing.
	shimContent := fmt.Sprintf(`@echo off
%s
REM goenv shim for %s
setlocal

if "%%GOENV_DEBUG%%"=="1" echo on

REM Get the script name without path
for %%%%I in ("%%~f0") do set "program=%%%%~nI"

REM For go commands, detect file arguments using safe subroutine call
if "%%program:~0,2%%"=="go" call :detect_file_arg %%*

if "%%program%%"=="goenv" (
  if "%%1"=="" (
    echo goenv: no command specified >&2
    exit /b 1
  )
  goenv exec %%*
) else (
  goenv exec "%%program%%" %%*
)

exit /b %%ERRORLEVEL%%

:detect_file_arg
if "%%~1"=="" exit /b 0
if exist "%%~1" (
  set "GOENV_FILE_ARG=%%~1"
  exit /b 0
)
shift
goto :detect_file_arg
`, WindowsShimMarker, binaryName)

	if err := utils.WriteFileWithContext(shimPath, []byte(shimContent), 0666, "write shim file"); err != nil {
		return err
	}

	return nil
}
