//go:build linux

package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Startup uses an XDG autostart entry, which every Linux desktop reads at
// login.
func Startup(change *bool) (StartupStatus, error) {
	path, err := autostartPath()
	if err != nil {
		return StartupStatus{State: "unsupported"}, nil
	}
	status := StartupStatus{CanChange: true, State: "disabled"}
	if _, err := os.Stat(path); err == nil {
		status.Enabled, status.State = true, "enabled"
	}
	if change != nil && *change != status.Enabled {
		if *change {
			exe, err := os.Executable()
			if err != nil {
				return status, err
			}
			if resolved, err := filepath.EvalSymlinks(exe); err == nil {
				exe = resolved
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return status, err
			}
			entry := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=%s\nComment=%s\nExec=%s\nTerminal=false\nX-GNOME-Autostart-enabled=true\n",
				"MrW Overlay for POE 2", "Path of Exile 2 overlay, trade and filter helper", desktopExec(exe))
			if err := os.WriteFile(path, []byte(entry), 0o644); err != nil {
				return status, err
			}
		} else if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return status, err
		}
		status.Enabled = *change
		if status.Enabled {
			status.State = "enabled"
		} else {
			status.State = "disabled"
		}
	}
	return status, nil
}

func autostartPath() (string, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(config, "autostart", "mrw-overlay-poe2.desktop"), nil
}

// desktopExec quotes a path for the Exec key of a desktop entry.
func desktopExec(path string) string {
	if !strings.ContainsAny(path, " \t\n\"'\\>~|&;$*?#()`") {
		return path
	}
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", "$", "\\$").Replace(path)
	return `"` + escaped + `"`
}

// OpenStartupSettings opens the desktop's startup applications settings when
// it knows one.
func OpenStartupSettings() error {
	for _, cmd := range [][]string{
		{"gnome-session-properties"},
		{"kcmshell6", "kcm_autostart"},
		{"kcmshell5", "kcm_autostart"},
	} {
		if _, err := exec.LookPath(cmd[0]); err == nil {
			return exec.Command(cmd[0], cmd[1:]...).Start()
		}
	}
	return nil
}
