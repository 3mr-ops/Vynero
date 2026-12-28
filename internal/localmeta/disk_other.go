//go:build !windows && !linux && !darwin

package localmeta

// Unknown disk kinds must fail closed.
func localDisk(string) bool { return false }
