// This unprivileged CI driver uses the Tailscale dialer without a daemon,
// state file, credentials or any external connection. Only the route fixture
// runs elevated. Test traffic terminates on a phone simulator on loopback.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"

	"tailscale.com/net/netmon"
	"tailscale.com/net/tsdial"
	"tailscale.com/types/logger"
	"tailscale.com/util/eventbus"
)

func main() {
	if err := verify(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func verify() error {
	if os.Getenv("RUNNER_ENVIRONMENT") != "github-hosted" || len(os.Args) != 2 {
		return errors.New("requires a disposable hosted runner and test binary")
	}
	b := eventbus.New()
	defer b.Close()
	m, err := netmon.New(b, logger.Discard)
	if err != nil {
		return err
	}
	defer m.Close()
	m.Start()
	d := tsdial.NewDialer(m)
	defer d.Close()
	current := func() string { return m.InterfaceState().DefaultRouteInterface }
	old := current()
	if !strings.HasPrefix(old, "en") {
		return errors.New("expected a physical default on startup")
	}
	waitFor := func(name string) bool {
		deadline := time.Now().Add(6 * time.Second)
		for time.Now().Before(deadline) {
			if current() == name {
				return true
			}
			time.Sleep(100 * time.Millisecond)
		}
		return false
	}
	cmd := exec.Command("/usr/bin/sudo", "-n", "/usr/bin/env", "ZRELAY_TEST_PRIMARY=1", "ZRELAY_TEST_SYSTEMDIAL=1", os.Args[1], "-test.v", "-test.timeout=45s", "-test.run=^TestMacPrimaryLive$")
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	scan := bufio.NewScanner(out)
	var dialErr error
	var ran bool
	for scan.Scan() {
		line := scan.Text()
		fmt.Println(line)
		if name, ok := strings.CutPrefix(line, "READY-SYSTEMDIAL "); ok && strings.HasPrefix(name, "utun") && !ran {
			ran = true
			if !waitFor(name) {
				dialErr = errors.New("Tailscale monitor missed new primary interface")
			} else {
				fmt.Println("running Tailscale monitor selected the new utun")
				dialErr = exchange(d)
			}
		}
	}
	err = cmd.Wait()
	if !ran {
		return errors.Join(errors.New("missing SystemDial test"), scan.Err(), err)
	}
	if !waitFor(old) {
		return errors.Join(errors.New("Tailscale monitor missed restoration"), err, dialErr)
	}
	fmt.Println("same Tailscale monitor returned to original interface")
	return errors.Join(dialErr, scan.Err(), err)
}

func exchange(d *tsdial.Dialer) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c, err := d.SystemDial(ctx, "tcp4", "203.0.113.7:443")
	if err != nil {
		return err
	}
	defer c.Close()
	if host, _, _ := net.SplitHostPort(c.LocalAddr().String()); host != "198.18.0.1" {
		return errors.New("unexpected SystemDial source")
	}
	c.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err = io.WriteString(c, "hello"); err != nil {
		return err
	}
	data := make([]byte, 5)
	if _, err = io.ReadFull(c, data); err != nil || string(data) != "world" {
		return errors.New("no test response")
	}
	fmt.Println("PASS SystemDial TCP/443 through utun and Connect packet loop, both directions")
	return nil
}
