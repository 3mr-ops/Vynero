package app

import (
	"os"
	"testing"

	"vinyl/internal/lyrics"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

var nativeTaskbarQARun func() int
var nativeTaskbarFlyoutQARun func() int
var nativeTaskbarResizeQARun func() int

func TestMain(m *testing.M) {
	if os.Getenv("VYNERO_TASKBAR_RESIZE_NATIVE_QA") == "1" && nativeTaskbarResizeQARun != nil {
		os.Exit(nativeTaskbarResizeQARun())
	}
	if os.Getenv("VYNERO_TASKBAR_FLYOUT_NATIVE_QA") == "1" && nativeTaskbarFlyoutQARun != nil {
		os.Exit(nativeTaskbarFlyoutQARun())
	}
	if os.Getenv("VYNERO_TASKBAR_NATIVE_QA") == "1" && nativeTaskbarQARun != nil {
		os.Exit(nativeTaskbarQARun())
	}
	player.SetLyricsFetcherForTest(func(spotify.Track) []lyrics.Line { return nil })
	os.Exit(m.Run())
}
