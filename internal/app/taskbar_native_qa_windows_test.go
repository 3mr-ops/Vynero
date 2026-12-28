//go:build windows

package app

import (
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Explicit opt-in; no Spotify account, real music, app settings or existing profile.
// The TestMain entry runs the actual native main loop, not a headless tester.
func init() { nativeTaskbarQARun = runTaskbarNativeQA }

func runTaskbarNativeQA() int {
	mygo.App.SetName("Vynero taskbar rendering QA")
	mygo.App.SetStorageName("Vynero-taskbar-synthetic-QA")
	var times []time.Time
	var builds int
	var started, timeWindowEnd time.Time
	var steadyRate float64
	var code int
	mygo.App.WhenReady(func() {
		normal := mygo.NewWindow(mygo.WindowOptions{Title: "Synthetic redraw load", Width: 720, Height: 420, X: 80, Y: 80, Content: ui.View(func(c *ui.Context) {
			c.Root().Background(ui.Hex("#222831"))
			ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
				// A competing native main-window animation: no other app or process.
				t := float32(p.Now().UnixNano()%int64(time.Second)) / float32(time.Second)
				p.Fill(ui.Rect{X: 15 + t*(r.W-60), Y: 50, W: 40, H: 40}, ui.Hex("#AA9CFF"), 8)
				if os.Getenv("VYNERO_TASKBAR_QA_SOLO") != "1" {
					p.AnimationFrame()
				}
			})
		})})
		started = time.Now()
		timeWindowEnd = started.Add(5 * time.Second)
		l := dissolveSmoothFixture("مصباح Amber هادئ")
		var cache taskbarPhraseCache
		// Advance continuously through a synthetic authored line; no actual song or seek.
		clock := func() time.Duration { return l.At + time.Since(started) }
		opts := (&app{}).taskbarLyricsWindowOptions(360, 36, 96)
		opts.Title = "Synthetic taskbar Dissolve"
		opts.Position = &mygo.Point{X: 140, Y: 570}
		opts.Hidden = false
		if os.Getenv("VYNERO_TASKBAR_QA_LEGACY") == "1" {
			opts.PriorityOverlayFrames = false
		}
		opts.AlwaysOnTop = true
		opts.Content = ui.View(func(c *ui.Context) {
			builds++
			c.Root().Background(ui.Transparent).Clip()
			wait := drawTaskbarReadoutClock(c, &cache, l, nil, clock(), 1, 360, 36, "clear", "", "", "", taskbarLyricArtwork{}, true, 1, func() time.Duration {
				n := time.Now()
				if n.After(started.Add(time.Second)) && n.Before(timeWindowEnd) {
					times = append(times, n)
				}
				return clock()
			})
			if wait > 0 {
				c.After(wait)
			}
		})
		overlay := mygo.NewWindow(opts)
		go func() {
			time.Sleep(time.Until(timeWindowEnd))
			mygo.RunOnMain(func() {
				intervals := make([]time.Duration, 0, len(times))
				for i := 1; i < len(times); i++ {
					intervals = append(intervals, times[i].Sub(times[i-1]))
				}
				if len(intervals) > 0 {
					steadyRate = float64(len(intervals)) / times[len(times)-1].Sub(times[0]).Seconds()
					slices.Sort(intervals)
					fmt.Printf("NATIVE TASKBAR: %.1f renderer callbacks/sec over 4s, samples=%d median=%s p95=%s max=%s view builds=%d\n", steadyRate, len(times), intervals[len(intervals)/2], intervals[(len(intervals)-1)*95/100], intervals[len(intervals)-1], builds)
				} else {
					fmt.Printf("NATIVE TASKBAR: no sustained native animation; samples=%d builds=%d\n", len(times), builds)
					code = 1
				}
				overlay.Close()
				normal.Close()
				mygo.App.Quit()
			})
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return code
}
