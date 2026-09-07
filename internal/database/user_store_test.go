package database

import (
	"testing"
	"time"

	"app/internal/user"
)

func TestCalculateTimeBankStats(t *testing.T) {
	now := time.Date(2026, time.September, 7, 12, 0, 0, 0, time.UTC)
	sessions := []user.TimeBankSession{
		{Mode: "working", StartedAt: now.Add(-2 * time.Hour), EndedAt: now.Add(-time.Hour), DurationSeconds: 3600},
		{Mode: "playing", StartedAt: now.Add(-time.Hour), EndedAt: now.Add(-30 * time.Minute), DurationSeconds: 1800},
	}
	stats := calculateTimeBankStats(1800, sessions, now)
	if stats.SessionCount != 2 || stats.WorkSeconds != 3600 || stats.PlaySeconds != 1800 || stats.TotalSeconds != 5400 {
		t.Fatalf("unexpected totals: %+v", stats)
	}
	if stats.Day.TotalSeconds != 5400 || stats.Week.TotalSeconds != 5400 || stats.Month.TotalSeconds != 5400 {
		t.Fatalf("unexpected period totals: day=%+v week=%+v month=%+v", stats.Day, stats.Week, stats.Month)
	}
	if len(stats.History) != 5 || stats.History[0].BalanceSeconds != 0 || stats.History[len(stats.History)-1].BalanceSeconds != 1800 {
		t.Fatalf("unexpected history: %+v", stats.History)
	}
}
