//go:build !darwin && !windows

package player

import "testing"

func runTests(m *testing.M) int { return m.Run() }
