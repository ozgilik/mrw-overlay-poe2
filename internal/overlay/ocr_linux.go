//go:build linux

package overlay

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os/exec"
	"strconv"
	"strings"
	"sync"
)

var errOcrUnavailable = errors.New("tesseract is not installed")

// tesseractLanguages lists the trained languages tesseract has.
var tesseractLanguages = sync.OnceValue(func() map[string]bool {
	out := map[string]bool{}
	raw, err := exec.Command("tesseract", "--list-langs").CombinedOutput()
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.Contains(line, " ") || strings.HasPrefix(strings.ToLower(line), "list of") {
			continue
		}
		out[line] = true
	}
	return out
})

// tesseractCode maps a BCP-47 tag to tesseract's trained language names.
func tesseractCode(tag string) string {
	t := strings.ToLower(tag)
	switch {
	case strings.HasPrefix(t, "zh-hant") || t == "zh-tw" || t == "zh-hk":
		return "chi_tra"
	case strings.HasPrefix(t, "zh"):
		return "chi_sim"
	}
	if i := strings.IndexAny(t, "-_"); i > 0 {
		t = t[:i]
	}
	switch t {
	case "en":
		return "eng"
	case "de":
		return "deu"
	case "fr":
		return "fra"
	case "es":
		return "spa"
	case "pt":
		return "por"
	case "ru":
		return "rus"
	case "ja":
		return "jpn"
	case "ko":
		return "kor"
	case "th":
		return "tha"
	case "it":
		return "ita"
	case "pl":
		return "pol"
	case "tr":
		return "tur"
	}
	return t
}

// ocrLanguageCode picks the tesseract language for the current OCR language,
// falling back to English when the game's language pack is not installed.
func ocrLanguageCode() string {
	langs := tesseractLanguages()
	for _, tag := range ocrTagForms(ocrLanguage) {
		// Only exact BCP-47 forms map well; a bare prefix is handled too.
		code := tesseractCode(tag)
		if langs[code] {
			return code
		}
	}
	if !ocrFallback {
		return ""
	}
	return "eng"
}

// OCRLanguageInstalled tells whether the tesseract language pack for a
// language (a tag of OCRTags) is installed.
func OCRLanguageInstalled(tag string) bool {
	langs := tesseractLanguages()
	if len(langs) == 0 {
		return false
	}
	for _, form := range ocrTagForms(tag) {
		if langs[tesseractCode(form)] {
			return true
		}
	}
	return false
}

// recognize runs tesseract on a BGRA image and returns its lines.
func recognize(pixels []byte, w, h int) ([]OcrLine, error) {
	if w <= 0 || h <= 0 || len(pixels) < w*h*4 {
		return nil, errors.New("empty image")
	}
	lang := ocrLanguageCode()
	if lang == "" {
		return nil, errOcrUnavailable
	}
	img := bgraToNRGBA(pixels, w, h)
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		return nil, err
	}
	cmd := exec.Command("tesseract", "stdin", "stdout", "-l", lang, "--psm", "11", "tsv")
	cmd.Stdin = bytes.NewReader(pngBuf.Bytes())
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, errOcrUnavailable
		}
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, errors.New("tesseract: " + msg)
	}
	return parseTSV(out.String()), nil
}

// bgraToNRGBA converts top-down opaque BGRA pixels to an image for PNG
// encoding.
func bgraToNRGBA(pixels []byte, w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		src := pixels[y*w*4 : (y+1)*w*4]
		dst := img.Pix[y*w*4 : (y+1)*w*4]
		for i := 0; i+3 < len(src); i += 4 {
			dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], 255
		}
	}
	return img
}

func parseTSV(data string) []OcrLine {
	type row struct {
		block, par, line, word int
		left, top, w, h        float64
		conf                   float64
		text                   string
	}
	var rows []row
	lines := strings.Split(data, "\n")
	for i, raw := range lines {
		if i == 0 {
			continue
		}
		raw = strings.TrimRight(raw, "\r")
		if raw == "" {
			continue
		}
		cols := strings.Split(raw, "\t")
		if len(cols) < 12 {
			continue
		}
		level, _ := strconv.Atoi(cols[0])
		if level != 5 {
			continue
		}
		text := strings.TrimSpace(strings.Join(cols[11:], "\t"))
		if text == "" {
			continue
		}
		block, _ := strconv.Atoi(cols[2])
		par, _ := strconv.Atoi(cols[3])
		line, _ := strconv.Atoi(cols[4])
		word, _ := strconv.Atoi(cols[5])
		left, _ := strconv.ParseFloat(cols[6], 64)
		top, _ := strconv.ParseFloat(cols[7], 64)
		w, _ := strconv.ParseFloat(cols[8], 64)
		h, _ := strconv.ParseFloat(cols[9], 64)
		conf, _ := strconv.ParseFloat(cols[10], 64)
		if conf < 0 {
			continue
		}
		rows = append(rows, row{block, par, line, word, left, top, w, h, conf, text})
	}
	out := make([]OcrLine, 0, len(rows)/2+1)
	var cur *OcrLine
	var key [3]int
	var first bool
	var parts []string
	var x2, y2, right float64
	flush := func() {
		if cur != nil {
			cur.Text = strings.Join(parts, " ")
			cur.X = cur.X
			cur.W = x2 - cur.X
			cur.H = y2 - cur.Y
			cur.TextRight = right
			out = append(out, *cur)
		}
		cur, parts, first, right = nil, nil, true, 0
	}
	for _, r := range rows {
		k := [3]int{r.block, r.par, r.line}
		if cur != nil && k != key {
			flush()
		}
		if cur == nil {
			cur = &OcrLine{X: r.left, Y: r.top}
			key = k
		}
		parts = append(parts, r.text)
		if first {
			cur.X, cur.Y, x2, y2, first = r.left, r.top, r.left+r.w, r.top+r.h, false
		} else {
			cur.X = min(cur.X, r.left)
			cur.Y = min(cur.Y, r.top)
			x2 = max(x2, r.left+r.w)
			y2 = max(y2, r.top+r.h)
		}
		if isRealWord(r.text) {
			right = max(right, r.left+r.w)
		}
	}
	flush()
	return out
}
