//go:build !windows && !linux

package overlay

import (
	"errors"
	"image"
)

func CopyItem() error           { return errors.New("item copy is only supported on Windows") }
func EscapeDown() bool          { return false }
func AltDown() bool             { return false }
func CopyUnderAlt() bool        { return false }
func ClipboardSequence() uint32 { return 0 }
func CopyAdvancedItem() (release func(), err error) {
	return func() {}, errors.New("advanced item copy is only supported on Windows")
}
func CursorPosition() (int, int, bool) { return 0, 0, false }
func CaptureGameClient() (*image.RGBA, image.Rectangle, error) {
	return nil, image.Rectangle{}, errors.New("screen reading is only supported on Windows")
}
func CaptureScreenRect(image.Rectangle) (*image.RGBA, error) {
	return nil, errors.New("screen reading is only supported on Windows")
}
func MoveCursor(int, int) bool              { return false }
func MouseButtonDown() bool                 { return false }
func ExcludeFromCapture(uintptr, bool) bool { return false }
func ReadGameText() ([]OcrLine, int, int, error) {
	return nil, 0, 0, errors.New("screen text reading is only supported on Windows")
}
func recognizeRGBA(*image.RGBA) ([]OcrLine, error) {
	return nil, errors.New("screen text reading is only supported on Windows")
}
func PasteChatLine() {}
func ReadGamePanels([]string, func(), func(*image.RGBA, int) bool) (GamePanels, image.Rectangle, error) {
	return GamePanels{}, image.Rectangle{}, errors.New("screen text reading is only supported on Windows")
}
func ClickOrEscape() bool { return false }

// SetOCRLanguage has no recognizer to set off Windows.
func SetOCRLanguage(string) {}

// OCRLanguageInstalled is false: there is no recognizer off Windows.
func OCRLanguageInstalled(string) bool { return false }

func LeftButtonDown() bool { return false }
