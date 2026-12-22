//go:build linux

package app

import (
	"os/exec"
	"strings"
)

var chromiumCandidates = []struct {
	id, name, page, progID string
	exes                   []string
}{
	{"chrome", "Google Chrome", "chrome://extensions", "google-chrome", []string{"google-chrome-stable", "google-chrome"}},
	{"chromium", "Chromium", "chrome://extensions", "chromium", []string{"chromium", "chromium-browser"}},
	{"brave", "Brave", "brave://extensions", "brave-browser", []string{"brave-browser", "brave"}},
	{"edge", "Microsoft Edge", "edge://extensions", "microsoft-edge", []string{"microsoft-edge-stable", "microsoft-edge"}},
	{"opera", "Opera", "opera://extensions", "opera", []string{"opera"}},
	{"vivaldi", "Vivaldi", "vivaldi://extensions", "vivaldi", []string{"vivaldi-stable", "vivaldi"}},
}

// ChromiumBrowsers lists the Chromium browsers installed on this machine,
// with the system default web browser marked.
func (s *AppService) ChromiumBrowsers() []ChromiumBrowser {
	defaultBrowser := ""
	if out, err := exec.Command("xdg-settings", "get", "default-web-browser").Output(); err == nil {
		defaultBrowser = strings.ToLower(strings.TrimSpace(string(out)))
	}
	out := []ChromiumBrowser{}
	for _, c := range chromiumCandidates {
		exe := ""
		for _, name := range c.exes {
			if p, err := exec.LookPath(name); err == nil {
				exe = p
				break
			}
		}
		if exe == "" {
			continue
		}
		out = append(out, ChromiumBrowser{ID: c.id, Name: c.name, Page: c.page, Default: strings.Contains(defaultBrowser, c.progID), exe: exe})
	}
	return out
}
