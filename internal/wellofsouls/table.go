// Package wellofsouls finds the tiers of the modifiers the Well of Souls
// offers, from the theoretical craft's modifier tables.
//
// The window shows each modifier with its rolled values only, and not the
// item it goes on, while a tier depends on the item's kind (+110 to maximum
// Life is the best tier on a ring and a middling one on a body armour). The
// kind is taken from the last item the player copied when all three
// modifiers can roll on it, and otherwise narrowed down to the kinds all
// three modifiers can roll on together; a tier that still differs between
// those kinds is given as a span.
package wellofsouls

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Table is every modifier the Well can offer, by its text with the numbers
// taken out.
type Table struct {
	byKey map[string][]row
	keys  []string
	// worst is the lowest tier's number of one modifier group on one page
	// of one pool. Tiers are numbered across the group, which may hold other
	// modifiers too, so the numbers of one modifier can skip (T8, T6, T4…).
	worst map[string]int
	// pages are the craft pages of an item class ("Boots": Boots_str, …).
	pages map[string][]string
	// parts are the keys of a modifier's lines, for a modifier of several.
	parts map[string][]string
	// local, set on a table made by InLanguage, maps a modifier's key in
	// that game language to its key here; localKeys lists them in order.
	local     map[string]string
	localKeys []string
	// fixed are the places, among a local key's values, of numbers the
	// language writes out where English has a word ("per 1 enemy").
	fixed map[string][]int
	// runes are the lines a socketed rune adds to an item ("Can roll
	// Marksman modifiers"), with the pool each lets the item roll.
	runes map[string]string
}

type row struct {
	page, pool, affix, lord, families string
	// rune is set on a modifier only a socketed rune's pool has.
	rune   bool
	tier   int
	ranges [][2]float64
}

type modsFile struct {
	Page string `json:"page"`
	Mods []struct {
		Pool     string   `json:"pool"`
		Affix    string   `json:"affix"`
		Name     string   `json:"name"`
		Tier     int      `json:"tier"`
		Text     string   `json:"text"`
		Families []string `json:"families"`
		Ranges   []struct {
			Min float64 `json:"min"`
			Max float64 `json:"max"`
		} `json:"ranges"`
	} `json:"mods"`
}

type classesFile struct {
	Classes []struct {
		ItemClass string `json:"itemClass"`
		Variants  []struct {
			Page string `json:"page"`
		} `json:"variants"`
	} `json:"classes"`
}

// wellPools is the pools the Well draws from when the craft's rules do not
// say: "rune" stands for the pools of socketed runes.
var wellPools = []string{"normal", "rune", "desecrated"}

