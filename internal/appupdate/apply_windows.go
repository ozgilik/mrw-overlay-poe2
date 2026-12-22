//go:build windows

package appupdate

import (
	"path/filepath"
	"strings"
)

// validUpdateTarget reports whether target is an application executable the
// staged helper may replace on this platform.
func validUpdateTarget(target, staged string) bool {
	return !strings.EqualFold(target, staged) && strings.EqualFold(filepath.Ext(target), ".exe")
}
