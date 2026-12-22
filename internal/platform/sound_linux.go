//go:build linux

package platform

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
)

// PlaySound plays an audio file asynchronously through the session's audio
// server, at a filter volume (1..300, 0 for the loudest).
func PlaySound(path string, volume, maxVolume int) error {
	if maxVolume <= 0 {
		maxVolume = 300
	}
	if volume <= 0 || volume >= maxVolume {
		volume = maxVolume
	}
	if bin, err := exec.LookPath("paplay"); err == nil {
		args := []string{}
		if volume < maxVolume {
			// paplay's volume is a 0..65536 scale.
			args = append(args, "--volume="+strconv.Itoa(volume*65536/maxVolume))
		}
		return startPlayer(bin, append(args, path)...)
	}
	if bin, err := exec.LookPath("pw-play"); err == nil {
		return startPlayer(bin, "--volume="+fmt.Sprintf("%.3f", float64(volume)/float64(maxVolume)), path)
	}
	if bin, err := exec.LookPath("ffplay"); err == nil {
		return startPlayer(bin, "-nodisp", "-autoexit", "-loglevel", "error",
			"-volume", strconv.Itoa(min(100, volume*100/maxVolume)), path)
	}
	if bin, err := exec.LookPath("mpv"); err == nil {
		return startPlayer(bin, "--no-video", "--really-quiet",
			"--volume="+strconv.Itoa(min(100, volume*100/maxVolume)), path)
	}
	return errors.New("no audio player found (install pulseaudio-utils or pipewire)")
}

func startPlayer(bin string, args ...string) error {
	cmd := exec.Command(bin, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
