//go:build windows && amd64 && vynero_signed_release

package app

import "vinyl/internal/modelworkerflag"

// Use the exact running image, never a sibling binary or a PATH lookup.
// The child still runs in the existing cancellation/containment job.
func modelWorkerCommand(exe string, args []string) (string, []string) {
	return exe, append([]string{modelworkerflag.Arg}, args...)
}
