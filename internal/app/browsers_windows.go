//go:build windows

package app

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

var chromiumCandidates = []struct {
	id, name, exe, page, progID string
}{
	{"edge", "Microsoft Edge", "msedge.exe", "edge://extensions", "MSEdgeHTM"},
	{"chrome", "Google Chrome", "chrome.exe", "chrome://extensions", "ChromeHTML"},
	{"brave", "Brave", "brave.exe", "brave://extensions", "BraveHTML"},
	{"opera", "Opera", "opera.exe", "opera://extensions", "OperaStable"},
	{"vivaldi", "Vivaldi", "vivaldi.exe", "vivaldi://extensions", "VivaldiHTM"},
}

// ChromiumBrowsers lists the Chromium browsers found through Windows' "App
// Paths" registration, the default browser marked.
func (s *AppService) ChromiumBrowsers() []ChromiumBrowser {
	defaultProgID := ""
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\Shell\Associations\UrlAssociations\https\UserChoice`, registry.QUERY_VALUE); err == nil {
		defaultProgID, _, _ = k.GetStringValue("ProgId")
		k.Close()
	}
	out := []ChromiumBrowser{}
	for _, c := range chromiumCandidates {
		exe := appPath(c.exe)
		if exe == "" {
			continue
		}
		out = append(out, ChromiumBrowser{ID: c.id, Name: c.name, Page: c.page, Default: strings.HasPrefix(defaultProgID, c.progID), exe: exe})
	}
	return out
}

func appPath(exe string) string {
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		k, err := registry.OpenKey(root, `Software\Microsoft\Windows\CurrentVersion\App Paths\`+exe, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		path, _, err := k.GetStringValue("")
		k.Close()
		path = strings.Trim(path, `"`)
		if err == nil && path != "" && filepath.IsAbs(path) {
			if _, statErr := os.Stat(path); statErr == nil {
				return path
			}
		}
	}
	return ""
}
