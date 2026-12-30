//go:build !windows && !darwin

package app

import (
	"context"
	"errors"
	"io/fs"
)

const bundledTranslationSupported = false

func runBundledTranslation(context.Context, fs.FS, func(string, bool)) {}
func prepareBundledTranslation(context.Context, fs.FS) error {
	return errors.New("offline translation is unavailable on this platform")
}
