package main

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestAwaitWindowsRoute(t *testing.T) {
	pending := errors.New("not ready")
	conflict := errors.New("conflict")
	last := fmt.Errorf("last check: %w", pending)
	for _, tc := range []struct {
		name    string
		results []error
	}{
		{"ready", []error{nil}},
		{"permanent", []error{conflict}},
		{"becomes ready", []error{pending, last, nil}},
		{"becomes permanent", []error{pending, conflict}},
		{"ready on final check", []error{pending, pending, pending, pending, pending, pending, pending, nil}},
		{"timeout", []error{pending, pending, pending, pending, pending, pending, pending, last}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checks, pauses := 0, 0
			var total time.Duration
			got := awaitWindowsRoute(func() error {
				if checks >= len(tc.results) || pauses != checks {
					t.Fatalf("unexpected check after %d checks and %d pauses", checks, pauses)
				}
				checks++
				return tc.results[checks-1]
			}, func(err error) bool {
				return errors.Is(err, pending)
			}, func(d time.Duration) {
				want := time.Duration(min(25<<pauses, 400)) * time.Millisecond
				if d != want || checks != pauses+1 {
					t.Fatalf("pause %d after %d checks: got %v, want %v", pauses, checks, d, want)
				}
				pauses++
				total += d
			})
			if got != tc.results[len(tc.results)-1] || checks != len(tc.results) || pauses != checks-1 || total > 2*time.Second {
				t.Fatalf("got %v after %d checks and %d pauses totaling %v", got, checks, pauses, total)
			}
		})
	}
}
