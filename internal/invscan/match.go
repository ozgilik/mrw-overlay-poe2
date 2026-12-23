package invscan

import (
	"image"
	"runtime"
	"sort"
	"sync"
)

// Entry is one item an icon stands for. Several share an icon: the three
// tiers of an orb (told apart by the II/III the game writes on them), the
// levels of an uncut gem.
type Entry struct {
	ID    string // trade id ("exalted", "greater-exalted-orb")
	Name  string // English name
	Group string // exchange section ("Currency", "Essences")
}

// Icon is an item picture as the trade site (or another source) serves it,
// transparent around the item.
type Icon struct {
	Key     string
	Entries []Entry
	Image   image.Image
}

// Result is what a filled cell shows.
type Result struct {
	// Icon indexes the matcher's icons; -1 when nothing matched well enough
	// (an item outside the list: gear, tablets, waystones).
	Icon    int
	Entries []Entry
	// Score is the shape match (normalized cross-correlation, 1 = same
	// picture), Color the colour signature's (1 = same), Margin how far the
	// pick is ahead of the next icon on their sum.
	Score, Color, Margin float64
	// Second is the runner-up icon (-1 when there is none).
	Second int
	// Around is how much of the cell around the icon's outline is the plain
	// blue ground (1 = all of it): an item of another outline shows there.
	Around float64
}

// Thresholds measured on inventories from 1080p to 4K: listed items scored
// 0.82–0.98, others (tablets, rings, waystones) 0.56 at most but for
// jewels, which come to 0.6 against a round dark icon with a blue glow.
const (
	minScore = 0.72
	// minAround is how much of the cell around the picked icon's outline
	// must be plain ground. Shape and colour are compared only where the
	// icon is, so an item with the icon's look in the middle and more
	// around it (a Sapphire against Emergent Protection: 0.33–0.38) would
	// pass on them alone; listed items measured 0.79–0.96.
	minAround = 0.6
	// colorWeight adds the colour signature to the shape score: essences
	// and liquids of one shape differ mainly in colour.
	colorWeight = 0.5
)

// Scales of the icon's frame to the cell: the trade site's icons fill
// about 95% of an inventory cell, poe2db's larger frames about 99%.
var fineScales = []float64{0.93, 0.95, 0.97, 0.99}

const (
	coarseCell = 40 // the cell's side in the first, rough pass
	coarseKeep = 12
	// fineReach is how far (pixels) the full-size pass looks around the
	// place the rough pass found.
	fineReach   = 4
	coarseScale = 0.95
)

// Matcher tells which icon a cell shows. One matcher serves one cell size,
// and is only that size and the templates it shares with the others.
type Matcher struct {
	*Templates
	cell int
}

// NewMatcher prepares the icons for cells of the given side in pixels.
func NewMatcher(icons []Icon, cell int) *Matcher { return NewTemplates(icons).Matcher(cell) }

// fit scales an icon's frame into an n×n template, keeping its aspect
// (centred), and masks the corners where the game writes numbers: the stack
// size top left, a gem's level or a tier's II/III bottom right.
func fit(src Img, n int) Img {
	w, h := n, n
	if src.W > src.H {
		h = max(1, n*src.H/src.W)
	} else if src.H > src.W {
		w = max(1, n*src.W/src.H)
	}
	r := src.Resize(w, h)
	out := newImg(n, n)
	out.Mask = make([]float32, n*n)
	ox, oy := (n-w)/2, (n-h)/2
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i, o := y*w+x, (oy+y)*n+ox+x
			copy(out.Pix[o*3:o*3+3], r.Pix[i*3:i*3+3])
			out.Mask[o] = r.Mask[i]
		}
	}
	maskCorners(out.Mask, n)
	return out
}

func maskCorners(mask []float32, n int) {
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if numberCorner(x, y, n) {
				mask[y*n+x] = 0
			}
		}
	}
}

// numberCorner tells whether (x, y) of an n×n cell lies where the game
// writes numbers: top left, bottom right.
func numberCorner(x, y, n int) bool {
	fy, fx := float64(y)/float64(n), float64(x)/float64(n)
	return (fy < 0.30 && fx < 0.45) || (fy >= 0.72 && fx >= 0.62)
}

