//go:build !windows

package app

import (
	"context"
	"fmt"
)

func invokeModelPack(ctx context.Context, action, pack string) (modelReport, error) {
	return modelReport{}, fmt.Errorf("model packs are not built for this platform")
}
