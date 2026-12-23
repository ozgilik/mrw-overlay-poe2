// Package docrules is what everything shared through the profile server has
// in common (crafts, farms): how a document is read, and what an author's
// own text, account name, id and game version may look like. The app and the
// server check by the same code.
package docrules

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"poe2filter/internal/filter"
)

var (
	idRE     = regexp.MustCompile(`^[a-z2-7]{8,16}$`)
	authorRE = regexp.MustCompile(`^[^\s#]{1,40}#[0-9]{4}$`)
	gameRE   = regexp.MustCompile(`^(?:[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}[a-z]?)?$`)
	// An address in one of the author's texts. The pages refuse it before
	// sending (sharedoc.mjs and farmShare.ts, the same expression).
	linkRE = regexp.MustCompile(`(?i)://|www\.|\b[\w-]+\.(?:com|net|org|gg|io|me|ru|cn|tv|co|xyz|shop|store|link|site|online)\b`)
)

// Decode reads JSON strictly: no unknown fields, nothing after it.
func Decode(data []byte, v any) error {
	if !utf8.Valid(data) {
		return errors.New("not UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("data after the document")
	}
	return nil
}

// ValidID reports whether id looks like one the server gives out.
func ValidID(id string) bool { return idRE.MatchString(id) }

// ValidAuthor reports whether name is a PoE account name ("Name#1234") that
// can stand as an author.
func ValidAuthor(name string) bool {
	return authorRE.MatchString(name) && Plain("author", name, 45) == nil
}

// ValidGame reports whether v is a version of the game ("1.0.0c"), or "" for
// one not known.
func ValidGame(v string) bool { return gameRE.MatchString(v) }

// Patch is a game version without the letter of its hotfix: what was made in
// 1.0.0b and in 1.0.0c is of one patch.
func Patch(game string) string { return strings.TrimRight(game, "abcdefghijklmnopqrstuvwxyz") }

// Within reports whether v is a number from min to max.
func Within(v, min, max float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= min && v <= max
}

// Text refuses an address, and what Plain does.
func Text(name, s string, max int) error {
	if err := Plain(name, s, max); err != nil {
		return err
	}
	if linkRE.MatchString(s) {
		return fmt.Errorf("%s contains a link", name)
	}
	return nil
}

// Plain refuses control characters (line breaks included) and text longer
// than max characters.
func Plain(name, s string, max int) error {
	if utf8.RuneCountInString(s) > max {
		return fmt.Errorf("%s longer than %d characters", name, max)
	}
	if filter.CleanText(s) != strings.TrimSpace(s) {
		return fmt.Errorf("%s contains control characters", name)
	}
	return nil
}

// Paragraphs is Text for one that may run over up to lines lines.
func Paragraphs(name, s string, max, lines int) error {
	if utf8.RuneCountInString(s) > max {
		return fmt.Errorf("%s longer than %d characters", name, max)
	}
	list := strings.Split(s, "\n")
	if len(list) > lines {
		return fmt.Errorf("%s longer than %d lines", name, lines)
	}
	for _, line := range list {
		if err := Text(name, line, max); err != nil {
			return err
		}
	}
	return nil
}
