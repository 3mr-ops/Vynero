package app

import (
	"slices"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/shazam"
)

// IDs are local layout preferences, independent of translations and route data.
type sidebarDestination struct {
	id, name string
	icon     *ui.SVG
	page     pageKind
	hideable bool
}

var sidebarDestinations = [...]sidebarDestination{
	{"home", "Made for you", iconHome, pageHome, false},
	{"daily", "Daily picks", iconDaily, pageDaily, true},
	{"charts", "Charts", iconCharts, pageCharts, true},
	{"browse", "Browse", iconBrowse, pageBrowse, true},
	{"recent", "Recently played", iconRecent, pageRecent, true},
	{"stats", "Listening stats", iconSpectrum, pageStats, false},
	{"friends", "Friends", iconUser, pageFriends, false},
	{"folders", "Playlist folders", folderIcon, pagePlaylistFolders, false},
	{"local", "Local files", folderIcon, pageLocalFiles, false},
	{"search", "Search results", iconSearch, pageSearch, false},
	{"song-id", "Song ID", iconListen, pageListen, true},
}

type sidebarNavDrag struct{ id string }

// Always merge the order with the full catalog, including absent/hidden
// shortcuts. A disabled device feature or an empty search must not erase
// the user's choice of where it should return.
func orderedSidebarDestinations(saved []string) []sidebarDestination {
	order := make([]sidebarDestination, 0, len(sidebarDestinations))
	var used [len(sidebarDestinations)]bool
	for _, id := range saved {
		for i, dest := range sidebarDestinations {
			if id == dest.id && !used[i] {
				order = append(order, dest)
				used[i] = true
				break
			}
		}
		if len(order) == len(used) {
			break
		}
	}
	for i, dest := range sidebarDestinations {
		if !used[i] {
			order = append(order, dest)
		}
	}
	return order
}
func (a *app) sidebarVisibleDestinations() []sidebarDestination {
	return slices.DeleteFunc(orderedSidebarDestinations(a.settings.SidebarOrder), func(d sidebarDestination) bool {
		return (d.hideable && slices.Contains(a.settings.HiddenSidebar, d.id)) ||
			(d.page == pageLocalFiles && !crossfadeHere) ||
			(d.page == pageSearch && a.searched == "") ||
			(d.page == pageListen && !shazam.CanRecord)
	})
}
func moveNavItem(order []sidebarDestination, from, to int) {
	item := order[from]
	if from < to {
		copy(order[from:to], order[from+1:to+1])
	} else {
		copy(order[to+1:from+1], order[to:from])
	}
	order[to] = item
}
func (a *app) moveSidebarDestination(from, to string) {
	if from == to {
		return
	}
	order := orderedSidebarDestinations(a.settings.SidebarOrder)
	i, j := -1, -1
	for k, d := range order {
		if d.id == from {
			i = k
		}
		if d.id == to {
			j = k
		}
	}
	if i < 0 || j < 0 {
		return
	}
	moveNavItem(order, i, j)
	saved := make([]string, len(order))
	for i, d := range order {
		saved[i] = d.id
	}
	a.settings.SidebarOrder = saved
	a.changed()
}
func (a *app) browseDestinations(c *ui.Context) {
	items := a.sidebarVisibleDestinations()
	if len(items) == 0 {
		return
	}
	gap := float32(4)
	if a.materialShell() {
		gap = 2
	} else if a.carbonActive() {
		gap = 1
	}
	col := ui.Column(c.Key("nav-order")).FillWidth().Shrink(0).Gap(gap)
	// Every destination in a given appearance has the same height. Use the
	// measured extent, not hardcoded row sizes, for scaled and compact rails.
	pitch := (col.Bounds().H + gap) / float32(len(items))
	drag, hover := ui.DragOver[sidebarNavDrag](col)
	drop, released := ui.Drop[sidebarNavDrag](col)
	if released {
		drag = drop
	}
	destination := -1
	if (hover || released) && pitch > 0 {
		_, y, _ := col.PointerPosition()
		to := max(0, min(len(items)-1, int((y+gap/2)/pitch)))
		from := slices.IndexFunc(items, func(d sidebarDestination) bool { return d.id == drag.id })
		if from >= 0 {
			if released {
				a.moveSidebarDestination(drag.id, items[to].id)
			} else {
				destination = to
			}
			moveNavItem(items, from, to)
		}
	}
	col.Children(func() {
		for i, item := range items {
			a.navItem(c, item, i, pitch, destination == i)
		}
	})
}
