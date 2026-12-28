//go:build (windows || linux) && amd64

package main

import (
	_ "embed"
	"os"
	"vinyl/tools/transitionmodels/engine"
)

//go:embed MODEL-NOTICES.txt
var notices string

func main() { os.Exit(engine.Run(os.Args[1:], os.Stdout, notices)) }
