package app

import (
	"os"
	"path/filepath"
	"testing"
)

// A damaged settings file falls back to the last complete custom preferences, not defaults.
func TestSettingsPersistenceRecoversLastGood(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	first := []byte("{\"appTheme\":\"midnight\",\"glassIntensity\":0.5,\"taskbarLyrics\":true,\"myPlaylistGrid\":true}")
	second := []byte("{\"appTheme\":\"signal\",\"glassIntensity\":0.8}")
	if err := persistSettings(path, first); err != nil {
		t.Fatal(err)
	}
	if err := persistSettings(path, second); err != nil {
		t.Fatal(err)
	}
	if s := readPersistedSettings(path, defaultSettings()); s.AppTheme != "signal" || s.GlassIntensity != .8 {
		t.Fatalf("latest settings not loaded: %s %v", s.AppTheme, s.GlassIntensity)
	}
	if err := os.WriteFile(path, []byte("{\"appTheme\":\"invalid\","), 0600); err != nil {
		t.Fatal(err)
	}
	s := readPersistedSettings(path, defaultSettings())
	if s.AppTheme != "midnight" || s.GlassIntensity != .5 || !s.TaskbarLyrics || !s.MyPlaylistGrid {
		t.Fatalf("backup preferences not recovered: %s %v", s.AppTheme, s.GlassIntensity)
	}
	if err := persistSettings(path, first); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".invalid"); err != nil {
		t.Fatal("damaged primary not preserved", err)
	}
	s = readPersistedSettings(path, defaultSettings())
	if s.AppTheme != "midnight" || !s.TaskbarLyrics {
		t.Fatal("recovered preferences not saved")
	}
}

// A valid explicit preference survives a restart and an unsuccessful invalid save.
func TestSettingsPersistenceRejectsInvalidWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	raw := []byte("{\"lyricsStyle\":\"classic\",\"fog\":false}")
	if err := persistSettings(path, raw); err != nil {
		t.Fatal(err)
	}
	if err := persistSettings(path, []byte("null")); err == nil {
		t.Fatal("invalid settings accepted")
	}
	if err := persistSettings(path, []byte("{\"fog\":")); err == nil {
		t.Fatal("partial settings accepted")
	}
	if s := readPersistedSettings(path, defaultSettings()); s.LyricsStyle != "classic" || s.Fog {
		t.Fatal("explicit preference lost")
	}
}
