package manager

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-nv/goenv/internal/config"
	"github.com/go-nv/goenv/internal/utils"
	"github.com/stretchr/testify/require"
)

func TestGetCurrentVersion_AutoSources(t *testing.T) {
	for mask := 0; mask < 8; mask++ {
		t.Run(fmt.Sprint(mask), func(t *testing.T) {
			project := t.TempDir()
			child := filepath.Join(project, "child")
			require.NoError(t, os.Mkdir(child, 0755))
			cfg := &config.Config{Root: t.TempDir(), CurrentDir: child}
			require.NoError(t, os.WriteFile(cfg.GlobalVersionFile(), []byte("1.24.0\n"), 0600))
			contents := []string{"1.21.0\n", "golang 1.22.0\n", "module test\n\ngo 1.23\n\ntoolchain go1.23.1\n"}
			settings := config.AutoSettings{}
			wantVersion, wantSource := "1.24.0", cfg.GlobalVersionFile()
			for i, source := range config.AutoSources() {
				require.NoError(t, os.WriteFile(filepath.Join(project, source), []byte(contents[i]), 0600))
				settings[source] = mask&(1<<i) != 0
				if settings[source] && wantSource == cfg.GlobalVersionFile() {
					wantSource = filepath.Join(project, source)
					wantVersion = []string{"1.21.0", "1.22.0", "1.23.1"}[i]
				}
			}
			require.NoError(t, cfg.WriteAutoSettings(settings))
			mgr := NewManager(cfg, &utils.GoenvEnvironment{Dir: child})
			version, source, err := mgr.GetCurrentVersion()
			require.NoError(t, err)
			require.Equal(t, wantVersion, version)
			require.Equal(t, wantSource, source)

			// A shell override must remain usable even when every file source is off.
			mgr = NewManager(cfg, &utils.GoenvEnvironment{Dir: child, Version: "1.25.0"})
			version, _, err = mgr.GetCurrentVersion()
			require.NoError(t, err)
			require.Equal(t, "1.25.0", version)
		})
	}
}

func TestGetCurrentVersion_AutoSettingsErrors(t *testing.T) {
	cfg := &config.Config{Root: t.TempDir()}
	require.NoError(t, os.WriteFile(cfg.AutoSettingsFile(), []byte("{"), 0600))
	require.NoError(t, os.WriteFile(cfg.GlobalVersionFile(), []byte("1.24.0\n"), 0600))
	_, _, err := NewManager(cfg, &utils.GoenvEnvironment{}).GetCurrentVersion()
	require.Error(t, err)
	require.Contains(t, err.Error(), cfg.AutoSettingsFile())
}

func TestFindVersionFile_AutoSourcesPWDFallback(t *testing.T) {
	project := t.TempDir()
	t.Chdir(project)
	cfg := &config.Config{Root: t.TempDir()}
	require.NoError(t, os.WriteFile(filepath.Join(project, config.GoModFileName), []byte("module test\n\ngo 1.23\n"), 0600))
	require.NoError(t, cfg.WriteAutoSettings(config.AutoSettings{config.GoModFileName: false}))
	mgr := NewManager(cfg, &utils.GoenvEnvironment{Dir: t.TempDir()})
	file, err := mgr.FindVersionFile("")
	require.NoError(t, err)
	require.Empty(t, file)
}

func TestFindVersionFile_PWDFallbackToolVersions(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		t.Run(fmt.Sprint(enabled), func(t *testing.T) {
			project := t.TempDir()
			t.Chdir(project)
			cfg := &config.Config{Root: t.TempDir()}
			toolVersions := filepath.Join(project, config.ToolVersionsFileName)
			require.NoError(t, os.WriteFile(toolVersions, []byte("golang 1.22.0\n"), 0600))
			require.NoError(t, cfg.WriteAutoSettings(config.AutoSettings{config.ToolVersionsFileName: enabled}))
			mgr := NewManager(cfg, &utils.GoenvEnvironment{Dir: t.TempDir()})
			file, err := mgr.FindVersionFile("")
			require.NoError(t, err)
			if enabled {
				require.Equal(t, toolVersions, file)
			} else {
				require.Empty(t, file)
			}
		})
	}
}

// .tool-versions is shared with other asdf tools, so one without a Go entry
// must not hide the project's Go version.
func TestGetCurrentVersion_ToolVersionsWithoutGo(t *testing.T) {
	tests := []struct {
		name, file, content, want string
	}{
		{"go.mod beside it", "child/go.mod", "module test\n\ngo 1.23.4\n", "1.23.4"},
		{".go-version in parent", ".go-version", "1.22.5\n", "1.22.5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			project := t.TempDir()
			child := filepath.Join(project, "child")
			require.NoError(t, os.Mkdir(child, 0755))
			cfg := &config.Config{Root: t.TempDir(), CurrentDir: child}
			require.NoError(t, os.WriteFile(cfg.GlobalVersionFile(), []byte("1.24.0\n"), 0600))
			require.NoError(t, os.WriteFile(filepath.Join(child, config.ToolVersionsFileName), []byte("nodejs 22.11.0\n"), 0600))
			versionFile := filepath.Join(project, tt.file)
			require.NoError(t, os.WriteFile(versionFile, []byte(tt.content), 0600))

			version, source, err := NewManager(cfg, &utils.GoenvEnvironment{Dir: child}).GetCurrentVersion()
			require.NoError(t, err)
			require.Equal(t, tt.want, version)
			require.Equal(t, versionFile, source)
		})
	}
}
