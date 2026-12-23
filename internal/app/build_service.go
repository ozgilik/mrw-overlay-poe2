package app

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"poe2filter/internal/i18n"
	"poe2filter/internal/overlay"
	"poe2filter/internal/pob"
	"poe2filter/internal/trade"
)

// The build comparison (Alt+B): the player's Path of Building code, and what
// an item would change in that build, worked out by Path of Building itself
// (internal/pob). Nothing runs until a code is loaded; the engine stops after
// buildIdle unused.

const (
	buildIdle  = 5 * time.Minute
	buildWidth = 760 // the window's page width before the UI scale
)

func newBuildManager(dataDir string, emit func(string, any)) *pob.Manager {
	exeDir := ""
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = dataDir
	}
	return pob.New(pob.Options{
		ExeDir:    exeDir,
		CacheDir:  filepath.Join(cache, "PoE2Filtre", "pob"),
		StorePath: filepath.Join(dataDir, "build.json"),
		Idle:      buildIdle,
		Logf:      log.Printf,
		OnChange:  func(st pob.Status) { emit("build-status", st) },
	})
}

// buildErrors are the build comparison's errors in the player's language.
var buildErrors = map[error]string{
	pob.ErrNoCode:      "build.err.noCode",
	pob.ErrLink:        "build.err.link",
	pob.ErrNotCode:     "build.err.notCode",
	pob.ErrNoBuild:     "build.err.noBuild",
	pob.ErrNoItem:      "build.err.noItem",
	pob.ErrUnavailable: "build.err.unavailable",
	pob.ErrUnknownItem: "build.err.unknownItem",
	pob.ErrWrongSlot:   "build.err.wrongSlot",
	pob.ErrBuildFailed: "build.err.failed",
}

func buildError(err error) error {
	if err == nil {
		return nil
	}
	for e, key := range buildErrors {
		if errors.Is(err, e) {
			return errors.New(i18n.T(key))
		}
	}
	return err
}

// BuildStatus is the engine's state for the window.
func (s *AppService) BuildStatus() pob.Status {
	return s.builds.Status()
}

// LoadBuild makes a pasted Path of Building code the player's build.
func (s *AppService) LoadBuild(code string) (*pob.View, error) {
	v, err := s.builds.Load(code)
	if err == nil {
		s.buildShown(v)
	}
	return v, buildError(err)
}

// CurrentBuild is the kept build as it stands (the engine starts for it when
// stopped), nil without one.
func (s *AppService) CurrentBuild() (*pob.View, error) {
	v, err := s.builds.View()
	if err == nil {
		s.buildShown(v)
	}
	return v, buildError(err)
}

// SetBuildMainSkill picks the skill the damage is worked out for.
func (s *AppService) SetBuildMainSkill(group, active int) (*pob.View, error) {
	v, err := s.builds.SetMain(group, active)
	return v, buildError(err)
}

// BuildComparison is what an item would change in the build; Translated: the
// item was copied in another game language and read in English first.
type BuildComparison struct {
	Comparison *pob.Comparison `json:"comparison"`
	Translated bool            `json:"translated"`
}

// CompareWithBuild shows what an item copied from the game would change.
func (s *AppService) CompareWithBuild(item string) (*BuildComparison, error) {
	text, translated := s.englishItem(item)
	c, err := s.builds.Compare(text)
	if err != nil {
		return nil, buildError(err)
	}
	return &BuildComparison{Comparison: c, Translated: translated}, nil
}

// CompareListingWithBuild shows what a trade listing would change: the
// listing is written out as the game copies an item. Path of Building reads
// English only, so a listing from another language's trade site is refused.
func (s *AppService) CompareListingWithBuild(item trade.EvaluatedItem) (*BuildComparison, error) {
	if !trade.EnglishBase(item.BaseType) {
		return nil, errors.New(i18n.T("build.err.listingLang"))
	}
	c, err := s.builds.Compare(trade.GameText(item))
	if err != nil {
		return nil, buildError(err)
	}
	return &BuildComparison{Comparison: c}, nil
}

// EquipInBuild puts an item into a slot of the build, for a code that lacks it.
func (s *AppService) EquipInBuild(item, slot string) (*pob.View, error) {
	text, _ := s.englishItem(item)
	v, err := s.builds.Equip(text, slot)
	if err == nil {
		s.buildShown(v)
	}
	return v, buildError(err)
}

// AddBuildSkillGroups adds skill groups the code lacks.
func (s *AppService) AddBuildSkillGroups(groups [][]pob.GemSpec) (*pob.View, error) {
	v, err := s.builds.AddGroups(groups)
	return v, buildError(err)
}

// RemoveBuild forgets the build: the comparison is off again.
func (s *AppService) RemoveBuild() error {
	s.buildShown(nil)
	return buildError(s.builds.Forget())
}

// BuildLicence is Path of Building's licence text, for the credit in the
// build window; empty when this build of the app has no Path of Building.
func (s *AppService) BuildLicence() string {
	return s.builds.Licence()
}

// OpenPathOfBuildingPage opens Path of Building Community's page in the
// default browser. The address is fixed here, not taken from the page.
func (s *AppService) OpenPathOfBuildingPage() error {
	return s.app.Browser.OpenURL(pob.Page)
}

// englishItem gives Path of Building (English only) an item copied in
// another game language, read through the game language tables.
func (s *AppService) englishItem(raw string) (string, bool) {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	loc := overlay.DetectLocale(raw)
	if loc == nil {
		return raw, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	english, err := s.overlayCatalog.Load(ctx)
	if err != nil {
		log.Printf("build: trade catalogue: %v", err)
	}
	var local overlay.Catalog
	if overlay.LocaleCatalog != nil {
		if c, err := overlay.LocaleCatalog(loc.Lang); err == nil {
			local = c
		}
	}
	return loc.Translate(raw, local, english), true
}

// ShowBuild opens the build window on the game's screen.
func (s *AppService) ShowBuild() {
	if s.buildWindow == nil {
		return
	}
	s.pages.with(s.buildWindow, s.placeBuildWindow)
}

func (s *AppService) placeBuildWindow() {
	if screen := s.anchorScreen(); screen != nil {
		s.overlayMu.RLock()
		settings := s.overlaySettings
		s.overlayMu.RUnlock()
		scale := marketScaleFor(settings, s.windowArea())
		s.setWindowZoom(s.buildWindow, scale)
		if !s.buildWindow.IsMaximised() {
			s.buildWindow.SetScreen(screen)
			bounds := screen.WorkArea
			bounds.Width = min(int(buildWidth*scale), bounds.Width)
			s.buildWindow.SetBounds(bounds)
			overlay.PlaceInGame(winHandle(s.buildWindow), false)
		}
	}
	s.buildWindow.Show()
	s.buildWindow.Focus()
	s.buildWindow.tell("build-shown", nil)
}

// HideBuild closes the build window (it stays loaded, hidden).
func (s *AppService) HideBuild() {
	if s.buildWindow != nil {
		s.buildWindow.Hide()
	}
}

func (s *AppService) toggleBuildFromHotkey() {
	if s.buildWindow == nil {
		return
	}
	if s.buildWindow.IsVisible() && windowFocused(s.buildWindow) {
		s.HideBuild()
		return
	}
	s.ShowBuild()
}
