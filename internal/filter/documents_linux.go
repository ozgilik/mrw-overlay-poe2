//go:build linux

package filter

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// knownDocumentsDir asks the XDG user directories for Documents, wherever the
// user has moved it, and falls back to ~/Documents.
func knownDocumentsDir() string {
	home, _ := os.UserHomeDir()
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" && home != "" {
		config = filepath.Join(home, ".config")
	}
	if config != "" {
		if raw, err := os.ReadFile(filepath.Join(config, "user-dirs.dirs")); err == nil {
			for _, line := range strings.Split(string(raw), "\n") {
				line = strings.TrimSpace(line)
				if !strings.HasPrefix(line, "XDG_DOCUMENTS_DIR=") {
					continue
				}
				value := strings.Trim(strings.TrimPrefix(line, "XDG_DOCUMENTS_DIR="), `"`)
				value = strings.ReplaceAll(value, "$HOME", home)
				if value != "" && strings.HasPrefix(value, "/") {
					return filepath.Clean(value)
				}
			}
		}
	}
	if home == "" {
		return ""
	}
	return filepath.Join(home, "Documents")
}

// extraDocumentsDirs lists the Windows Documents folders inside Steam's
// Proton prefix for Path of Exile 2 (Steam app 2694490): under Proton the
// game reads and writes its config, filters and sounds there. The game's
// own client log stays in its install folder; only the Documents part maps
// to the prefix.
func extraDocumentsDirs() []string {
	const appID = "2694490"
	var out []string
	seen := map[string]bool{}
	add := func(base string) {
		if base == "" {
			return
		}
		p := filepath.Join(base, "steamapps", "compatdata", appID, "pfx", "drive_c", "users", "steamuser", "Documents")
		if seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	if prefix := os.Getenv("WINEPREFIX"); prefix != "" {
		p := filepath.Join(prefix, "drive_c", "users", "steamuser", "Documents")
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	home, _ := os.UserHomeDir()
	roots := []string{
		os.Getenv("STEAM_ROOT"),
		os.Getenv("STEAM_COMPAT_CLIENT_INSTALL_PATH"),
	}
	if home != "" {
		roots = append(roots,
			filepath.Join(home, ".local", "share", "Steam"),
			filepath.Join(home, ".steam", "steam"),
			filepath.Join(home, ".steam", "root"),
			filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"),
		)
	}
	for _, root := range roots {
		if root == "" {
			continue
		}
		add(root)
		addLibrariesFromVDF(root, add)
	}
	return out
}

var vdfPathRE = regexp.MustCompile(`"path"\s+"([^"]+)"`)

// addLibrariesFromVDF reads Steam's libraryfolders.vdf and adds the Documents
// folder of the game's prefix in every listed library too.
func addLibrariesFromVDF(steamRoot string, add func(string)) {
	raw, err := os.ReadFile(filepath.Join(steamRoot, "steamapps", "libraryfolders.vdf"))
	if err != nil {
		raw, err = os.ReadFile(filepath.Join(steamRoot, "config", "libraryfolders.vdf"))
	}
	if err != nil {
		return
	}
	for _, m := range vdfPathRE.FindAllStringSubmatch(string(raw), -1) {
		path := strings.ReplaceAll(m[1], `\\`, `\`)
		add(filepath.Clean(path))
	}
}
