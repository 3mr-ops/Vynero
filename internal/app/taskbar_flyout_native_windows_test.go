//go:build windows

package app

import (
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
	"time"
	"unsafe"
	"vinyl/internal/spotify"
)

func init() { nativeTaskbarFlyoutQARun = runNativeTaskbarFlyoutQA }
func runNativeTaskbarFlyoutQA() int {
	mygo.App.SetName("Vynero synthetic playlist QA")
	mygo.App.SetStorageName("Vynero-synthetic-playlist-QA")
	status := 1
	mygo.App.WhenReady(func() {
		a := newTestApp()
		a.settings = defaultSettings()
		s := &a.taskbarFlyout
		s.account = a.playlistFolderAccount()
		for i := range 600 {
			id := fmt.Sprintf("spotify:playlist:%022d", i+1)
			a.mine = append(a.mine, spotify.Playlist{ID: id, Name: fmt.Sprintf("Playlist %d", i+1), Owner: a.profile.UserID})
		}
		made := a.mine
		builds := 0
		backCount := 0
		backFailed := false
		w := mygo.NewWindow(mygo.WindowOptions{Title: "Synthetic playlist rendering QA", Width: 348, Height: 470, Position: &mygo.Point{X: 80, Y: 90}, Hidden: true, SkipTaskbar: true, Frameless: true, Transparent: true, Content: ui.View(func(c *ui.Context) { builds++; a.taskbarFlyoutView(c) })})
		s.win = w
		taskbarRequestPlaylist = func(_ *app, id string, got func(*spotify.Playlist, error)) {
			p := &spotify.Playlist{ID: id, Name: "Loaded playlist", Owner: a.profile.UserID}
			for i := range 350 {
				p.Tracks = append(p.Tracks, spotify.Track{ID: fmt.Sprintf("fixture-%d", i), Name: fmt.Sprintf("Synthetic track %d", i), Duration: 120000})
			}
			time.AfterFunc(30*time.Millisecond, func() { mygo.RunOnMain(func() { got(p, nil) }) })
		}
		w.ShowInactive()
		go func() {
			for i := range 12 {
				time.Sleep(90 * time.Millisecond)
				mygo.RunOnMain(func() { a.taskbarOpenPlaylist(made[i].ID); w.Invalidate() })
				time.Sleep(90 * time.Millisecond)
				mygo.RunOnMain(func() {
					// Actual XBUTTON1 down/up messages to this disposable
					// HWND surface. No cursor movement or global input.
					if !sendFlyoutSyntheticMouseBack(w.NativeHandle()) {
						backFailed = true
					}
				})
				time.Sleep(90 * time.Millisecond)
				mygo.RunOnMain(func() {
					if s.selection != "" {
						backFailed = true
						a.taskbarFlyoutBack()
						w.Invalidate()
					} else {
						backCount++
					}
				})
			}
			mygo.RunOnMain(func() {
				if builds < 12 || backFailed || backCount != 12 {
					fmt.Printf("NATIVE TASKBAR PLAYLIST QA: XBUTTON1 back failed (%d/12)\n", backCount)
					w.Close()
					mygo.App.Quit()
					return
				}
				// Exercise the real HWND dismissal path without moving the user's pointer.
				w.OnClosed(func() {
					if a.taskbarFlyout.win == nil {
						status = 0
					}
					fmt.Printf("NATIVE TASKBAR PLAYLIST QA: %d view builds, 12 async opens, 12 physical XBUTTON1 backs, auto-dismiss status=%d\n", builds, status)
					mygo.App.Quit()
				})
				a.watchTaskbarFlyoutUsing(w, func() bool { return false })
				time.AfterFunc(4*time.Second, func() {
					mygo.RunOnMain(func() {
						if a.taskbarFlyout.win == w {
							w.Close()
							mygo.App.Quit()
						}
					})
				})
			})
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Println(err)
		return 1
	}
	return status
}

func sendFlyoutSyntheticMouseBack(hwnd uintptr) bool {
	class := windows.StringToUTF16Ptr("MyGoSurface")
	surface, _, _ := findTaskbarChild.Call(hwnd, 0, uintptr(unsafe.Pointer(class)), 0)
	if surface == 0 {
		return false
	}
	send := taskbarUser32.NewProc("SendMessageW")
	lp := uintptr(20<<16 | 20)
	send.Call(surface, 0x020b, 1<<16|0x20, lp)
	send.Call(surface, 0x020c, 1<<16, lp)
	return true
}
