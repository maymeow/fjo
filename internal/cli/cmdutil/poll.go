package cmdutil

import (
	"context"
	"time"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/fjoerr"
)

// DefaultPollFailures is how many requests in a row may fail with a transient
// error before Poll gives up.
const DefaultPollFailures = 5

// PollOptions configures Poll.
type PollOptions struct {
	// Interval is the pause between two checks.
	Interval time.Duration
	// Timeout ends the loop with a timeout error; zero waits for ever.
	Timeout time.Duration
	// MaxFailures is the number of consecutive transient errors tolerated;
	// zero means DefaultPollFailures.
	MaxFailures int
	// Wait pauses for d or until ctx ends; nil sleeps on a timer.
	Wait func(ctx context.Context, d time.Duration) error
}

// Poll calls check until it reports done, the context ends, the timeout
// passes or check fails. A transient error (unavailable server, network
// failure) is retried up to MaxFailures times in a row; every other error
// ends the loop at once. Cancelling ctx gives an interrupted error and an
// elapsed Timeout a timeout error.
func Poll(ctx context.Context, opts PollOptions, check func(ctx context.Context) (done bool, err error)) error {
	wait := opts.Wait
	if wait == nil {
		wait = sleep
	}
	maxFailures := opts.MaxFailures
	if maxFailures < 1 {
		maxFailures = DefaultPollFailures
	}
	loopCtx := ctx
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		loopCtx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}
	failures := 0
	for {
		done, err := check(loopCtx)
		switch {
		case err == nil:
			failures = 0
		case loopCtx.Err() != nil:
			return pollEnded(ctx, opts.Timeout)
		case !api.IsTransient(err):
			return err
		default:
			failures++
			if failures >= maxFailures {
				return err
			}
		}
		if done {
			return nil
		}
		if err := wait(loopCtx, opts.Interval); err != nil {
			return pollEnded(ctx, opts.Timeout)
		}
	}
}

func pollEnded(ctx context.Context, timeout time.Duration) error {
	if ctx.Err() != nil {
		return fjoerr.Wrap(fjoerr.KindInterrupted, ctx.Err(), "interrupted")
	}
	return fjoerr.New(fjoerr.KindTimeout, "timed out after %s", timeout)
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
