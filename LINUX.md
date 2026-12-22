# MrW Overlay for POE 2 — Linux port

This tree is a Linux (Wayland/Hyprland, XWayland) port of
[kadircelebi/mrw-overlay-poe2](https://github.com/kadircelebi/mrw-overlay-poe2).

## How it runs

The Wails window is forced to X11 (`GDK_BACKEND=x11`) so window placement,
synthetic copy keys (XTest), global shortcuts, the clipboard and the game
window lookup work through XWayland. Screen capture uses `grim` and OCR uses
`tesseract` from the host.

## Build

Dependencies (Arch): `gtk3`, `webkit2gtk-4.1`, `cairo`, `go` (1.26), `nodejs`, `npm`.

```sh
cd frontend && npm ci && npm run build && cd ..
CGO_ENABLED=1 go build -tags gtk3 -o poe2filtre-linux-amd64 .
```

Runtime tools: `grim`, `tesseract` (language packs as needed), an audio player
(`paplay`, `pw-play`, `ffplay` or `mpv`), Hyprland with the `mrw-*` window rules.
See the `o.window("^mrw-.*$", ...)` rules in the Hyprland config for the
frameless/click-through setup.

## Updates

The Linux build checks the GitHub Releases of the fork
[ozgilik/mrw-overlay-poe2](https://github.com/ozgilik/mrw-overlay-poe2) and
auto-installs the `poe2filtre-linux-amd64` asset when a newer version appears.
`.github/workflows/linux-release.yml` periodically merges the latest upstream
release into this port and publishes that Linux asset. Downloads are verified
with the GitHub SHA-256 digest before replacing the running executable; the
app restarts itself once the game is not the foreground window.
