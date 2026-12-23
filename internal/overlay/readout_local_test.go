//go:build windows

package overlay

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"poe2filter/internal/invscan"
)

// TestLocalReadout reads the experience figures off every picture of the
// bar's tooltip in the folder OVERLAY_READOUT (PNG files, as the app keeps
// them) and logs what the recognizer saw at each size.
func TestLocalReadout(t *testing.T) {
	dir := os.Getenv("OVERLAY_READOUT")
	if dir == "" {
		t.Skip("OVERLAY_READOUT not set")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.png"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no pictures in %s", dir)
	}
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		src, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(src.Bounds())
		draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
		// The pictures are of a 2160 pixel high client unless the name says
		// otherwise; the part kept is 6.5% of it.
		height := img.Bounds().Dy() * 1000 / 65
		t.Logf("%s", filepath.Base(path))
		ink := tooltipInk(img, img.Bounds())
		for _, scale := range readoutScales(height) {
			lines, err := recognizeRGBA(enlarge(ink, ink.Bounds(), scale))
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range readoutRows(lines) {
				t.Logf("  x%d  %q", scale, row)
			}
		}
		start := time.Now()
		e, ok := ReadExperience(img, img.Bounds(), height)
		t.Logf("  read %v in %d ms: %d of %d", ok, time.Since(start).Milliseconds(), e.Current, e.Next)
	}
}

// TestLocalGold reads the gold box off every picture in the folder
// OVERLAY_GOLD (PNG files of a GoldRect, named …_<gold>.png; 0: covered, not
// to be read).
func TestLocalGold(t *testing.T) {
	dir := os.Getenv("OVERLAY_GOLD")
	if dir == "" {
		t.Skip("OVERLAY_GOLD not set")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.png"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no pictures in %s", dir)
	}
	var spent time.Duration
	missed := 0
	for _, path := range files {
		name := strings.TrimSuffix(filepath.Base(path), ".png")
		want, err := strconv.ParseInt(name[strings.LastIndex(name, "_")+1:], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		src, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(src.Bounds())
		draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
		coins, figure := invscan.GoldParts(img.Bounds())
		// The box is five cells wide, a cell 4.87% of the game's height.
		height := int(float64(img.Bounds().Dx())/5/0.0487 + 0.5)
		start := time.Now()
		got, ok := ReadGold(img, coins, figure, height)
		spent += time.Since(start)
		switch {
		case ok && got != want:
			t.Errorf("%s: read %d", name, got)
		case !ok && want != 0:
			missed++
			t.Logf("%s: not read", name)
		}
	}
	t.Logf("%d pictures, %d not read, %d ms each", len(files), missed, spent.Milliseconds()/int64(len(files)))
}
