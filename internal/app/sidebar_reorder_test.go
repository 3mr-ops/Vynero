package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Dragging to second place previews before release, persists without navigating,
// and still works with a hidden shortcut, compact rail and right-to-left layout.
func TestSidebarDestinationDragToSlot(t *testing.T) {
	testLanguage(t, "en")
	for _, compact := range []bool{false, true} {
		dir := t.TempDir()
		for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "APPDATA", "LOCALAPPDATA"} {
			t.Setenv(k, dir)
		}
		a := newTestApp()
		a.settings = loadSettings()
		a.settings.HiddenSidebar = []string{"daily"}
		a.settings.SidebarCollapsed = compact
		w := 244
		if compact {
			w = 56
		}
		v := ui.NewTester(func(c *ui.Context) { ui.Column(c).FillWidth().Children(func() { a.browseDestinations(c) }) }, w, 600)
		if compact {
			v.SetDirection(ui.RightToLeft)
		}
		v.Frame()
		v.Frame()
		v.Advance(time.Second)
		pos := func(label string) (float32, float32) {
			r, ok := v.AccessByRole(ui.RoleButton, label)
			if !ok {
				t.Fatalf("missing nav button %q", label)
			}
			return r.Bounds.X + r.Bounds.W/2, r.Bounds.Y + r.Bounds.H/2
		}
		x, y := pos("Friends")
		xx, yy := pos("Charts")
		v.Press(x, y)
		v.Move(x, y-8)
		v.Frame()
		v.Move(xx, yy)
		v.Frame()
		v.Advance(200 * time.Millisecond)
		v.Frame()
		_, preview := pos("Friends")
		if preview < yy-2 || preview > yy+2 || len(a.settings.SidebarOrder) != 0 {
			t.Fatalf("preview at %v not %v, premature order %v", preview, yy, a.settings.SidebarOrder)
		}
		v.Release(xx, yy)
		v.Frame()
		visible := a.sidebarVisibleDestinations()
		if len(visible) < 2 || visible[1].id != "friends" || len(a.history) != 0 || !slices.Equal(loadSettings().SidebarOrder, a.settings.SidebarOrder) || !slices.Contains(a.settings.SidebarOrder, "daily") {
			t.Fatalf("drop did not persist chosen slot without navigating: %+v", a.settings.SidebarOrder)
		}
	}
}

// A canceled drag never changes saved order and a subsequent click still navigates.
func TestSidebarDestinationCancelAndClick(t *testing.T) {
	testLanguage(t, "en")
	a := newTestApp()
	a.settings = defaultSettings()
	v := ui.NewTester(a.browseDestinations, 250, 450)
	v.Frame()
	v.Frame()
	get := func(s string) (float32, float32) {
		r, ok := v.AccessByRole(ui.RoleButton, s)
		if !ok {
			t.Fatalf("missing %s", s)
		}
		return r.Bounds.X + r.Bounds.W/2, r.Bounds.Y + r.Bounds.H/2
	}
	x, y := get("Made for you")
	xx, yy := get("Charts")
	v.Press(x, y)
	v.Move(xx, yy)
	v.Frame()
	v.Key(0, ui.KeyEscape)
	v.Frame()
	v.Release(xx, yy)
	v.Advance(time.Second)
	v.Frame()
	if len(a.settings.SidebarOrder) != 0 || len(a.history) != 0 {
		t.Fatalf("canceled drag changed navigation or order")
	}
	a.route = route{page: pageSettings}
	x, y = get("Made for you")
	v.Press(x, y)
	v.Move(x+1, y+1)
	v.Release(x+1, y+1)
	v.Frame()
	if a.route.page != pageHome || len(a.settings.SidebarOrder) != 0 {
		t.Fatalf("click wasn't preserved: route %v", a.route.page)
	}
}
