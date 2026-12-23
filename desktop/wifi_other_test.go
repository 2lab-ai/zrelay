//go:build !darwin

package main

import (
	"errors"
	"fmt"
	"os"
	"testing"
)

func TestHelperFailureCodes(t *testing.T) {
	for want, err := range map[string]error{
		"failure adapter":  fmt.Errorf("private detail: %w", adapterError{os.ErrNotExist}),
		"failure dns":      errors.Join(routeDNSError, os.ErrNotExist),
		"failure routes":   os.ErrExist,
		"failure rollback": errors.Join(routeDNSError, rollbackResult(os.ErrExist)),
		"failure link":     errPhoneSilent,
		"failure approval": fullUnavailable,
	} {
		if got := helperFailure(err); got != want {
			t.Errorf("%q, wanted %q", got, want)
		}
	}
}
