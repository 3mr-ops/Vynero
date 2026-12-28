package app

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var winPlaySound = windows.NewLazySystemDLL("winmm.dll").NewProc("PlaySoundW")

func localPreviewDisk(path string) bool {
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		path = filepath.Dir(path)
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	vol := filepath.VolumeName(real)
	if len(vol) != 2 || vol[1] != ':' || strings.Contains(real[2:], ":") {
		return false
	}
	root, err := windows.UTF16PtrFromString(vol + `\`)
	if err != nil {
		return false
	}
	drive := windows.GetDriveType(root)
	return drive == 2 || drive == 3 || drive == 6
}

// Private output only: play the already validated, short WAV from pinned
// memory with the listener's ordinary volume. This never touches the
// provider's renderer or queue. WinMM uses the default audio device.
func playLocalPreviewWAV(data []byte, volume float64) (func(), error) {
	if _, err := checkLocalPreviewWAV(data); err != nil {
		return nil, err
	}
	if math.IsNaN(volume) {
		volume = 0
	}
	volume = max(0, min(1, volume))
	b := append([]byte(nil), data...)
	for i := 44; i < len(b); i += 2 {
		s := int16(binary.LittleEndian.Uint16(b[i : i+2]))
		binary.LittleEndian.PutUint16(b[i:i+2], uint16(int16(float64(s)*volume)))
	}
	var pin runtime.Pinner
	pin.Pin(&b[0])
	const flags = 0x1 | 0x2 | 0x4 // SND_ASYNC, SND_NODEFAULT, SND_MEMORY
	ok, _, _ := winPlaySound.Call(uintptr(unsafe.Pointer(&b[0])), 0, flags)
	if ok == 0 {
		pin.Unpin()
		return nil, errors.New("Windows WAV playback could not start")
	}
	active := true
	return func() {
		if active {
			winPlaySound.Call(0, 0, 0)
			pin.Unpin()
			active = false
			runtime.KeepAlive(b)
		}
	}, nil
}
