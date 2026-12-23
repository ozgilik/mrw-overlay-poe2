//go:build !windows && !linux

package overlay

import "image"

// Grip is the handle a box over the game is dragged by.
type Grip struct{ shown bool }

func NewGrip(func()) *Grip           { return &Grip{} }
func (g *Grip) Handle() uintptr      { return 0 }
func (g *Grip) Shown() bool          { return g.shown }
func (g *Grip) Show(image.Rectangle) { g.shown = true }
func (g *Grip) Hide()                { g.shown = false }
