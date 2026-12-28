//go:build windows && amd64 && vynero_signed_release

package main

import (
	_ "embed"
	"os"
	"vinyl/internal/modelworkerflag"
	"vinyl/tools/transitionmodels/engine"
)

//go:embed tools/transitionmodels/MODEL-NOTICES.txt
var modelNotices string

func runModelWorkerIfRequested(args []string) {
	if len(args) > 0 && args[0] == modelworkerflag.Arg {
		os.Exit(engine.Run(args[1:], os.Stdout, modelNotices))
	}
}
