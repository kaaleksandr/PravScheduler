package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const configAppName = "PravScheduler"

type settings struct {
	OutputDir string `json:"output_dir"`
}

func settingsPath(configDir, appName string) string {
	return filepath.Join(configDir, appName, "settings.json")
}

func loadOutputDir() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(settingsPath(configDir, configAppName))
	if errors.Is(err, os.ErrNotExist) {
		data, err = os.ReadFile(settingsPath(configDir, "Scheduler"))
	}
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var prefs settings
	if err := json.Unmarshal(data, &prefs); err != nil {
		return "", err
	}
	return prefs.OutputDir, nil
}

func saveOutputDir(dir string) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	path := settingsPath(configDir, configAppName)
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(parent, ".settings-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(settings{OutputDir: dir})
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}
