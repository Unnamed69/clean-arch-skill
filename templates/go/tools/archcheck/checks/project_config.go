package checks

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ProjectConfigFile is the per-project overlay (repo-root relative) that ProjectConfig applies on
// top of DefaultConfig when present. The template ships one holding its CA-23 placement table,
// so an init'ed project starts adopted; a foreign repo without it keeps the kit defaults.
const ProjectConfigFile = "archcheck.json"

// ProjectConfig returns DefaultConfig overlaid with <repoRoot>/archcheck.json when that file
// exists (JSON keys = Config's json tags; absent keys keep their defaults), else DefaultConfig.
func ProjectConfig(repoRoot string) (Config, error) {
	return LoadConfig(filepath.Join(repoRoot, ProjectConfigFile), true)
}

// LoadConfig overlays the JSON file at path onto DefaultConfig. optional=true treats a missing
// file as "no overlay"; any other read or decode error is returned.
func LoadConfig(path string, optional bool) (Config, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		if optional && errors.Is(err, fs.ErrNotExist) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("invalid config %s: %w", path, err)
	}
	return cfg, nil
}
