package main

import "time"

// Windows can publish a new adapter and its routes in stages. Only repeat
// read-only checks, with at most 1.575 s of sleep per call.
func awaitWindowsRoute(check func() error, transient func(error) bool, pause func(time.Duration)) error {
	err := check()
	for _, ms := range [...]time.Duration{25, 50, 100, 200, 400, 400, 400} {
		if err == nil || !transient(err) {
			return err
		}
		pause(ms * time.Millisecond)
		err = check()
	}
	return err
}
