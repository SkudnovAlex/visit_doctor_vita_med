package scheduler

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"
	"time"
)

func TestRunImmediateAndRepeatsAfterError(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	calls := 0
	Run(ctx, Settings{Interval: 5 * time.Millisecond}, func(context.Context) error {
		calls++
		if calls == 3 {
			cancel()
		}
		return errors.New("temporary error")
	})
	if calls != 3 {
		t.Fatalf("calls=%d", calls)
	}
}
func TestRunAlreadyCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	Run(ctx, Settings{Interval: time.Hour}, func(context.Context) error { t.Fatal("called after cancellation"); return nil })
}
func TestRunCancelsWaitingTimer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		Run(ctx, Settings{Interval: time.Hour}, func(context.Context) error { cancel(); return nil })
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timer blocked cancellation")
	}
}
func TestRunSlowJobsDoNotOverlap(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	interval := 5 * time.Millisecond
	var starts, finishes []time.Time
	Run(ctx, Settings{Interval: interval}, func(ctx context.Context) error {
		starts = append(starts, time.Now())
		if len(starts) == 2 {
			cancel()
			return ctx.Err()
		}
		time.Sleep(2 * interval)
		finishes = append(finishes, time.Now())
		return nil
	})
	if len(starts) != 2 || len(finishes) != 1 || starts[1].Sub(finishes[0]) < interval {
		t.Fatalf("wrong slow job scheduling: starts=%v finishes=%v", starts, finishes)
	}
}

func TestRunLogsOnlyErrorChangesAndRecovery(t *testing.T) {
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(previous)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	calls := 0
	Run(ctx, Settings{Interval: time.Millisecond}, func(context.Context) error {
		calls++
		switch calls {
		case 1, 2:
			return errors.New("offline")
		case 3:
			return nil
		case 4:
			return errors.New("offline")
		default:
			cancel()
			return nil
		}
	})
	if strings.Count(output.String(), "Ошибка проверки:") != 2 || strings.Count(output.String(), "восстановлена") != 1 {
		t.Fatalf("error spam: %s", output.String())
	}
}
