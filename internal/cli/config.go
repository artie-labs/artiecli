package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const apiKeyVariable = "ARTIE_API_KEY"

type config struct {
	APIKey string `json:"apiKey"`
}

type apiKey struct {
	value  string
	source string
}

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("failed to find where to keep the API key: %w", err)
	}
	return filepath.Join(dir, "artie", "config.json"), nil
}

// findAPIKey prefers the environment variable, so a script or CI job can override the saved login.
func findAPIKey() (apiKey, error) {
	// 1. The environment variable.
	if value := strings.TrimSpace(os.Getenv(apiKeyVariable)); value != "" {
		return apiKey{value: value, source: apiKeyVariable}, nil
	}

	// 2. The saved login.
	path, err := configPath()
	if err != nil {
		return apiKey{}, err
	}
	errNoKey := fmt.Errorf("no API key, run `artie auth login` or set %s", apiKeyVariable)
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return apiKey{}, errNoKey
	}
	if err != nil {
		return apiKey{}, fmt.Errorf("failed to read the saved API key: %w", err)
	}

	var saved config
	if err := json.Unmarshal(content, &saved); err != nil {
		return apiKey{}, fmt.Errorf("%s is damaged, run `artie auth login` again: %w", path, err)
	}
	if saved.APIKey == "" {
		return apiKey{}, errNoKey
	}
	return apiKey{value: saved.APIKey, source: path}, nil
}

// saveAPIKey writes a new file and renames it into place, because writing over an existing file keeps its old
// permissions. os.CreateTemp makes the new file readable by its owner only.
func saveAPIKey(value string) (string, error) {
	path, err := configPath()
	if err != nil {
		return "", err
	}
	content, err := json.Marshal(config{APIKey: value})
	if err != nil {
		return "", fmt.Errorf("failed to encode the API key: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", fmt.Errorf("failed to create the config folder: %w", err)
	}

	file, err := os.CreateTemp(filepath.Dir(path), "config-*.json")
	if err != nil {
		return "", fmt.Errorf("failed to save the API key: %w", err)
	}
	// After a successful rename there is nothing left to remove.
	defer func() { _ = os.Remove(file.Name()) }()

	_, writeErr := file.Write(content)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return "", fmt.Errorf("failed to save the API key: %w", err)
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return "", fmt.Errorf("failed to save the API key: %w", err)
	}
	return path, nil
}

func removeAPIKey() (string, error) {
	path, err := configPath()
	if err != nil {
		return "", err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("failed to remove the saved API key: %w", err)
	}
	return path, nil
}
