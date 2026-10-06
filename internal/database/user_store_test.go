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

func TestTimeBankStatsCarriesPartialSecondsAcrossSessions(t *testing.T) {
	now := time.Date(2026, time.October, 6, 12, 0, 0, 0, time.UTC)
	sessions := []user.TimeBankSession{
		{Mode: "working", StartedAt: now.Add(-2 * time.Second), EndedAt: now.Add(-1400 * time.Millisecond), DurationMilliseconds: 600},
		{Mode: "working", StartedAt: now.Add(-time.Second), EndedAt: now.Add(-400 * time.Millisecond), DurationMilliseconds: 600},
	}
	stats := calculateTimeBankStats(1, sessions, now)
	if stats.WorkSeconds != 1 || stats.Day.WorkSeconds != 1 || stats.History[len(stats.History)-1].BalanceSeconds != 1 {
		t.Fatalf("partial sessions lost time: %+v", stats)
	}
	if wholeSecondsFromMilliseconds(-1) != 0 || wholeSecondsFromMilliseconds(-1001) != -1 {
		t.Fatal("negative millisecond balances must count complete seconds")
	}
}

func TestAcceptedTimeBankActionAt(t *testing.T) {
	now := time.Date(2026, time.September, 24, 12, 0, 0, 0, time.UTC)
	anchor := now.Add(-time.Hour)
	reported := now.Add(-2 * time.Second)
	if got := acceptedTimeBankActionAt(now, anchor, &reported); !got.Equal(reported) {
		t.Fatalf("accepted action time = %s, want %s", got, reported)
	}

	tooOld := now.Add(-maxClientActionAge - time.Second)
	if got := acceptedTimeBankActionAt(now, anchor, &tooOld); !got.Equal(now) {
		t.Fatalf("old action time = %s, want server time %s", got, now)
	}

	future := now.Add(time.Second)
	if got := acceptedTimeBankActionAt(now, anchor, &future); !got.Equal(now) {
		t.Fatalf("future action time = %s, want clamped server time %s", got, now)
	}

	recentAnchor := now.Add(-time.Second)
	beforeAnchor := now.Add(-2 * time.Second)
	if got := acceptedTimeBankActionAt(now, recentAnchor, &beforeAnchor); !got.Equal(recentAnchor) {
		t.Fatalf("pre-anchor action time = %s, want anchor %s", got, recentAnchor)
	}
}
