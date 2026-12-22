package app

import (
	"context"
	"log"
	"time"

	"poe2filter/internal/storeupdate"
)

// storeUpdateLoop asks the Microsoft Store shortly after the start and then
// every storeupdate.Interval. It only looks: installing is the player's click.
func (s *AppService) storeUpdateLoop(ctx context.Context) {
	wait := 30 * time.Second
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = storeupdate.Interval
		if st, err := s.storeUpdate.Check(); err == nil && st.Status == "available" &&
			s.notifyStoreUpdate != nil && s.storeUpdate.TakeNotification() {
			s.notifyStoreUpdate()
		}
	}
}

// installStoreUpdate installs the Store's version. Windows may end the process
// without a shutdown, so unsaved times are written first.
func (s *AppService) installStoreUpdate() error {
	if err := s.speedrun.Flush(); err != nil {
		log.Printf("speedrun: save: %v", err)
	}
	var window uintptr
	if w := s.dialogOwner(); w != nil {
		window = winHandle(w)
	}
	return s.storeUpdate.Install(window)
}
