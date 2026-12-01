package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAutoSettings(t *testing.T) {
	cfg := &Config{Root: filepath.Join(t.TempDir(), "goenv")}
	settings, err := cfg.ReadAutoSettings()
	require.NoError(t, err)
	for _, source := range AutoSources() {
		require.True(t, settings.Enabled(source))
	}

	settings[GoModFileName] = false
	require.NoError(t, cfg.WriteAutoSettings(settings))
	settings, err = cfg.ReadAutoSettings()
	require.NoError(t, err)
	require.False(t, settings.Enabled(GoModFileName))
	require.True(t, settings.Enabled(VersionFileName))

	settings[VersionFileName] = false
	require.NoError(t, cfg.WriteAutoSettings(settings))
	settings[GoModFileName] = true
	require.NoError(t, cfg.WriteAutoSettings(settings))
	settings, err = cfg.ReadAutoSettings()
	require.NoError(t, err)
	require.True(t, settings.Enabled(GoModFileName))
	require.False(t, settings.Enabled(VersionFileName))
}

func TestAutoSettings_InvalidFile(t *testing.T) {
	for _, content := range []string{`{`, `{"go.mod":"off"}`, `{"unknown":false}`, `null`, `{"go.mod":null}`} {
		t.Run(content, func(t *testing.T) {
			cfg := &Config{Root: t.TempDir()}
			require.NoError(t, os.WriteFile(cfg.AutoSettingsFile(), []byte(content), 0600))
			_, err := cfg.ReadAutoSettings()
			require.Error(t, err)
			require.Contains(t, err.Error(), cfg.AutoSettingsFile())
		})
	}
}
