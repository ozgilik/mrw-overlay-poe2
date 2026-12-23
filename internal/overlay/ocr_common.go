package overlay

import (
	"errors"
	"image"
	"slices"
	"strings"
)

// ReadGameText captures the game window and returns the text lines the
// recognizer finds on it, in screen pixels, with the cursor position.
func ReadGameText() ([]OcrLine, int, int, error) {
	area, ok := GameClient()
	if !ok {
		return nil, 0, 0, errors.New("game window not found")
	}
	if area.Empty() {
		return nil, 0, 0, errors.New("game window has no area")
	}
	pixels, err := captureScreen(area)
	if err != nil {
		return nil, 0, 0, err
	}
	lines, err := recognizeLines(pixels, area.Dx(), area.Dy())
	if err != nil {
		return nil, 0, 0, err
	}
	for i := range lines {
		lines[i].X += float64(area.Min.X)
		lines[i].Y += float64(area.Min.Y)
	}
	cx, cy, _ := CursorPosition()
	return lines, cx, cy, nil
}

// recognizeLines reads text off a BGRA image; tests may swap the engine.
var recognizeLines = recognize

// ocrLanguage is the recognizer tried first: the game's language (item
// names in English unless the game runs in another language); without that
// language pack the Windows display language's is used.
var ocrLanguage = "en-US"

// SetOCRLanguage picks the recognizer for the game's language (a BCP-47 tag
// such as "de-DE"; "" for English).
func SetOCRLanguage(tag string) {
	if tag == "" {
		tag = "en-US"
	}
	ocrLanguage = tag
}

// recognizeRGBA reads text off a picture.
func recognizeRGBA(img *image.RGBA) ([]OcrLine, error) {
	b := img.Bounds()
	if b.Empty() {
		return nil, nil
	}
	pixels := make([]byte, b.Dx()*b.Dy()*4)
	for y := 0; y < b.Dy(); y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+b.Dx()*4]
		out := pixels[y*b.Dx()*4:]
		for i := 0; i+3 < len(row); i += 4 {
			out[i], out[i+1], out[i+2], out[i+3] = row[i+2], row[i+1], row[i], 255
		}
	}
	return recognizeLines(pixels, b.Dx(), b.Dy())
}

// ocrFallback lets a missing language pack fall back to the display
// language's (off only to probe which packs exist).
var ocrFallback = true

func ocrTagForms(tag string) []string {
	forms := []string{tag}
	if tag == "zh-TW" {
		// The Traditional Chinese recognizer takes rows that end alike for
		// vertical text ("3x 神聖石" over "2x 神聖石" read "聖 聖 聖"); the
		// Simplified one reads the same rows across, Traditional characters
		// included, so it goes first when Windows has it.
		forms = []string{"zh-Hans-CN", "zh-CN", "zh-Hans", tag, "zh-Hant-TW", "zh-Hant"}
	}
	if i := strings.IndexByte(tag, '-'); i > 0 {
		forms = append(forms, tag[:i])
	}
	return forms
}

// runePanelWidths are the shares of the game's width read for the Runeshape
// panel, which keeps to the left (at 4K its rows end at 28%). The recognizer
// is not steady: it now and then returns nothing at all for an image it
// reads at a slightly different size, or drops a row, so several widths are
// read and their rows merged (two were not always enough for Japanese).
var runePanelWidths = []float64{0.5, 0.6, 0.7}

