package media

import (
	"errors"
	"testing"
	"time"
)

func TestBackoff(t *testing.T) {
	if Backoff(0) != 1*time.Second || Backoff(1) != 2*time.Second || Backoff(2) != 4*time.Second {
		t.Fatalf("backoff: %v %v %v", Backoff(0), Backoff(1), Backoff(2))
	}
}

func TestRunWithRetrySucceedsThirdTry(t *testing.T) {
	n := 0
	err := RunWithRetry(3, func() error {
		n++
		if n < 3 {
			return errors.New("fail")
		}
		return nil
	}, func(time.Duration) {})
	if err != nil || n != 3 {
		t.Fatalf("want success on 3rd try, n=%d err=%v", n, err)
	}
}

func TestRunWithRetryExhausts(t *testing.T) {
	n := 0
	err := RunWithRetry(3, func() error { n++; return errors.New("always") }, func(time.Duration) {})
	if err == nil || n != 3 {
		t.Fatalf("want failure after 3 attempts, n=%d err=%v", n, err)
	}
}
