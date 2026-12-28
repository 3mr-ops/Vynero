package app

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestLocalAdaptiveEnabledByDefaultAndPersistsOff(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.modelPacks.known = true
	a.initializeLocalQueue()
	if !a.localFiles.mixEnabled || a.modelPacks.operation != "" {
		t.Fatal("local adaptive default is not enabled or probed too early")
	}
	a.setLocalAdaptiveTransition(false)
	if a.localFiles.mixEnabled || !a.settings.LocalAdaptiveTransitionOff {
		t.Fatal("local adaptive toggle didn't persist")
	}
	b, err := json.Marshal(a.settings)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newTestApp()
	if err := json.Unmarshal(b, &fresh.settings); err != nil {
		t.Fatal(err)
	}
	fresh.initializeLocalQueue()
	if fresh.localFiles.mixEnabled {
		t.Fatal("explicit local preference lost on restart")
	}
	fresh.modelPacks.known = true
	fresh.setLocalAdaptiveTransition(true)
	if !fresh.localFiles.mixEnabled || fresh.settings.LocalAdaptiveTransitionOff {
		t.Fatal("enable failed")
	}
}
