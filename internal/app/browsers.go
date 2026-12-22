package app

import (
	"errors"
	"os/exec"
)

// ChromiumBrowser is an installed Chromium-based browser the extension can
// be loaded into (unpacked, from its extensions page in developer mode).
type ChromiumBrowser struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Page is the browser's own extensions page ("edge://extensions").
	Page    string `json:"page"`
	Default bool   `json:"default"`
	exe     string
}

// OpenExtensionsPage opens a browser on its extensions page. A browser only
// opens its internal pages when started with one, not through a link.
func (s *AppService) OpenExtensionsPage(id string) error {
	for _, b := range s.ChromiumBrowsers() {
		if b.ID == id {
			return exec.Command(b.exe, b.Page).Start()
		}
	}
	return errors.New("browser not found")
}

// OpenLinkIn opens the pending connection link in a chosen browser, started
// directly with the link: the extension may live in a browser other than the
// default one, and opening through the default handler failed silently.
func (s *AppService) OpenLinkIn(id string) error {
	link := s.BrowserLinkState().URL
	if link == "" {
		return errors.New("no connection is waiting; press Connect again")
	}
	for _, b := range s.ChromiumBrowsers() {
		if b.ID == id {
			if err := exec.Command(b.exe, link).Start(); err != nil {
				return err
			}
			s.armExtensionWait()
			return nil
		}
	}
	return errors.New("browser not found")
}

// OpenBrowserExtensionFolder writes the extension out and shows its folder,
// which is what "Load unpacked" asks for.
func (s *AppService) OpenBrowserExtensionFolder() (string, error) {
	dir, err := s.PrepareBrowserExtension()
	if err != nil {
		return "", err
	}
	return dir, openFolder(dir)
}