// ReadGamePanels captures the left of the game window once and reads it for
// the Well of Souls window, which stays within that part even centred, and
// failing that for Expedition's Runeshape Combinations panel. It returns the
// client area's place on the screen. No panel on screen is no error: the
// result comes back empty, with the picture read. copied, when not nil, is
// called as soon as the screen has been copied, before it is read. first,
// when not nil, is shown the picture and the client area's height before any
// text is read in it; when it returns true none is, and the result is empty
// but for the picture.
func ReadGamePanels(currencyNames []string, copied func(), first func(shot *image.RGBA, height int) bool) (GamePanels, image.Rectangle, error) {
	client, ok := GameClient()
	if !ok {
		return GamePanels{}, image.Rectangle{}, errors.New("game window not found")
	}
	if client.Empty() {
		return GamePanels{}, image.Rectangle{}, errors.New("game window has no area")
	}
	w, h := client.Dx(), client.Dy()
	captured := int(float64(w) * runePanelWidths[len(runePanelWidths)-1])
	shot := image.Rect(client.Min.X, client.Min.Y, client.Min.X+captured, client.Max.Y)
	pixels, err := captureScreen(shot)
	if copied != nil {
		copied()
	}
	if err != nil {
		return GamePanels{}, client, err
	}
	img := image.NewRGBA(image.Rect(0, 0, captured, h))
	// The screen copy is BGRA; the picture wants RGBA.
	for i := 0; i+3 < len(pixels) && i+3 < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = pixels[i+2], pixels[i+1], pixels[i], 255
	}
	if first != nil && first(img, h) {
		return GamePanels{Shot: img}, client, nil
	}
	panels, err := readGamePanels(pixels, captured, w, h, currencyNames)
	if err == nil && !panels.IsWell && len(panels.Runes) == 0 {
		panels.Shot = img
	}
	return panels, client, err
}

func readGamePanels(pixels []byte, captured, w, h int, currencyNames []string) (GamePanels, error) {
	widest, err := recognizeLines(pixels, captured, h)
	if err != nil {
		return GamePanels{}, err
	}
	well, ok := FindWellOfSouls(widest, float64(w))
	if !ok {
		// The title without its button: the button's bold text is not read
		// at every size (Traditional Chinese at 4K), so it is looked for
		// again in the window alone, smaller and larger.
		if title, found := wellTitle(widest); found {
			button, found := readWellButton(pixels, captured, h, title, float64(w))
			if !found {
				button, found = wellButtonAt(widest, title, float64(w), float64(h))
			}
			if found {
				widest = append(slices.Clone(widest), button)
				well, ok = FindWellOfSouls(widest, float64(w))
			}
		}
	}
	if ok {
		if ocrLanguage != "en-US" && len(well.Options) > 0 {
			well = rereadWell(pixels, captured, h, well, widest, float64(w))
		}
		return GamePanels{Well: well, IsWell: true}, nil
	}
	rows, err := readRunePanelWith(pixels, captured, w, h, currencyNames, widest)
	return GamePanels{Runes: rows, Lines: widest}, err
}

// wellWindowDown is how far the window's button is below its title, in
// heights of the game's picture (0.5 measured), with room to spare.
const wellWindowDown = 0.58

// readWellButton looks for the window's button under its title in the
// window's own part of the picture, read smaller and larger.
func readWellButton(pixels []byte, captured, h int, title OcrLine, width float64) (OcrLine, bool) {
	cx := title.X + title.W/2
	x0, x1 := max(0, int(cx-0.2*width)), min(captured, int(cx+0.2*width))
	y0, y1 := max(0, int(title.Y+title.H)), min(h, int(title.Y+wellWindowDown*float64(h)))
	if x1-x0 < 16 || y1-y0 < 16 {
		return OcrLine{}, false
	}
	crop := cropPixels(pixels, captured, x0, y0, x1, y1)
	for _, scale := range []float64{0.75, 1.5} {
		scaled, sw, sh := scaleBGRA(crop, x1-x0, scale)
		if scaled == nil {
			continue
		}
		lines, err := recognizeLines(scaled, sw, sh)
		if err != nil {
			continue
		}
		for _, l := range lines {
			if isWellButton(l.Text) {
				l.X, l.Y, l.W, l.H = l.X/scale+float64(x0), l.Y/scale+float64(y0), l.W/scale, l.H/scale
				return l, true
			}
		}
	}
	return OcrLine{}, false
}

// wellRereadScales are the sizes the modifiers are read at again. One read
// is not enough outside English: at 4K the French recognizer drops a line's
// number at one size and place and reads it at another, and the Korean one
// reads "17%" as "170%" now and then.
var wellRereadScales = []float64{1.5, 2, 1.25}

