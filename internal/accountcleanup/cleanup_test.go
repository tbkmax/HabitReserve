package accountcleanup

import (
	"context"
	"errors"
	"testing"
	"time"
)

type failingStore struct{}

func (failingStore) RunAccountCleanup(context.Context, time.Time) (Report, error) {
	return Report{}, errors.New("database unavailable")
}

func TestRunnerReportsFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	Runner{Store: failingStore{}, Interval: time.Millisecond, OnResult: func(err error) {
		select {
		case result <- err:
		default:
		}
	}}.Start(ctx)
	select {
	case err := <-result:
		if err == nil || err.Error() != "database unavailable" {
			t.Fatalf("observer received %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("observer did not receive cleanup failure")
	}
}
