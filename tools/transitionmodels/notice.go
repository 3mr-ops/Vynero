//go:build (windows || linux) && amd64

package main

import (
	"crypto/sha256"
	_ "embed"
	"fmt"
	"strings"
)

//go:embed MODEL-NOTICES.txt
var notices string

func storeNotices(dir string) error {
	a := asset{file: "MODEL-NOTICES.txt", size: int64(len(notices)), hash: fmt.Sprintf("%x", sha256.Sum256([]byte(notices)))}
	if verified(dir, a) {
		return nil
	}
	return storeFile(dir, a, strings.NewReader(notices))
}
