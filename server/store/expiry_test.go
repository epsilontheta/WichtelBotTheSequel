package store

import (
	"testing"
	"time"
)

func TestExpirySettings(t *testing.T) {
	e := ExpirySettings{
		CreatedTimeoutDuration: 24 * time.Hour,
		JoiningTimeoutDuration: 72 * time.Hour,
		PlayedTimeoutDuration:  48 * time.Hour,
	}
	if got := e.Longest(); got != 72*time.Hour {
		t.Errorf("Longest = %v, want 72h", got)
	}

	created := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for state, want := range map[GameState]time.Duration{Created: 24 * time.Hour, Joining: 72 * time.Hour, Played: 48 * time.Hour} {
		party := Party{Created: created.Unix(), State: state}
		if got := e.DeletedAt(party); !got.Equal(created.Add(want)) {
			t.Errorf("state %d: DeletedAt = %v, want %v", state, got, created.Add(want))
		}
	}
}