// Pad is how much wider than a cell to cut each side of it: the grid is
// found to within a few pixels, and the icon is searched around.
func Pad(cell float64) int { return int(cell*0.08 + 0.5) }

// Classify tells which icon a cell shows; cell is the cell cut with Pad
// around it. Two passes: a rough shape match against every icon at a small
// size, which also finds where the icon sits, then the full-size match of
// the closest ones near that place at a few scales, with the colour of the
// matched pixels added.
func (m *Matcher) Classify(cell Img) Result {
	return m.classify(cell, minScore, minAround)
}

// classify is Classify with the least shape match and the least ground
// around the picture it takes for an answer.
func (m *Matcher) classify(cell Img, score, ground float64) Result {
	if len(m.icons) == 0 {
		return Result{Icon: -1}
	}
	f := float64(coarseCell) / float64(m.cell)
	small := cell.Resize(max(1, int(float64(cell.W)*f+0.5)), max(1, int(float64(cell.H)*f+0.5)))
	type cand struct {
		i     int
		score float64
		at    image.Point
	}
	rough := make([]cand, len(m.icons))
	for i := range m.icons {
		s, at := NCC(small, m.coarse[i])
		rough[i] = cand{i, s, at}
	}
	sort.Slice(rough, func(a, b int) bool { return rough[a].score > rough[b].score })
	rough = rough[:min(coarseKeep, len(rough))]

	type scored struct {
		i                           int
		shape, color, total, around float64
	}
	half := float64(m.coarse[0].W) / 2
	var all []scored
	for _, c := range rough {
		best := scored{i: c.i, shape: -1}
		// The icon's centre as the rough pass found it, in cell pixels.
		cx, cy := (float64(c.at.X)+half)/f, (float64(c.at.Y)+half)/f
		for _, sc := range fineScales {
			n := int(float64(m.cell)*sc + 0.5)
			if n > cell.W || n > cell.H {
				continue
			}
			t := m.at(c.i, n)
			x0, y0 := int(cx-float64(n)/2+0.5), int(cy-float64(n)/2+0.5)
			s, at := nccIn(cell, t, image.Rect(x0-fineReach, y0-fineReach, x0+fineReach+1, y0+fineReach+1))
			if s > best.shape {
				win := cell.crop(image.Rect(at.X, at.Y, at.X+n, at.Y+n))
				best.shape = s
				best.color = dot(hueHist(win, t.Mask), hueHist(t, t.Mask))
				best.around = around(win, t)
			}
		}
		best.total = best.shape + colorWeight*best.color
		all = append(all, best)
	}
	sort.Slice(all, func(a, b int) bool { return all[a].total > all[b].total })
	top := all[0]
	res := Result{Icon: top.i, Entries: m.icons[top.i].Entries, Score: top.shape, Color: top.color, Second: -1, Around: top.around}
	if len(all) > 1 {
		res.Margin = top.total - all[1].total
		res.Second = all[1].i
	}
	if top.shape < score || top.around < ground {
		res.Icon, res.Entries = -1, nil
	}
	return res
}

// An item that glows (a Perfect essence) hides much of its ground: less of
// it shows around the picture (0.46–0.78 measured, from one frame of the
// glow to the next) than minAround asks. Such a slot is taken when the
// picture itself matches well; a jewel around an icon's look (0.33–0.38
// around it) and an empty slot's faint picture (0) still are not. A guessed
// slot (see StashSlots) is one found by no ground at all, and passes on
// these terms only.
const (
	glowScore   = 0.88
	glowAround  = 0.4
	guessScore  = minScore + 0.1
	guessAround = glowAround
)

// Slot is a stash slot holding a listed item.
type Slot struct {
	Rect image.Rectangle
	Result
	Marks
}

