package overlay

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// The client names its own version in its log at every start, the way the
// patch notes do:
//
//	<date> <time> <n> <id> [INFO Client 1] [HTTP2] User agent: PoE poe2_production/tags/1.0.0c Windows x64
//
// The start of the line belongs to it: the same words in a chat message come
// after a name.
var gameVersionRE = regexp.MustCompile(`(?m)^[0-9/]+ [0-9:]+ [0-9]+ [0-9a-f]+ \[\w+ Client [0-9]+\] \[HTTP2\] User agent: PoE \w+/tags/([0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}[a-z]?)\b`)

const (
	// The line comes within the first lines of a session.
	versionHead = 256 << 10
	// How far back in Client.txt the last start is looked for.
	versionBack  = 64 << 20
	versionChunk = 1 << 20
)

// GameVersion is the version of the game last started ("1.0.0c"), "" when the
// log beside Client.txt does not tell. Nothing else is taken from the log.
func GameVersion(clientTxt string) string {
	// LatestClient.txt has the current session alone, from its start. One
	// that Client.txt has gone on without is an old one.
	latest := filepath.Join(filepath.Dir(clientTxt), "LatestClient.txt")
	li, lerr := os.Stat(latest)
	ci, cerr := os.Stat(clientTxt)
	if lerr == nil && (cerr != nil || ci.ModTime().Sub(li.ModTime()) < time.Hour) {
		if v := lastVersion(readPart(latest, 0, versionHead)); v != "" {
			return v
		}
	}
	if cerr != nil {
		return ""
	}
	// Else the last start in Client.txt, looked for from its end. The parts
	// overlap, so that no line is cut in two for good.
	const overlap = 1 << 10
	for end := ci.Size(); end > 0 && ci.Size()-end < versionBack; end -= versionChunk {
		start := max(end-versionChunk, 0)
		if v := lastVersion(readPart(clientTxt, start, end-start+overlap)); v != "" {
			return v
		}
	}
	return ""
}

func lastVersion(data []byte) string {
	all := gameVersionRE.FindAllSubmatch(data, -1)
	if len(all) == 0 {
		return ""
	}
	return string(all[len(all)-1][1])
}

func readPart(path string, from, n int64) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	data, _ := io.ReadAll(io.NewSectionReader(f, from, n))
	return data
}
