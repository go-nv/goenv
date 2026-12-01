package core

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/go-nv/goenv/internal/config"
	"github.com/go-nv/goenv/internal/manager"
	"github.com/go-nv/goenv/internal/utils"
	"github.com/stretchr/testify/require"
)

func TestAutoCommand(t *testing.T) {
	cfg := &config.Config{Root: t.TempDir()}
	execute := func(args ...string) (string, error) {
		t.Helper()
		cmd := newAutoCommand()
		cmd.SetContext(config.ToContext(context.Background(), cfg))
		var output bytes.Buffer
		cmd.SetOut(&output)
		cmd.SetErr(&output)
		cmd.SetIn(strings.NewReader(""))
		cmd.SetArgs(args)
		err := cmd.Execute()
		return output.String(), err
	}

	output, err := execute()
	require.NoError(t, err)
	require.Contains(t, output, "go.mod: on")
	require.NoFileExists(t, cfg.AutoSettingsFile())

	_, err = execute("off", "go.mod", ".tool-versions")
	require.NoError(t, err)
	output, err = execute()
	require.NoError(t, err)
	require.Contains(t, output, "go.mod: off")
	require.Contains(t, output, ".tool-versions: off")
	require.Contains(t, output, ".go-version: on")

	_, err = execute("on", "go.mod")
	require.NoError(t, err)
	settings, err := cfg.ReadAutoSettings()
	require.NoError(t, err)
	require.True(t, settings.Enabled("go.mod"))
	require.False(t, settings.Enabled(".tool-versions"))

	_, err = execute("off", "--all")
	require.NoError(t, err)
	settings, err = cfg.ReadAutoSettings()
	require.NoError(t, err)
	for _, source := range config.AutoSources() {
		require.False(t, settings.Enabled(source))
	}

	_, err = execute("on", "-a")
	require.NoError(t, err)
	settings, err = cfg.ReadAutoSettings()
	require.NoError(t, err)
	for _, source := range config.AutoSources() {
		require.True(t, settings.Enabled(source))
	}

	before, err := os.ReadFile(cfg.AutoSettingsFile())
	require.NoError(t, err)
	for _, args := range [][]string{{"off"}, {"off", "unknown"}, {"on", "--all", "go.mod"}, {"invalid"}} {
		_, err := execute(args...)
		require.Error(t, err)
		after, err := os.ReadFile(cfg.AutoSettingsFile())
		require.NoError(t, err)
		require.Equal(t, before, after)
	}
}

func TestAutoSelectModel(t *testing.T) {
	press := func(m autoSelectModel, keys ...tea.KeyPressMsg) autoSelectModel {
		for _, key := range keys {
			next, _ := m.Update(key)
			m = next.(autoSelectModel)
		}
		return m
	}
	var (
		down  = tea.KeyPressMsg{Code: tea.KeyDown}
		space = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
		enter = tea.KeyPressMsg{Code: tea.KeyEnter}
		esc   = tea.KeyPressMsg{Code: tea.KeyEscape}
		all   = tea.KeyPressMsg{Code: 'a', Text: "a"}
	)
	settings := config.AutoSettings{"go.mod": false}
	for _, tt := range []struct {
		name   string
		action string
		keys   []tea.KeyPressMsg
		want   []string
	}{
		{"preselects sources that would change", "off", []tea.KeyPressMsg{enter}, []string{".go-version", ".tool-versions"}},
		{"preselects disabled sources for on", "on", []tea.KeyPressMsg{enter}, []string{"go.mod"}},
		{"toggle with space", "off", []tea.KeyPressMsg{down, space, down, space, enter}, []string{".go-version", "go.mod"}},
		{"select all", "on", []tea.KeyPressMsg{all, enter}, config.AutoSources()},
		{"deselect all then confirm", "off", []tea.KeyPressMsg{all, all, enter}, nil},
		{"cancel", "off", []tea.KeyPressMsg{esc}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newAutoSelectModel(tt.action, settings)
			require.Contains(t, m.View().Content, "go.mod         (currently off)")
			got, err := press(m, tt.keys...).result()
			if tt.want == nil {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestSelectAutoSources_Program(t *testing.T) {
	var output bytes.Buffer
	got, err := selectAutoSources(strings.NewReader("j \r"), &output, "off", config.AutoSettings{})
	require.NoError(t, err)
	require.Equal(t, []string{".go-version", "go.mod"}, got)
}

func TestAutoCommand_VersionSelection(t *testing.T) {
	project := t.TempDir()
	t.Chdir(project)
	cfg := &config.Config{Root: t.TempDir(), CurrentDir: project}
	require.NoError(t, os.WriteFile("go.mod", []byte("module test\n\ngo 1.23\n"), 0600))
	require.NoError(t, os.WriteFile(cfg.GlobalVersionFile(), []byte("1.27.4\n"), 0600))
	mgr := manager.NewManager(cfg, &utils.GoenvEnvironment{Dir: project})
	for _, action := range []string{"off", "on"} {
		cmd := newAutoCommand()
		cmd.SetContext(config.ToContext(context.Background(), cfg))
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetArgs([]string{action, "go.mod"})
		require.NoError(t, cmd.Execute())
		version, _, err := mgr.GetCurrentVersion()
		require.NoError(t, err)
		if action == "off" {
			require.Equal(t, "1.27.4", version)
		} else {
			require.Equal(t, "1.23", version)
		}
	}
}
