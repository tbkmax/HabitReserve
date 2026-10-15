package accountcleanup

import (
	"context"
	"log/slog"
	"time"
)

type Policy struct {
	Enabled        bool      `json:"enabled"`
	InactivityDays int       `json:"inactivity_days"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type WhitelistEntry struct {
	UserID    int64     `json:"user_id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Reason    string    `json:"reason"`
	Protected bool      `json:"protected"`
	CreatedAt time.Time `json:"created_at"`
}

type Report struct {
	Enabled        bool      `json:"enabled"`
	InactivityDays int       `json:"inactivity_days"`
	Eligible       int64     `json:"eligible"`
	Deleted        int64     `json:"deleted"`
	RanAt          time.Time `json:"ran_at"`
}

type Store interface {
	RunAccountCleanup(context.Context, time.Time) (Report, error)
}

type Runner struct {
	Store    Store
	Interval time.Duration
	OnResult func(error)
}

func (r Runner) Start(ctx context.Context) {
	interval := r.Interval
	if interval <= 0 {
		interval = time.Hour
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case at := <-ticker.C:
				_, err := r.Store.RunAccountCleanup(ctx, at.UTC())
				if r.OnResult != nil {
					r.OnResult(err)
				}
				if err != nil {
					slog.Error("account cleanup job failed", "error", err)
				}
			}
		}
	}()
}
