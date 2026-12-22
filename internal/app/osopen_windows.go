//go:build windows

package app

import "os/exec"

func openURL(url string) error {
	return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()
}
func openFolder(path string) error { return exec.Command("explorer.exe", path).Start() }
