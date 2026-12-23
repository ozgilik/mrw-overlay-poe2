//go:build !windows

package overlay

func WindowBrush(uintptr) uintptr      { return 0 }
func FreeWindowBrush(uintptr, uintptr) {}
func FollowSystemTheme(uintptr)        {}
