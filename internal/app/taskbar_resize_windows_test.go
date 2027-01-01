//go:build windows

package app

import (
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestTaskbarResizeCrossAxisAndDPIFit(t *testing.T) {
	for _, dpi := range []int32{96, 120, 144, 192} {
		for _, bar := range []taskbarRect{{-1920, -48, 0, 0}, {0, 1032, 1920, 1080}, {0, 0, 1920, 48}, {-1920, 0, -1872, 1080}, {1872, -200, 1920, 880}} {
			for _, pos := range []float64{0, 34, 50, 100} {
				normal, vertical, ok := taskbarWidgetFrame(bar, dpi, 368, pos)
				if !ok {
					continue
				} // an undersized cross-axis at high DPI is safely hidden
				for _, pref := range []float64{220, 221.5, 320.8, 480} {
					f, side, ok := taskbarWidgetFrame(bar, dpi, pref, pos)
					if !ok || side != vertical || f.left < bar.left || f.right > bar.right || f.top < bar.top || f.bottom > bar.bottom {
						t.Fatalf("frame escapes taskbar: dpi=%d bar=%+v frame=%+v", dpi, bar, f)
					}
					if vertical && (f.left != normal.left || f.right != normal.right) || !vertical && (f.top != normal.top || f.bottom != normal.bottom) {
						t.Fatalf("cross-axis changed: %+v -> %+v", normal, f)
					}
				}
			}
		}
	}
}

func TestTaskbarResizeAnchoredPlan(t *testing.T) {
	for _, dpi := range []int32{96, 120, 144, 192} {
		for _, vertical := range []bool{false, true} {
			for _, leading := range []bool{false, true} {
				bounds := taskbarRect{-1600, 1032, 0, 1080}
				if vertical {
					bounds = taskbarRect{-48, -180, 0, 1200}
				}
				f, side, ok := taskbarWidgetFrame(bounds, dpi, 320, 45)
				if !ok {
					continue
				}
				if side != vertical {
					t.Fatal("orientation")
				}
				state := taskbarResizeState{start: bounds.left, end: bounds.right, crossStart: f.top, crossEnd: f.bottom, cursor: 500, initialLength: f.right - f.left, fixed: f.left, dpi: dpi, leading: leading, vertical: vertical}
				if vertical {
					state.start, state.end = bounds.top, bounds.bottom
					state.initialLength = f.bottom - f.top
					state.fixed = f.top
					state.crossStart, state.crossEnd = f.left, f.right
				}
				if leading {
					state.fixed += state.initialLength
				}
				for delta := -220; delta <= 220; delta++ {
					start, length, pref, pos := state.plan(state.cursor + int32(delta))
					if start < state.start || start+length > state.end {
						t.Fatal("plan outside bar")
					}
					if leading && start+length != state.fixed || !leading && start != state.fixed {
						t.Fatalf("opposite edge drifted: %+v", state)
					}
					settled, _, ok := taskbarWidgetFrame(bounds, dpi, pref, pos)
					if !ok {
						t.Fatal("settle lost frame")
					}
					if vertical && (settled.top != start || settled.bottom != start+length || settled.left != state.crossStart || settled.right != state.crossEnd) || !vertical && (settled.left != start || settled.right != start+length || settled.top != state.crossStart || settled.bottom != state.crossEnd) {
						t.Fatalf("release jumps: %+v start=%d len=%d dpi=%d", settled, start, length, dpi)
					}
				}
			}
		}
	}
}

func init() { nativeTaskbarResizeQARun = runNativeTaskbarResizeQA }
func runNativeTaskbarResizeQA() int {
	mygo.App.SetName("Vynero synthetic resize QA")
	mygo.App.SetStorageName("Vynero-synthetic-resize-QA")
	status := 1
	mygo.App.WhenReady(func() {
		// Exercise physical HWND frames, not the user's real taskbar or pointer.
		a := newTestApp()
		a.settings = defaultSettings()
		horizontal := taskbarRect{80, 100, 1000, 148}
		vertical := taskbarRect{1060, 100, 1108, 900}
		fw, _, _ := taskbarWidgetFrame(horizontal, 96, 300, 0)
		fh, _, _ := taskbarWidgetFrame(vertical, 96, 300, 0)
		w := mygo.NewWindow(taskbarWidgetWindowOptions(fw, 96, false, ui.View(a.taskbarView)))
		v := mygo.NewWindow(taskbarWidgetWindowOptions(fh, 96, true, ui.View(a.sideTaskbarView)))
		// A real native window must have no binary region when it is composited
		// per-pixel; opaque side windows retain their shape.
		getRegion := taskbarUser32.NewProc("GetWindowRgn")
		probe, _, _ := taskbarRoundRect.Call(0, 0, 20, 20, 4, 4)
		if probe == 0 || !taskbarApplyWindowRegion(w.NativeHandle(), fw.right-fw.left, fw.bottom-fw.top, 0, false) || !taskbarApplyWindowRegion(v.NativeHandle(), fh.right-fh.left, fh.bottom-fh.top, 20, true) {
			fmt.Println("could not configure native window regions")
			mygo.App.Quit()
			return
		}
		hr, _, _ := getRegion.Call(w.NativeHandle(), probe)
		vr, _, _ := getRegion.Call(v.NativeHandle(), probe)
		taskbarDeleteGDI.Call(probe)
		if hr != 0 || vr == 0 {
			fmt.Printf("incorrect native regions horizontal=%d vertical=%d\n", hr, vr)
			mygo.App.Quit()
			return
		}
		go func() {
			failed := false
			steps := 0
			start := time.Now()
			for i := range 40 {
				mygo.RunOnMain(func() {
					for _, tc := range []struct {
						w        *mygo.Window
						bar      taskbarRect
						vertical bool
					}{{w, horizontal, false}, {v, vertical, true}} {
						hwnd := tc.w.NativeHandle()
						style, _, _ := taskbarGetStyle.Call(hwnd, uintptr(^uint32(15))) // GWL_STYLE = -16
						if style&0x40000 != 0 {
							failed = true
							fmt.Println("Unexpected native thick frame")
						}
						f, side, ok := taskbarWidgetFrame(tc.bar, 96, float64(220+i*6), 50)
						if !ok || side != tc.vertical {
							failed = true
							continue
						}
						ret, _, _ := taskbarSetPos.Call(hwnd, 0, uintptr(f.left), uintptr(f.top), uintptr(f.right-f.left), uintptr(f.bottom-f.top), taskbarNoZOrder|taskbarNoActivate|taskbarNoOwnerOrder)
						actual, valid := taskbarBounds(hwnd)
						if ret == 0 || !valid || actual != f {
							failed = true
							fmt.Printf("native mismatch: got %+v expected %+v\n", actual, f)
						}
						steps++
					}
				})
				time.Sleep(8 * time.Millisecond)
			}
			mygo.RunOnMain(func() {
				if !failed && steps == 80 {
					status = 0
				}
				fmt.Printf("NATIVE TASKBAR RESIZE: %d exact horizontal/vertical HWND placements, %s, status=%d\n", steps, time.Since(start), status)
				w.Close()
				v.Close()
				mygo.App.Quit()
			})
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Println(err)
		return 1
	}
	return status
}

func TestTaskbarHorizontalSlimInset(t *testing.T) {
	for _, dpi := range []int32{96, 120, 144, 192} {
		for _, dip := range []int32{28, 32, 40, 48, 60} {
			bh := dip * dpi / 96
			bar := taskbarRect{0, 100, 1920, 100 + bh}
			f, side, ok := taskbarWidgetFrame(bar, dpi, 335, 0)
			if !ok || side || f.top < bar.top || f.bottom > bar.bottom {
				t.Fatalf("invalid slim strip %v dpi %d bar %d", f, dpi, dip)
			}
			height := f.bottom - f.top
			if height > 36*dpi/96 || taskbarAbsInt32((f.top-bar.top)-(bar.bottom-f.bottom)) > 1 {
				t.Fatalf("chunky or off-centre %v for bar %d at dpi %d", f, dip, dpi)
			}
		}
	}
}
func taskbarAbsInt32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestTaskbarSlimRenderedControls(t *testing.T) {
	a, _, _ := playingApp()
	a.settings.TaskbarPalette = "silver"
	for _, theme := range taskbarThemes {
		a.settings.TaskbarTheme = theme.id
		v := ui.NewTester(a.taskbarView, 335, 36)
		v.Frame()
		v.Advance(300 * time.Millisecond)
		v.Frame()
		for _, label := range []string{"Previous", "Play/Pause", "Next", "Volume", "Settings"} {
			f, ok := v.Find(label)
			if !ok || f.X < 0 || f.X+f.W > 335 || f.Y < 0 || f.Y+f.H > 36 {
				t.Fatalf("%s %s clipped: %v", theme.id, label, f)
			}
		}
		if theme.id == "theme-frosted" || theme.id == "" {
			saveTestFrame(t, v, "taskbar-slim-"+theme.id+".png")
		}
	}
}

func TestTaskbarHorizontalCornerAntialias(t *testing.T) {
	a := newTestApp()
	a.settings.TaskbarPalette = "silver"
	for _, theme := range []string{"", "theme-frosted", "theme-nothing"} {
		a.settings.TaskbarTheme = theme
		v := ui.NewTester(a.taskbarView, 335, 36)
		v.Frame()
		v.Advance(300 * time.Millisecond)
		v.Frame()
		img := v.Image()
		center := img.RGBAAt(150, 18).A
		corner := img.RGBAAt(0, 0).A
		fractional := 0
		for y := 0; y < 13; y++ {
			for x := 0; x < 13; x++ {
				alpha := img.RGBAAt(x, y).A
				if alpha > corner && alpha < center {
					fractional++
				}
			}
		}
		if corner >= center/2 || fractional < 3 {
			t.Fatalf("%q rounded corner lacks alpha edge (corner=%d center=%d fractional=%d)", theme, corner, center, fractional)
		}
		t.Logf("%q corner: alpha %d to %d, %d intermediate-alpha pixels", theme, corner, center, fractional)
	}
}
