//go:build windows

package player

import (
	"fmt"
	"github.com/egoist/mygo"
	"os"
	"runtime"
	"testing"
)

func runTests(m *testing.M) int {
	if os.Getenv("VYNERO_KARAOKE_NATIVE") != "1" {
		return m.Run()
	}
	runtime.LockOSThread()
	mygo.App.SetName("Vynero Karaoke QA")
	mygo.App.SetStorageName("Vynero-Karaoke-Isolated-QA")
	mygo.App.OnWindowAllClosed(func() {})
	code := 1
	mygo.App.WhenReady(func() { go func() { code = m.Run(); mygo.App.Quit() }() })
	if e := mygo.App.Run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		return 1
	}
	return code
}
