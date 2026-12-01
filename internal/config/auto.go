package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// AutoSettings controls directory-based version selection. Unset sources are enabled.
type AutoSettings map[string]bool

func AutoSources() []string {
	return []string{VersionFileName, ToolVersionsFileName, GoModFileName}
}

func (s AutoSettings) Enabled(source string) bool {
	enabled, set := s[source]
	return !set || enabled
}

func (c *Config) AutoSettingsFile() string {
	return filepath.Join(c.Root, "auto.json")
}

func (c *Config) ReadAutoSettings() (AutoSettings, error) {
	path := c.AutoSettingsFile()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return AutoSettings{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read automatic switching settings %s: %w", path, err)
	}
	var values map[string]*bool
	if err := json.Unmarshal(data, &values); err != nil {
		return nil, fmt.Errorf("parse automatic switching settings %s: %w", path, err)
	}
	if values == nil {
		return nil, fmt.Errorf("automatic switching settings %s must be a JSON object", path)
	}
	settings := AutoSettings{}
	for source, enabled := range values {
		if !slices.Contains(AutoSources(), source) || enabled == nil {
			return nil, fmt.Errorf("invalid automatic switching setting %q in %s: expected a supported source and boolean", source, path)
		}
		settings[source] = *enabled
	}
	return settings, nil
}

func (c *Config) WriteAutoSettings(settings AutoSettings) error {
	if settings == nil {
		return fmt.Errorf("automatic switching settings must not be nil")
	}
	for source := range settings {
		if !slices.Contains(AutoSources(), source) {
			return fmt.Errorf("unknown automatic switching source %q", source)
		}
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return fmt.Errorf("encode automatic switching settings: %w", err)
	}
	if err := os.MkdirAll(c.Root, 0755); err != nil {
		return fmt.Errorf("create settings directory: %w", err)
	}
	// Replace atomically so concurrent shim invocations cannot read a partial file.
	file, err := os.CreateTemp(c.Root, ".auto-*.json")
	if err != nil {
		return fmt.Errorf("create temporary automatic switching settings: %w", err)
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(append(data, '\n')); err != nil {
		file.Close()
		return fmt.Errorf("write automatic switching settings: %w", err)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return fmt.Errorf("sync automatic switching settings: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close automatic switching settings: %w", err)
	}
	if err := os.Rename(file.Name(), c.AutoSettingsFile()); err != nil {
		return fmt.Errorf("save automatic switching settings %s: %w", c.AutoSettingsFile(), err)
	}
	return nil
}