// rereadWell reads the offered modifiers again, at other sizes and with the
// underlines of their keywords painted over (see eraseUnderlines); English
// reads well as it is. Every read that finds the same number of modifiers
// adds its text of each to the modifier's Reads.
func rereadWell(pixels []byte, captured, h int, well WellPanel, lines []OcrLine, width float64) WellPanel {
	x0, x1 := max(0, int(well.mid-0.2*width)), min(captured, int(well.mid+0.2*width))
	y0, y1 := max(0, int(well.top)), min(h, int(well.bottom))
	if x1-x0 < 16 || y1-y0 < 16 {
		return well
	}
	crop := slices.Clone(cropPixels(pixels, captured, x0, y0, x1, y1))
	var inside []OcrLine
	for _, l := range well.offered(lines, width) {
		l.X, l.Y = l.X-float64(x0), l.Y-float64(y0)
		inside = append(inside, l)
	}
	eraseUnderlines(crop, x1-x0, inside)
	for i := range well.Options {
		well.Options[i].Reads = []string{well.Options[i].Text}
	}
	for _, scale := range wellRereadScales {
		scaled, sw, sh := scaleBGRA(crop, x1-x0, scale)
		if scaled == nil {
			continue
		}
		again, err := recognizeLines(scaled, sw, sh)
		if err != nil {
			continue
		}
		for i, l := range again {
			again[i].X, again[i].Y = l.X/scale+float64(x0), l.Y/scale+float64(y0)
			again[i].W, again[i].H = l.W/scale, l.H/scale
		}
		options := wellOptions(well.offered(again, width))
		if len(options) != len(well.Options) {
			continue
		}
		for i, o := range options {
			first := &well.Options[i]
			first.Reads = append(first.Reads, o.Text)
			// A word the first read dropped makes its box too small.
			right, bottom := max(first.X+first.W, o.X+o.W), max(first.Y+first.H, o.Y+o.H)
			first.X, first.Y = min(first.X, o.X), min(first.Y, o.Y)
			first.W, first.H = right-first.X, bottom-first.Y
			well.Right = max(well.Right, right+first.LineH/2)
		}
	}
	return well
}

// readRunePanel reads the panel off the captured left part of the game
// (captured pixels wide; w×h is the whole client area).
func readRunePanel(pixels []byte, captured, w, h int, currencyNames []string) ([]RuneRow, error) {
	return readRunePanelWith(pixels, captured, w, h, currencyNames, nil)
}

// readRunePanelWith is readRunePanel with the lines of the whole captured
// part already read (nil when not).
func readRunePanelWith(pixels []byte, captured, w, h int, currencyNames []string, widest []OcrLine) ([]RuneRow, error) {
	names := nameKeys(currencyNames)
	var rows []RuneRow
	for _, share := range runePanelWidths {
		width := min(captured, int(float64(w)*share))
		lines := widest
		if width != captured || widest == nil {
			var err error
			if lines, err = recognizeLines(cropPixels(pixels, captured, 0, 0, width, h), width, h); err != nil {
				return nil, err
			}
		}
		if found, ok := FindRunePanel(lines, currencyNames); ok {
			rows = mergeRunePanels(rows, found)
		}
	}
	for i := range rows {
		if rows[i].CountRead && rows[i].Name != "" {
			continue
		}
		for _, b := range recountBoxes(rows[i], rows) {
			x0, y0, x1, y1 := b[0], b[1], min(b[2], captured), min(b[3], h)
			if x1-x0 < 8 || y1-y0 < 8 {
				continue
			}
			if lines, err := recognizeLines(cropPixels(pixels, captured, x0, y0, x1, y1), x1-x0, y1-y0); err == nil {
				if recountFrom(&rows[i], ownLines(lines, float64(y0), i, rows), names); rows[i].CountRead && rows[i].Name != "" {
					break
				}
			}
		}
	}
	return rows, nil
}

// cropPixels copies a rectangle out of top-down BGRA pixels of the given
// width.
func cropPixels(pixels []byte, width, x0, y0, x1, y1 int) []byte {
	if x0 == 0 && y0 == 0 && x1 == width && y1*width*4 == len(pixels) {
		return pixels
	}
	out := make([]byte, 0, (x1-x0)*(y1-y0)*4)
	for y := y0; y < y1; y++ {
		out = append(out, pixels[(y*width+x0)*4:(y*width+x1)*4]...)
	}
	return out
}
