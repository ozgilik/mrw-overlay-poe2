package overlay

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestOverlayIsOffUntilEnabled(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "overlay.json")
	if s := LoadSettings(path); s.Enabled {
		t.Fatal("a fresh install must start with the overlay off")
	}
	// A partial file (e.g. only a custom hotkey) must not switch it on either.
	if err := os.WriteFile(path, []byte(`{"hotkey":"Alt+D"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.Enabled || s.Hotkey != "Alt+D" {
		t.Fatalf("got %+v", s)
	}
	// Someone who switched it on keeps it on.
	if err := SaveSettings(path, Settings{Enabled: true, Hotkey: "Alt+E", UIScale: 100}); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); !s.Enabled {
		t.Fatal("saved opt-in was lost")
	}
}

// A shortcut the player took away stays away; one the file does not know yet
// has its default.
func TestClearedShortcutsStayCleared(t *testing.T) {
	path := filepath.Join(t.TempDir(), "overlay.json")
	s := DefaultSettings()
	s.Enabled = true
	s.Hotkey, s.MarketHotkey, s.CraftHotkey, s.HideHotkey, s.PanelHotkey, s.BuildHotkey, s.TrackerHotkey = "", "", " ", "", "", "", ""
	s.Commands[0].Hotkey = ""
	if err := SaveSettings(path, s); err != nil {
		t.Fatal(err)
	}
	got := LoadSettings(path)
	for name, key := range map[string]string{"price check": got.Hotkey, "market": got.MarketHotkey, "craft": got.CraftHotkey, "hide": got.HideHotkey,
		"panel": got.PanelHotkey, "build": got.BuildHotkey, "tracker": got.TrackerHotkey, "/hideout": got.Commands[0].Hotkey} {
		if key != "" {
			t.Errorf("%s: %q is back", name, key)
		}
	}
	if err := got.DistinctHotkeys(); err != nil {
		t.Errorf("several cleared shortcuts: %v", err)
	}
	if got.ExpeditionHotkey != "Alt+Q" || len(got.ChatCommands()) != 3 {
		t.Errorf("the others changed: %q, %v", got.ExpeditionHotkey, got.ChatCommands())
	}

	if err := os.WriteFile(path, []byte(`{"enabled":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadSettings(path); got.Hotkey != "Alt+E" || got.MarketHotkey != "Alt+M" || got.CraftHotkey != "Alt+F" || got.HideHotkey != "Alt+H" || got.PanelHotkey != "F9" {
		t.Errorf("a file without them: %+v", got)
	}
	// Alt+H given to a command by a player whose file has no hide shortcut.
	if err := os.WriteFile(path, []byte(`{"enabled":true,"chat_commands":[{"hotkey":"alt+h","text":"/hideout"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadSettings(path); got.HideHotkey != "" || got.DistinctHotkeys() != nil {
		t.Errorf("taken Alt+H kept: %q", got.HideHotkey)
	}
}

func TestChatCommandShortcuts(t *testing.T) {
	var old Settings // an overlay.json from before the chat commands
	old.Normalize()
	if got := old.ChatCommands(); len(got) != 4 || got[0] != (ChatCommand{"F5", "/hideout"}) ||
		got[2] != (ChatCommand{"F7", "/invite {last}"}) || got[3].Hotkey != "F8" {
		t.Fatalf("defaults: %v", got)
	}
	// The first build had two fixed shortcuts; a changed one is kept.
	first := Settings{HideoutHotkey: "F9", DndHotkey: "F6"}
	first.Normalize()
	if first.Commands[0] != (ChatCommand{"F9", "/hideout"}) || first.HideoutHotkey != "" {
		t.Fatalf("migration: %+v", first)
	}
	// A list the player emptied stays empty; a half-filled row is not bound.
	emptied := Settings{Commands: []ChatCommand{}}
	emptied.Normalize()
	if len(emptied.Commands) != 0 {
		t.Fatalf("emptied list refilled: %v", emptied.Commands)
	}
	half := Settings{Commands: []ChatCommand{{Hotkey: "F7"}, {Hotkey: "F8", Text: "  @{last}\n sold  "}}}
	half.Normalize()
	if got := half.ChatCommands(); len(got) != 1 || got[0].Text != "@{last} sold" {
		t.Fatalf("ready commands: %v", got)
	}
	if got := LoadSettings(filepath.Join(t.TempDir(), "none.json")).PanelHotkey; got != "F9" {
		t.Fatalf("panel shortcut: %q", got)
	}
	s := DefaultSettings()
	if err := s.DistinctHotkeys(); err != nil {
		t.Fatal(err)
	}
	clash := s
	clash.Commands = append([]ChatCommand(nil), s.Commands...)
	clash.Commands[3].Hotkey = "F9" // the panel's key
	if clash.DistinctHotkeys() == nil {
		t.Fatal("a command on the panel's key was accepted")
	}
	s.Commands[1].Hotkey = "alt+e" // same as the price check, in another case
	if s.DistinctHotkeys() == nil {
		t.Fatal("a shortcut used twice was accepted")
	}
}

func TestExpeditionHotkeyDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "overlay.json")
	// A file from before the shortcut existed gets Alt+Q…
	if err := os.WriteFile(path, []byte(`{"enabled":true,"hotkey":"Alt+E"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.ExpeditionHotkey != "Alt+Q" {
		t.Fatalf("got %q", s.ExpeditionHotkey)
	}
	// …unless Alt+Q already does something else.
	if err := os.WriteFile(path, []byte(`{"enabled":true,"chat_commands":[{"hotkey":"Alt+Q","text":"/hideout"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.ExpeditionHotkey != "" || s.DistinctHotkeys() != nil {
		t.Fatalf("got %q, %v", s.ExpeditionHotkey, s.DistinctHotkeys())
	}
	// A cleared shortcut stays cleared.
	if err := os.WriteFile(path, []byte(`{"enabled":true,"expedition_hotkey":""}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.ExpeditionHotkey != "" {
		t.Fatalf("got %q", s.ExpeditionHotkey)
	}
}

// The tracker shortcut comes as Alt+K, unless the player already gave Alt+K
// to something else.
func TestTrackerHotkeyDefault(t *testing.T) {
	s := DefaultSettings()
	s.Normalize()
	if s.TrackerHotkey != "Alt+K" {
		t.Fatalf("default %q", s.TrackerHotkey)
	}
	s.Commands = append(s.Commands, ChatCommand{Hotkey: "Alt+K", Text: "/hideout"})
	s.Normalize()
	if s.TrackerHotkey != "" {
		t.Fatalf("taken Alt+K kept: %q", s.TrackerHotkey)
	}
	s = DefaultSettings()
	s.TrackerHotkey = s.Hotkey
	if s.DistinctHotkeys() == nil {
		t.Fatal("tracker shortcut equal to the price check was accepted")
	}
}

// The build window's shortcut comes as Alt+B, also for an overlay.json
// written before it, unless the player already gave Alt+B to something else.
func TestBuildHotkeyDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "overlay.json")
	if err := os.WriteFile(path, []byte(`{"enabled":true,"hotkey":"Alt+E"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.BuildHotkey != "Alt+B" {
		t.Fatalf("old file: %q", s.BuildHotkey)
	}
	s := DefaultSettings()
	s.Commands = append(s.Commands, ChatCommand{Hotkey: "Alt+B", Text: "/hideout"})
	s.Normalize()
	if s.BuildHotkey != "" || s.DistinctHotkeys() != nil {
		t.Fatalf("taken Alt+B kept: %q %v", s.BuildHotkey, s.DistinctHotkeys())
	}
	s = DefaultSettings()
	s.BuildHotkey = s.CraftHotkey
	if s.DistinctHotkeys() == nil {
		t.Fatal("build shortcut equal to the craft shortcut was accepted")
	}
}

// The inventory scan comes off, with Alt+I ready for when it is turned on;
// a player who already gave Alt+I to something else keeps it, and an
// unknown mode reads as off.
func TestInventoryScanDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(path, []byte(`{"enabled":true,"hotkey":"Alt+E"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.InventoryScan != ScanOff || s.InventoryScanHotkey != "Alt+I" {
		t.Fatalf("old file: %q %q", s.InventoryScan, s.InventoryScanHotkey)
	}
	if s := LoadSettings(path); s.LootBoxHidden || s.LootCorner != EarningsCustom || s.LootX != defaultLootX || s.LootY != defaultLootY {
		t.Fatalf("old file's loot box: %v %q %v %v", s.LootBoxHidden, s.LootCorner, s.LootX, s.LootY)
	}
	if s := LoadSettings(path); s.CampaignBox || s.CampaignCorner != EarningsCustom || s.CampaignX != defaultCampaignX || s.CampaignY != defaultCampaignY {
		t.Fatalf("old file's campaign box: %v %q %v %v", s.CampaignBox, s.CampaignCorner, s.CampaignX, s.CampaignY)
	}
	if s := LoadSettings(path); !slices.Equal(s.LootBoxFields, DefaultLootBoxFields) {
		t.Fatalf("old file's box lines: %v", s.LootBoxFields)
	}
	if err := os.WriteFile(path, []byte(`{"loot_box_fields":["perMap","nonsense","status"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); !slices.Equal(s.LootBoxFields, []string{"status", "perMap"}) {
		t.Fatalf("picked box lines: %v", s.LootBoxFields)
	}
	if err := os.WriteFile(path, []byte(`{"loot_box_fields":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.LootBoxFields == nil || len(s.LootBoxFields) != 0 {
		t.Fatalf("no box lines picked: %v", s.LootBoxFields)
	}
	if err := os.WriteFile(path, []byte(`{"enabled":true,"inventory_scan":"sometimes","chat_commands":[{"hotkey":"Alt+I","text":"/hideout"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.InventoryScan != ScanOff || s.InventoryScanHotkey != "" || s.DistinctHotkeys() != nil {
		t.Fatalf("taken Alt+I: %q %q %v", s.InventoryScan, s.InventoryScanHotkey, s.DistinctHotkeys())
	}
	s := DefaultSettings()
	s.InventoryScan, s.InventoryScanHotkey = ScanManual, s.MarketHotkey
	if s.DistinctHotkeys() == nil {
		t.Fatal("scan shortcut equal to the market's was accepted")
	}
}

// The stash scan comes off, with Alt+U ready for when it is turned on; a
// player who already gave Alt+U to something else keeps it.
func TestStashScanDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "overlay.json")
	if err := os.WriteFile(path, []byte(`{"enabled":true,"hotkey":"Alt+E"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.StashScan || s.StashScanHotkey != "Alt+U" {
		t.Fatalf("old file: %v %q", s.StashScan, s.StashScanHotkey)
	}
	if err := os.WriteFile(path, []byte(`{"enabled":true,"stash_scan":true,"chat_commands":[{"hotkey":"Alt+U","text":"/hideout"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); !s.StashScan || s.StashScanHotkey != "" || s.DistinctHotkeys() != nil {
		t.Fatalf("taken Alt+U: %v %q %v", s.StashScan, s.StashScanHotkey, s.DistinctHotkeys())
	}
	s := DefaultSettings()
	s.StashScan, s.StashScanHotkey = true, s.InventoryScanHotkey
	if s.DistinctHotkeys() == nil {
		t.Fatal("stash scan shortcut equal to the inventory scan's was accepted")
	}
}
