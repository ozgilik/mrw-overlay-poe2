//go:build !windows

package app

import "os/exec"

func openURL(url string) error     { return exec.Command("xdg-open", url).Start() }
func openFolder(path string) error { return exec.Command("xdg-open", path).Start() }
