package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsAfterRename(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("AppData", temp)
	t.Setenv("XDG_CONFIG_HOME", temp)
	t.Setenv("HOME", temp)
	configDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(configDir, "Scheduler", "settings.json")
	if err := os.MkdirAll(filepath.Dir(oldPath), 0700); err != nil {
		t.Fatal(err)
	}
	const previous = `{"output_dir":"previous"}`
	if err := os.WriteFile(oldPath, []byte(previous), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := loadOutputDir(); err != nil || got != "previous" {
		t.Fatalf("load legacy settings = %q, %v", got, err)
	}

	selected := filepath.Join(temp, "selected")
	if err := saveOutputDir(selected); err != nil {
		t.Fatal(err)
	}
	if got, err := loadOutputDir(); err != nil || got != selected {
		t.Fatalf("load saved settings = %q, %v, want %q", got, err, selected)
	}
	if contents, err := os.ReadFile(oldPath); err != nil || string(contents) != previous {
		t.Fatalf("legacy settings after save = %q, %v", contents, err)
	}
}
