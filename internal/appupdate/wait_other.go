//go:build !windows

package appupdate

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"syscall"
	"time"
)

func waitForProcess(pid int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err != nil {
			return nil
		}
		if runtime.GOOS == "linux" && processIsZombie(pid) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for process %d to close", pid)
}

// processIsZombie reports whether pid has already exited but has not been
// reaped yet by its parent: kill(pid, 0) still succeeds for a zombie.
func processIsZombie(pid int) bool {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	text := string(data)
	i := strings.LastIndexByte(text, ')')
	return i >= 0 && len(text) > i+2 && text[i+2] == 'Z'
}