// drawnPools reads which pools the Well draws from (craft-rules.json, the
// lists the craft window rolls a Desecrated modifier with) and the runes that
// open a pool (special-currencies.json). A folder without them has the
// default pools and no runes.
func drawnPools(fsys fs.FS, dir string) (pools map[string]bool, runes map[string]string, err error) {
	read := func(name string, into any) error {
		raw, err := fs.ReadFile(fsys, path.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err == nil {
			err = json.Unmarshal(raw, into)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return nil
	}
	var rules struct {
		Draws struct {
			Desecrate     []string `json:"desecrate"`
			DesecrateLord []string `json:"desecrateLord"`
		} `json:"draws"`
	}
	if err := read("craft-rules.json", &rules); err != nil {
		return nil, nil, err
	}
	var special struct {
		Runes map[string]struct {
			Kind string `json:"kind"`
			Pool string `json:"pool"`
			Text string `json:"text"`
		} `json:"runes"`
	}
	if err := read("special-currencies.json", &special); err != nil {
		return nil, nil, err
	}
	drawn := rules.Draws.Desecrate
	if len(drawn) == 0 {
		drawn = wellPools
	}
	pools, runes = map[string]bool{}, map[string]string{}
	for _, p := range append(slices.Clone(drawn), rules.Draws.DesecrateLord...) {
		if p != "rune" {
			pools[p] = true
			continue
		}
		for _, r := range special.Runes {
			if r.Kind == "pool" && r.Pool != "" && r.Text != "" {
				pools[r.Pool], runes[r.Text] = true, r.Pool
			}
		}
	}
	return pools, runes, nil
}

// Load reads the craft's tables from dir in fsys (classes.json and the
// *.mods.json pages). Only the pools the Well draws from are kept.
func Load(fsys fs.FS, dir string) (*Table, error) {
	t := &Table{byKey: map[string][]row{}, worst: map[string]int{}, pages: map[string][]string{}, parts: map[string][]string{}}
	raw, err := fs.ReadFile(fsys, path.Join(dir, "classes.json"))
	if err != nil {
		return nil, err
	}
	var classes classesFile
	if err := json.Unmarshal(raw, &classes); err != nil {
		return nil, fmt.Errorf("classes.json: %w", err)
	}
	for _, c := range classes.Classes {
		for _, v := range c.Variants {
			t.pages[c.ItemClass] = append(t.pages[c.ItemClass], v.Page)
		}
	}
	drawn, runes, err := drawnPools(fsys, dir)
	if err != nil {
		return nil, err
	}
	t.runes = runes
	ofRune := map[string]bool{}
	for _, pool := range runes {
		ofRune[pool] = true
	}
	files, err := fs.Glob(fsys, path.Join(dir, "*.mods.json"))
	if err != nil {
		return nil, err
	}
	for _, name := range files {
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		var page modsFile
		if err := json.Unmarshal(raw, &page); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		for _, m := range page.Mods {
			if !drawn[m.Pool] {
				continue
			}
			key, ranges := template(m.Text)
			if key == "" {
				continue
			}
			r := row{page: page.Page, pool: m.Pool, affix: m.Affix, tier: m.Tier, ranges: ranges,
				families: strings.Join(m.Families, ","), rune: ofRune[m.Pool]}
			if m.Pool == "desecrated" {
				r.lord = strings.TrimPrefix(strings.TrimSuffix(m.Name, "'s"), "of ")
			}
			if _, ok := t.byKey[key]; !ok {
				t.keys = append(t.keys, key)
				if lines := strings.Split(m.Text, "\n"); len(lines) > 1 {
					for _, line := range lines {
						if part, _ := template(line); part != "" {
							t.parts[key] = append(t.parts[key], part)
						}
					}
				}
			}
			t.byKey[key] = append(t.byKey[key], r)
			t.worst[r.group()] = max(t.worst[r.group()], m.Tier)
		}
	}
	if len(t.byKey) == 0 {
		return nil, fmt.Errorf("no modifiers in %s", dir)
	}
	return t, nil
}

func (r row) group() string { return r.page + "|" + r.pool + "|" + r.affix + "|" + r.families }

// Option is what the Well's label says about one offered modifier. Found
// is false when the text matched no modifier. Lord names the Abyss lord of a
// desecrated lord modifier (its own single tier). TierLo..TierHi is the tier
// (1 the best), a span when the item's kind is unclear, and OfLo..OfHi the
// number of the modifier group's lowest tier; all 0 when the value fits no
// tier. Min..Max is the matched tier's range of the first value, when one
// tier matched.
type Option struct {
	Text   string  `json:"text"`
	Found  bool    `json:"found"`
	Lord   string  `json:"lord"`
	TierLo int     `json:"tierLo"`
	TierHi int     `json:"tierHi"`
	OfLo   int     `json:"ofLo"`
	OfHi   int     `json:"ofHi"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
}

// Item is what is known of the item in the Well: the class and the text of
// the last item the player copied, both "" for none.
type Item struct{ Class, Text string }

// Options gives the labels of the offered modifiers, read off the screen.
// The item is used only when every offered modifier can roll on it.
//
// The modifiers of a rune count from the start when the item is known to
// carry it. Otherwise they count only when the others do not explain what is
// offered, so that a rune the item may not have never widens a tier.
func (t *Table) Options(texts []string, item Item) []Option {
	keys := make([]string, len(texts))
	values := make([][]float64, len(texts))
	for i, text := range texts {
		keys[i], values[i] = t.match(text)
	}
	// The pages every offered modifier can roll on with the value read; with
	// none (a misread value), the pages they can roll on at all.
	carried := map[string]bool{}
	for line, pool := range t.runes {
		if strings.Contains(item.Text, line) {
			carried[pool] = true
		}
	}
	known := func(r row) bool { return !r.rune || carried[r.pool] }
	all := func(row) bool { return true }
	var common map[string]bool
	counts := all
	for _, try := range []struct {
		fitting bool
		counts  func(row) bool
	}{{true, known}, {true, all}, {false, known}, {false, all}} {
		counts = try.counts
		if common = t.commonPages(keys, values, try.fitting, counts); len(common) > 0 {
			break
		}
	}
	if pages := t.pages[item.Class]; len(pages) > 0 && len(common) > 0 {
		narrowed := map[string]bool{}
		for _, p := range pages {
			if common[p] {
				narrowed[p] = true
			}
		}
		if len(narrowed) > 0 {
			common = narrowed
		}
	}
	out := make([]Option, len(texts))
	for i, text := range texts {
		out[i] = t.option(text, keys[i], values[i], common, counts)
	}
	return out
}

// Pick chooses among several reads of one modifier off the screen: a read
// that finds a tier before one that only finds the modifier, before one
// that finds nothing, and among equals the one most reads agree on (the
// first of those). It returns "" for no reads.
func (t *Table) Pick(reads []string) string {
	best, bestScore, bestCount := "", -1, 0
	seen := map[string]bool{}
	for _, r := range reads {
		if seen[r] {
			continue
		}
		seen[r] = true
		score := 0
		if o := t.Options([]string{r}, Item{})[0]; o.TierLo != 0 {
			score = 2
		} else if o.Found {
			score = 1
		}
		count := 0
		for _, other := range reads {
			if other == r {
				count++
			}
		}
		if score > bestScore || (score == bestScore && count > bestCount) {
			best, bestScore, bestCount = r, score, count
		}
	}
	return best
}

// commonPages is the pages every matched modifier is on, its value fitting
// one of its tiers there when fitting is set, by the rows that count; nil
// when no modifier matched.
func (t *Table) commonPages(keys []string, values [][]float64, fitting bool, counts func(row) bool) map[string]bool {
	var common map[string]bool
	for i, key := range keys {
		if key == "" {
			continue
		}
		has := map[string]bool{}
		for _, r := range t.byKey[key] {
			if counts(r) && (common == nil || common[r.page]) && (!fitting || r.fits(values[i]) || t.fitsSwapped(r, values[i])) {
				has[r.page] = true
			}
		}
		common = has
	}
	return common
}

func (t *Table) option(text, key string, values []float64, pages map[string]bool, counts func(row) bool) Option {
	o := Option{Text: text}
	if key == "" {
		return o
	}
	o.Found = true
	var fit []row
	for _, r := range t.byKey[key] {
		if counts(r) && (len(pages) == 0 || pages[r.page]) && r.fits(values) {
			fit = append(fit, r)
		}
	}
	if len(fit) == 0 {
		for _, r := range t.byKey[key] {
			if counts(r) && (len(pages) == 0 || pages[r.page]) && t.fitsSwapped(r, values) {
				fit = append(fit, r)
			}
		}
	}
	if len(fit) == 0 {
		return o
	}
	// A value that fits modifiers of several pools alike is read as the
	// normal one, then as a lord's, and as a rune's only when nothing else fits.
	first := slices.MinFunc(fit, func(a, b row) int { return a.rank() - b.rank() })
	fit = slices.DeleteFunc(fit, func(r row) bool { return r.rank() != first.rank() })
	o.Lord = fit[0].lord
	o.TierLo, o.TierHi = math.MaxInt, 0
	o.OfLo, o.OfHi = math.MaxInt, 0
	for _, r := range fit {
		of := t.worst[r.group()]
		o.TierLo, o.TierHi = min(o.TierLo, r.tier), max(o.TierHi, r.tier)
		o.OfLo, o.OfHi = min(o.OfLo, of), max(o.OfHi, of)
	}
	ranges := fit[0].ranges
	if len(ranges) > 0 && !slices.ContainsFunc(fit, func(r row) bool { return len(r.ranges) == 0 || r.ranges[0] != ranges[0] }) {
		o.Min, o.Max = ranges[0][0], ranges[0][1]
	}
	return o
}

// rank orders the pools a value could come from (see option).
func (r row) rank() int {
	switch {
	case r.rune:
		return 2
	case r.lord != "":
		return 1
	}
	return 0
}

// fits reports whether the values read lie in the row's ranges, in order.
func (r row) fits(values []float64) bool {
	if len(values) != len(r.ranges) {
		return false
	}
	for i, v := range values {
		lo, hi := math.Abs(r.ranges[i][0]), math.Abs(r.ranges[i][1])
		if lo > hi {
			lo, hi = hi, lo
		}
		if v < lo-1e-9 || v > hi+1e-9 {
			return false
		}
	}
	return true
}

// match finds the modifier a line read off the screen is, allowing a
// letter or two misread in a long line. It returns "" for none.
func (t *Table) match(text string) (string, []float64) {
	if t.local != nil {
		// The recognizers of some languages read a number's digits apart
		// ("1 1 %"); no modifier has two numbers side by side.
		for splitDigitsRE.MatchString(text) {
			text = splitDigitsRE.ReplaceAllString(text, "$1$2")
		}
	}
	key, values := reading(text)
	if key == "" {
		return "", nil
	}
	known := t.keys
	if t.local != nil {
		key, known = fold(key), t.localKeys
		if en, ok := t.local[key]; ok {
			return en, t.rolled(key, values)
		}
	} else if _, ok := t.byKey[key]; ok {
		return key, values
	}
	length := len([]rune(key))
	allowed := length / 12
	if allowed == 0 {
		return "", nil
	}
	best, bestDist, tie := "", allowed+1, false
	for _, k := range known {
		if strings.Count(k, "#") != strings.Count(key, "#") || abs(len([]rune(k))-length) > allowed {
			continue
		}
		d := editDistance(k, key)
		switch {
		case d < bestDist:
			best, bestDist, tie = k, d, false
		case d == bestDist:
			tie = true
		}
	}
	if best == "" || tie {
		return "", nil
	}
	if t.local != nil {
		return t.local[best], t.rolled(best, values)
	}
	return best, values
}

// rolled leaves out the values a language writes as part of its wording.
func (t *Table) rolled(local string, values []float64) []float64 {
	fixed := t.fixed[local]
	if len(fixed) == 0 {
		return values
	}
	var out []float64
	for i, v := range values {
		if !slices.Contains(fixed, i) {
			out = append(out, v)
		}
	}
	return out
}

// Wording is one modifier line as the trade site writes it in a game
// language, next to its English wording ("#" for each value).
type Wording struct{ Local, English string }

// InLanguage returns the table reading modifiers written in another game
// language: every modifier whose lines all have a wording there is known by
// that wording. Modifiers that share a wording there (an item's own stat and
// the global one, worded apart in English only) are read as either, and the
// item's kind tells them apart. The Well shows the values in the order of
// the language's own sentence, so values that do not fit in the English order are tried in the others.
func (t *Table) InLanguage(words []Wording) *Table {
	type form struct {
		key   string
		fixed []int
	}
	byEnglish := map[string][]form{}
	for _, w := range words {
		local := w.Local
		if strings.HasSuffix(w.English, " (Local)") {
			// The mark of an item's own stat, in the language's word.
			if i := strings.LastIndexAny(local, "(（"); i > 0 {
				local = local[:i]
			}
		}
		en, _ := template(strings.TrimSuffix(w.English, " (Local)"))
		lk, _ := reading(local)
		lk = fold(lk)
		if en == "" || lk == "" {
			continue
		}
		// Numbers written out in the wording itself are no values, unless
		// English writes them out too.
		var fixed []int
		marks := wordingValueRE.FindAllString(local, -1)
		if want := strings.Count(en, "#"); len(marks) != want {
			for i, m := range marks {
				if m != "#" {
					fixed = append(fixed, i)
				}
			}
			if len(marks)-len(fixed) != want {
				continue
			}
		}
		if !slices.ContainsFunc(byEnglish[en], func(f form) bool { return f.key == lk }) {
			byEnglish[en] = append(byEnglish[en], form{lk, fixed})
		}
	}
	// wordings of a modifier: the whole text's, or its lines' joined in
	// every combination.
	wordings := func(key string) []form {
		if whole := byEnglish[key]; len(whole) > 0 {
			return whole
		}
		if len(t.parts[key]) == 0 {
			return nil
		}
		joined := []form{{}}
		for _, part := range t.parts[key] {
			forms := byEnglish[part]
			if len(forms) == 0 {
				return nil
			}
			var next []form
			for _, head := range joined {
				for _, f := range forms {
					if len(next) == 16 {
						break
					}
					n := strings.Count(head.key, "#")
					fixed := slices.Clone(head.fixed)
					for _, i := range f.fixed {
						fixed = append(fixed, n+i)
					}
					next = append(next, form{head.key + f.key, fixed})
				}
			}
			joined = next
		}
		return joined
	}
	out := *t
	out.byKey = maps.Clone(t.byKey)
	out.local, out.fixed = map[string]string{}, map[string][]int{}
	sharedBy := map[string][]string{}
	for _, key := range t.keys {
		for _, f := range wordings(key) {
			if !slices.Contains(sharedBy[f.key], key) {
				sharedBy[f.key] = append(sharedBy[f.key], key)
			}
			if len(f.fixed) > 0 {
				out.fixed[f.key] = f.fixed
			}
		}
	}
	for lk, keys := range sharedBy {
		if len(keys) == 1 {
			out.local[lk] = keys[0]
			continue
		}
		// One wording for several modifiers: a key of its own holding the
		// rows of all of them (they have the same number of values).
		merged := strings.Join(keys, "\x00")
		if _, ok := out.byKey[merged]; !ok {
			var rows []row
			for _, key := range keys {
				rows = append(rows, t.byKey[key]...)
			}
			out.byKey[merged] = rows
		}
		out.local[lk] = merged
	}
	out.localKeys = slices.Sorted(maps.Keys(out.local))
	return &out
}

// wordingValueRE is a value of a catalog wording: its mark, or a number
// written out.
var wordingValueRE = regexp.MustCompile(`#|\d+(?:\.\d+)?`)

// Known is how many modifiers the table reads (in its language).
func (t *Table) Known() int {
	if t.local != nil {
		return len(t.local)
	}
	return len(t.keys)
}

// fitsSwapped is fits with the values in another order (two or three of
// them), for a table in another language only.
func (t *Table) fitsSwapped(r row, values []float64) bool {
	if t.local == nil || len(values) != len(r.ranges) {
		return false
	}
	switch v := values; len(v) {
	case 2:
		return r.fits([]float64{v[1], v[0]})
	case 3:
		for _, o := range [][3]int{{0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
			if r.fits([]float64{v[o[0]], v[o[1]], v[o[2]]}) {
				return true
			}
		}
	}
	return false
}

// fold takes the accents off a key: the recognizer drops or misreads them.
func fold(key string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(key) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// rangeRE is a value of a modifier's text: a range "(5–8)" or a number.
var rangeRE = regexp.MustCompile(`\(\s*(-?\d+(?:\.\d+)?)\s*[–—-]\s*(-?\d+(?:\.\d+)?)\s*\)|-?\d+(?:\.\d+)?`)

// splitDigitsRE is two digits with a space between them.
var splitDigitsRE = regexp.MustCompile(`(\d) (\d)`)

// numberRE is a value as the Well shows it.
var numberRE = regexp.MustCompile(`\d+(?:\.\d+)?`)

// template turns a modifier's text into its key and value ranges: "+(5–8)
// to Strength" is "#tostrength" with 5..8.
func template(text string) (string, [][2]float64) {
	var ranges [][2]float64
	keyed := rangeRE.ReplaceAllStringFunc(text, func(m string) string {
		parts := rangeRE.FindStringSubmatch(m)
		if parts[1] != "" {
			lo, _ := strconv.ParseFloat(parts[1], 64)
			hi, _ := strconv.ParseFloat(parts[2], 64)
			ranges = append(ranges, [2]float64{lo, hi})
		} else {
			v, _ := strconv.ParseFloat(m, 64)
			ranges = append(ranges, [2]float64{v, v})
		}
		return "#"
	})
	return keyOf(keyed), ranges
}

// reading turns a line read off the screen into its key and values: "+7 TO
// STRENGTH" is "#tostrength" with 7.
func reading(text string) (string, []float64) {
	var values []float64
	keyed := numberRE.ReplaceAllStringFunc(text, func(m string) string {
		v, _ := strconv.ParseFloat(m, 64)
		values = append(values, v)
		return "#"
	})
	return keyOf(keyed), values
}

// keyOf keeps the letters, in lower case, and the value marks: spacing,
// signs and line breaks vary between the table and the screen.
func keyOf(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r == '#' || unicode.IsLetter(r) {
			b.WriteRune(r)
		}
	}
	if strings.Trim(b.String(), "#") == "" {
		return ""
	}
	return b.String()
}

func editDistance(x, y string) int {
	a, b := []rune(x), []rune(y)
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Pages lists the craft pages known for an item class, for tests and logs.
func (t *Table) Pages(class string) []string {
	return slices.Sorted(slices.Values(t.pages[class]))
}
