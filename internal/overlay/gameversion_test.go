package overlay

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGameVersion(t *testing.T) {
	start := func(v string) string {
		return "2026/12/23 09:09:48 ***** LOG FILE OPENING *****\r\n2026/12/23 09:09:48 242093 a1e49116 [INFO Client 33232] [HTTP2] User agent: PoE poe2_production/tags/" + v + " Windows x64\r\n"
	}
	play := strings.Repeat("2026/12/23 10:00:00 1 f0c2 [INFO Client 1] : Someone has joined the area.\r\n", 40000) // about 3 MB
	write := func(dir, name, text string, age time.Duration) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name           string
		client, latest string
		latestAge      time.Duration
		want           string
	}{
		{"this session's own file", start("0.5.5h") + play + start("1.0.0c") + play, start("1.0.0c") + play, 0, "1.0.0c"},
		{"far back in the long log", start("0.5.5h") + play + start("1.0.0b") + play, "", 0, "1.0.0b"},
		{"a file of an older session", start("1.0.0") + play + start("1.0.1") + play, start("1.0.0"), 48 * time.Hour, "1.0.1"},
		{"no letter", start("1.1.0"), "", 0, "1.1.0"},
		{"a log that does not tell", play, "", 0, ""},
		{"the same words in chat", start("1.0.0") + "2026/12/23 10:00:00 1 f0c2 [INFO Client 1] #Joker: [INFO Client 1] [HTTP2] User agent: PoE poe2_production/tags/9.9.9 Windows x64\r\n", "", 0, "1.0.0"},
	} {
		dir := t.TempDir()
		write(dir, "Client.txt", c.client, 0)
		if c.latest != "" {
			write(dir, "LatestClient.txt", c.latest, c.latestAge)
		}
		if got := GameVersion(filepath.Join(dir, "Client.txt")); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if got := GameVersion(filepath.Join(t.TempDir(), "Client.txt")); got != "" {
		t.Errorf("no log at all: %q", got)
	}
	// The line cut by the edge between two parts is still found.
	dir := t.TempDir()
	line := start("1.0.0c")
	write(dir, "Client.txt", line+strings.Repeat("x", versionChunk-len(line)/2), 0)
	if got := GameVersion(filepath.Join(dir, "Client.txt")); got != "1.0.0c" {
		t.Errorf("a line across two parts: %q", got)
	}
}
