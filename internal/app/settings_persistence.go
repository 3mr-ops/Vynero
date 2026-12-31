package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

var settingsDiskMu sync.Mutex

// Decode into a copy: malformed input must never partially replace defaults.
func decodeSettings(raw []byte, base settings) (settings, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '{' {
		return base, false
	}
	candidate := base
	candidate.OnboardingTourCompleted = true
	if json.Unmarshal(raw, &candidate) != nil {
		return base, false
	}
	return candidate, true
}

func readPersistedSettings(path string, base settings) settings {
	settingsDiskMu.Lock()
	defer settingsDiskMu.Unlock()
	for _, name := range []string{path, path + ".bak"} {
		b, err := os.ReadFile(name)
		if err == nil {
			if s, ok := decodeSettings(b, base); ok {
				return s
			}
			base.OnboardingTourCompleted = true
		} else if !os.IsNotExist(err) {
			base.OnboardingTourCompleted = true
		}
	}
	return base
}

// Keep a last-known-good local backup and atomically replace the main file.
// A power loss or partial write must not erase the existing preferences.
func persistSettings(path string, b []byte) error {
	settingsDiskMu.Lock()
	defer settingsDiskMu.Unlock()
	if _, ok := decodeSettings(b, settings{}); !ok {
		return errors.New("invalid settings data")
	}
	prior, err := os.ReadFile(path)
	if err == nil {
		if _, ok := decodeSettings(prior, settings{}); ok {
			if err := writeSettingsFile(path+".bak", prior); err != nil {
				return err
			}
		} else {
			// Preserve a damaged primary without replacing a valid backup.
			invalid := path + ".invalid"
			if _, err := os.Stat(invalid); os.IsNotExist(err) {
				if err := writeSettingsFile(invalid, prior); err != nil {
					return err
				}
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	backup, backupErr := os.ReadFile(path + ".bak")
	if backupErr != nil && !os.IsNotExist(backupErr) {
		return backupErr
	}
	if _, ok := decodeSettings(backup, settings{}); !ok {
		if err := writeSettingsFile(path+".bak", b); err != nil {
			return err
		}
	}
	return writeSettingsFile(path, b)
}

func writeSettingsFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".settings-write-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