// ReadSlots reads the slots StashSlots found (the first sure of them by
// their ground, the rest guessed), in parallel, and returns those holding a
// listed item with the numbers written on them. The matcher is one made for
// the slots' side.
func (m *Matcher) ReadSlots(pic Img, slots []image.Rectangle, sure int) []Slot {
	read := make([]Slot, len(slots))
	scans := make([][2]cornerScan, len(slots))
	parallel(len(slots), func(i int) {
		r := slots[i]
		pad := Pad(float64(r.Dx()))
		cell := pic.crop(r.Inset(-pad))
		res := Result{Icon: -1}
		switch {
		case i >= sure:
			res = m.classify(cell, guessScore, guessAround)
		case !Bare(pic, r):
			res = m.classify(cell, minScore, glowAround)
			if res.Icon >= 0 && res.Around < minAround && res.Score < glowScore {
				res.Icon, res.Entries = -1, nil
			}
		}
		read[i] = Slot{Rect: r, Result: res}
		if res.Icon >= 0 {
			scans[i][0], scans[i][1] = scanMarks(pic, r)
		}
	})
	var listed [][2]cornerScan
	for i, s := range read {
		if s.Icon >= 0 {
			listed = append(listed, scans[i])
		}
	}
	a := anchorsOf(listed)
	var out []Slot
	for i, s := range read {
		if s.Icon >= 0 {
			s.Marks = marksOf(scans[i][0], scans[i][1], a)
			out = append(out, s)
		}
	}
	return out
}

// around is the share of win outside the icon t's outline (and outside the
// corners the game writes numbers in) that shows the plain blue ground.
func around(win, t Img) float64 {
	n := t.W
	k, all := 0, 0
	for y := 0; y < t.H && y < win.H; y++ {
		for x := 0; x < n && x < win.W; x++ {
			if t.Mask[y*n+x] > 0.02 || numberCorner(x, y, n) {
				continue
			}
			i := (y*win.W + x) * 3
			all++
			if ground(win.Pix[i], win.Pix[i+1], win.Pix[i+2]) {
				k++
			}
		}
	}
	if all == 0 {
		return 1
	}
	return float64(k) / float64(all)
}

// ClassifyAll runs Classify on the cells in parallel, in order.
func (m *Matcher) ClassifyAll(cells []Img) []Result {
	out := make([]Result, len(cells))
	var wg sync.WaitGroup
	next := make(chan int)
	for w := 0; w < max(1, runtime.NumCPU()-1); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				out[i] = m.Classify(cells[i])
			}
		}()
	}
	for i := range cells {
		next <- i
	}
	close(next)
	wg.Wait()
	return out
}

// Cell is what one cell of a grid holds: Icon −1 for an item off the list,
// and only listed items have their marks read.
type Cell struct {
	Col, Row int
	Result
	Marks
}

// ReadGrid reads every filled cell of g in pic, in parallel, row by row.
// Numbers are read in two passes: the first finds where the grid's sure
// numbers start (anchorsOf), the second reads every number from there.
func (m *Matcher) ReadGrid(pic Img, g Grid) []Cell {
	var cells []Cell
	for r := 0; r < g.Rows; r++ {
		for c := 0; c < g.Cols; c++ {
			if !Empty(pic.crop(g.Rect(c, r))) {
				cells = append(cells, Cell{Col: c, Row: r})
			}
		}
	}
	pad := Pad(g.Cell)
	scans := make([][2]cornerScan, len(cells))
	parallel(len(cells), func(i int) {
		c := &cells[i]
		c.Result = Result{Icon: -1}
		if !Bare(pic, g.Rect(c.Col, c.Row)) {
			c.Result = m.Classify(pic.crop(g.Padded(c.Col, c.Row, pad)))
		}
		if c.Icon >= 0 {
			scans[i][0], scans[i][1] = scanMarks(pic, g.Rect(c.Col, c.Row))
		}
	})
	var listed [][2]cornerScan
	for i, c := range cells {
		if c.Icon >= 0 {
			listed = append(listed, scans[i])
		}
	}
	a := anchorsOf(listed)
	for i := range cells {
		if cells[i].Icon >= 0 {
			cells[i].Marks = marksOf(scans[i][0], scans[i][1], a)
		}
	}
	return cells
}

// parallel runs f(0..n−1) on all but one of the processors.
func parallel(n int, f func(int)) {
	var wg sync.WaitGroup
	next := make(chan int)
	for w := 0; w < max(1, runtime.NumCPU()-1); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				f(i)
			}
		}()
	}
	for i := 0; i < n; i++ {
		next <- i
	}
	close(next)
	wg.Wait()
}
