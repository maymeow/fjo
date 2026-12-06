package cmdutil_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/maymeow/fjo/internal/cli/cmdutil"
	"github.com/maymeow/fjo/internal/fjoerr"
)

func immediately(ctx context.Context, _ time.Duration) error { return ctx.Err() }

func TestPollStopsWhenDone(t *testing.T) {
	calls := 0
	err := cmdutil.Poll(t.Context(), cmdutil.PollOptions{Wait: immediately}, func(context.Context) (bool, error) {
		calls++
		return calls == 3, nil
	})
	if err != nil || calls != 3 {
		t.Fatalf("err %v after %d calls", err, calls)
	}
}

func TestPollWaitsTheIntervalBetweenChecks(t *testing.T) {
	var waits []time.Duration
	wait := func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}
	calls := 0
	err := cmdutil.Poll(t.Context(), cmdutil.PollOptions{Interval: 4 * time.Second, Wait: wait}, func(context.Context) (bool, error) {
		calls++
		return calls == 3, nil
	})
	if err != nil || len(waits) != 2 || waits[0] != 4*time.Second {
		t.Fatalf("err %v, waits %v", err, waits)
	}
}

func TestPollToleratesTransientErrorsUntilTheLimit(t *testing.T) {
	transient := fjoerr.New(fjoerr.KindUnavailable, "down")
	calls := 0
	err := cmdutil.Poll(t.Context(), cmdutil.PollOptions{Wait: immediately, MaxFailures: 3}, func(context.Context) (bool, error) {
		calls++
		if calls == 3 {
			return true, nil
		}
		return false, transient
	})
	if err != nil {
		t.Fatalf("two failures in a row are within the limit: %v", err)
	}
	calls = 0
	err = cmdutil.Poll(t.Context(), cmdutil.PollOptions{Wait: immediately, MaxFailures: 3}, func(context.Context) (bool, error) {
		calls++
		return false, transient
	})
	if !errors.Is(err, transient) || calls != 3 {
		t.Fatalf("err %v after %d calls", err, calls)
	}
}

func TestPollResetsTheFailureCountAfterASuccess(t *testing.T) {
	transient := fjoerr.New(fjoerr.KindUnavailable, "down")
	calls := 0
	err := cmdutil.Poll(t.Context(), cmdutil.PollOptions{Wait: immediately, MaxFailures: 2}, func(context.Context) (bool, error) {
		calls++
		switch calls {
		case 1, 3, 5:
			return false, transient
		case 6:
			return true, nil
		}
		return false, nil
	})
	if err != nil {
		t.Fatalf("failures were never consecutive: %v", err)
	}
}

func TestPollFailsAtOnceOnOtherErrors(t *testing.T) {
	for _, kind := range []fjoerr.Kind{fjoerr.KindAuth, fjoerr.KindForbidden, fjoerr.KindNotFound, fjoerr.KindGeneral} {
		calls := 0
		err := cmdutil.Poll(t.Context(), cmdutil.PollOptions{Wait: immediately}, func(context.Context) (bool, error) {
			calls++
			return false, fjoerr.New(kind, "no")
		})
		if fjoerr.KindOf(err) != kind || calls != 1 {
			t.Errorf("%s: %v after %d calls", kind, err, calls)
		}
	}
}

func TestPollDoesNotRetryACertificateError(t *testing.T) {
	calls := 0
	err := cmdutil.Poll(t.Context(), cmdutil.PollOptions{Wait: immediately}, func(context.Context) (bool, error) {
		calls++
		return false, fjoerr.Wrap(fjoerr.KindUnavailable, &tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}}, "TLS certificate is not trusted")
	})
	if fjoerr.KindOf(err) != fjoerr.KindUnavailable || calls != 1 {
		t.Errorf("%v after %d calls, a permanent TLS failure must end the loop at once", err, calls)
	}
}

func TestPollTimeout(t *testing.T) {
	untilDeadline := func(ctx context.Context, _ time.Duration) error {
		<-ctx.Done()
		return ctx.Err()
	}
	err := cmdutil.Poll(t.Context(), cmdutil.PollOptions{Timeout: 20 * time.Millisecond, Wait: untilDeadline}, func(context.Context) (bool, error) {
		return false, nil
	})
	if fjoerr.KindOf(err) != fjoerr.KindTimeout {
		t.Fatalf("%v", err)
	}
}

func TestPollTimeoutDuringACheck(t *testing.T) {
	err := cmdutil.Poll(t.Context(), cmdutil.PollOptions{Timeout: 20 * time.Millisecond}, func(ctx context.Context) (bool, error) {
		<-ctx.Done()
		return false, fjoerr.New(fjoerr.KindUnavailable, "request aborted")
	})
	if fjoerr.KindOf(err) != fjoerr.KindTimeout {
		t.Fatalf("%v", err)
	}
}

func TestPollInterruptLeavesNoGoroutine(t *testing.T) {
	before := runtime.NumGoroutine()
	for range 20 {
		ctx, cancel := context.WithCancel(t.Context())
		calls := 0
		err := cmdutil.Poll(ctx, cmdutil.PollOptions{Timeout: time.Hour, Wait: immediately}, func(context.Context) (bool, error) {
			if calls++; calls == 2 {
				cancel()
			}
			return false, nil
		})
		cancel()
		if fjoerr.KindOf(err) != fjoerr.KindInterrupted {
			t.Fatalf("%v", err)
		}
	}
	deadline := time.Now().Add(time.Second)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if after := runtime.NumGoroutine(); after > before {
		t.Errorf("%d goroutines before, %d after", before, after)
	}
}
