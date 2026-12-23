// Command pob makes internal/pob/assets/pob.zip from a checkout of Path of
// Building Community (PoE2), the version below: only the files the build
// comparison runs (Lua code, data, LuaJIT runtime, licence), with fixed dates
// so the same version always gives the same archive.
//
//	git clone --depth 1 --branch $(go run ./build/pob -tag) https://github.com/PathOfBuildingCommunity/PathOfBuilding-PoE2 pob-src
//	go run ./build/pob -from pob-src
package main

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// The Path of Building version built into the app. To move to a new one:
// change both, make the archive, run the pob package's tests.
const (
	tag    = "v0.27.0"
	commit = "fe64d19f40608af7595d4a737441c7651aa33e2f"
)

var runtimeFiles = map[string]bool{
	"runtime/lua51.dll": true, "runtime/lua-utf8.dll": true, "runtime/lzip.dll": true,
	"runtime/zlib1.dll": true, "runtime/socket.dll": true,
}

// wanted reports whether a file of the checkout (slash path) goes in.
func wanted(name string) bool {
	switch {
	case name == "LICENSE.md" || name == "manifest.xml" || runtimeFiles[name]:
		return true
	case strings.HasPrefix(name, "runtime/lua/"):
		return true
	case strings.HasPrefix(name, "src/"):
		if strings.HasPrefix(name, "src/Export/") { // the game data exporter
			return false
		}
		switch strings.ToLower(filepath.Ext(name)) {
		case ".png", ".jpg", ".webp", ".zst", ".tga", ".dds": // art for PoB's own window
			return false
		}
		return true
	}
	return false
}

func main() {
	from := flag.String("from", "", "Path of Building (PoE2) checkout")
	out := flag.String("out", filepath.FromSlash("internal/pob/assets/pob.zip"), "archive to write")
	printTag := flag.Bool("tag", false, "print the version's tag (for cloning it) and stop")
	flag.Parse()
	if *printTag {
		fmt.Println(tag)
		return
	}
	if *from == "" {
		log.Fatal("give -from <checkout of " + tag + ">")
	}
	if err := check(*from); err != nil {
		log.Fatal(err)
	}
	var names []string
	err := filepath.WalkDir(*from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(*from, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if wanted(rel) {
			names = append(names, rel)
		}
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	sort.Strings(names)
	if len(names) < 500 || !contains(names, "src/HeadlessWrapper.lua") || !contains(names, "runtime/lua51.dll") {
		log.Fatalf("%d files, HeadlessWrapper.lua or lua51.dll missing: not a full checkout?", len(names))
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	zw.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, flate.BestCompression) })
	when := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	raw := 0
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join(*from, filepath.FromSlash(n)))
		if err != nil {
			log.Fatal(err)
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate, Modified: when})
		if err != nil {
			log.Fatal(err)
		}
		w.Write(b)
		raw += len(b)
	}
	if err := zw.Close(); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, buf.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s: Path of Building %s, %d files, %.1f MB -> %.1f MB\n", *out, tag, len(names), float64(raw)/1e6, float64(buf.Len())/1e6)
}

var manifestVersion = regexp.MustCompile(`<Version number="([^"]+)"`)

// check makes sure the checkout is the pinned version.
func check(dir string) error {
	b, err := os.ReadFile(filepath.Join(dir, "manifest.xml"))
	if err != nil {
		return err
	}
	m := manifestVersion.FindSubmatch(b)
	if m == nil || "v"+string(m[1]) != tag {
		return fmt.Errorf("manifest.xml is not %s", tag)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		head, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
		if err != nil {
			return fmt.Errorf("git rev-parse: %w", err)
		}
		if got := strings.TrimSpace(string(head)); got != commit {
			return fmt.Errorf("checkout is at %s, want %s (%s)", got, commit, tag)
		}
	}
	return nil
}

func contains(list []string, s string) bool {
	i := sort.SearchStrings(list, s)
	return i < len(list) && list[i] == s
}
