//go:build (windows || linux) && amd64

package engine

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
)

func storeNotices(dir, notices string) error {
	if strings.TrimSpace(notices) == "" {
		return errors.New("model license notice missing")
	}
	a := asset{file: "MODEL-NOTICES.txt", size: int64(len(notices)), hash: fmt.Sprintf("%x", sha256.Sum256([]byte(notices)))}
	if verified(dir, a) {
		return nil
	}
	return storeFile(dir, a, strings.NewReader(notices))
}
