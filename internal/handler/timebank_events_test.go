package handler

import (
	"testing"
	"time"

	"app/internal/user"
)

func TestTimeBankEventHubPublishesOnlyToMatchingUser(t *testing.T) {
	hub := newTimeBankEventHub()
	updates, unsubscribe := hub.subscribe(42)
	defer unsubscribe()
	hub.publish(7, user.TimeBankState{BalanceSeconds: 1})
	hub.publish(42, user.TimeBankState{BalanceSeconds: 99, Mode: "working"})

	select {
	case state := <-updates:
		if state.BalanceSeconds != 99 || state.Mode != "working" {
			t.Fatalf("unexpected state: %+v", state)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for HabitReserve update")
	}
}
