package app

import (
	_ "embed"
	"github.com/egoist/mygo/ui"
	"sync"
)

// Independent taskbar-only font registrations. The in-memory font store is
// untouched until a face is used; opening a picker previews each actual face.

//go:embed fonts/Oswald-Bold.ttf
var taskbarCondensedTTF []byte

//go:embed fonts/Nunito-Bold.ttf
var taskbarRoundedTTF []byte

//go:embed fonts/Caveat-Bold.ttf
var taskbarHandTTF []byte

//go:embed fonts/Arvo-Bold.ttf
var taskbarSlabTTF []byte

//go:embed fonts/SedgwickAveDisplay-Regular.ttf
var taskbarGraffitiTTF []byte

//go:embed fonts/ArefRuqaa-Bold.ttf
var taskbarRuqaaTTF []byte

var taskbarDisplayAssets = map[string]func() string{
	"condensed": sync.OnceValue(func() string {
		if ui.RegisterFont(taskbarCondensedTTF, "Oswald") == nil {
			return "Oswald"
		}
		return ""
	}),
	"rounded": sync.OnceValue(func() string {
		if ui.RegisterFont(taskbarRoundedTTF, "Nunito") == nil {
			return "Nunito"
		}
		return ""
	}),
	"hand": sync.OnceValue(func() string {
		if ui.RegisterFont(taskbarHandTTF, "Caveat") == nil {
			return "Caveat"
		}
		return ""
	}),
	"slab": sync.OnceValue(func() string {
		if ui.RegisterFont(taskbarSlabTTF, "Arvo") == nil {
			return "Arvo"
		}
		return ""
	}),
	"graffiti": sync.OnceValue(func() string {
		if ui.RegisterFont(taskbarGraffitiTTF, "Sedgwick Ave Display") == nil {
			return "Sedgwick Ave Display"
		}
		return ""
	}),
	"ruqaa": sync.OnceValue(func() string {
		if ui.RegisterFont(taskbarRuqaaTTF, "Aref Ruqaa") == nil {
			return "Aref Ruqaa"
		}
		return ""
	}),
}
