// This unprivileged CI driver uses the Tailscale dialer without a daemon,
// state file or credentials. Only the route fixture
// runs elevated. The optional public key check uses normal TLS verification.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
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
	keyCheck := os.Getenv("ZRELAY_TEST_CONTROL_KEY") == "1"
	args := []string{"-n", "/usr/bin/env", "ZRELAY_TEST_PRIMARY=1", "ZRELAY_TEST_SYSTEMDIAL=1"}
	if keyCheck {
		args = append(args, "ZRELAY_TEST_CONTROL_KEY=1")
	}
	cmd := exec.Command("/usr/bin/sudo", append(args, os.Args[1], "-test.v", "-test.timeout=45s", "-test.run=^TestMacPrimaryLive$")...)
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
				if dialErr == nil && keyCheck {
					dialErr = checkControlKey(d)
				}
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

// Route the TLS stream through the test-only address. The phone simulator
// maps this one destination to the official control server over IPv4.
func checkControlKey(d *tsdial.Dialer) error {
	client := http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if address != "controlplane.tailscale.com:443" {
				return nil, errors.New("unexpected public endpoint")
			}
			c, err := d.SystemDial(ctx, "tcp4", "203.0.113.7:443")
			if err == nil {
				if host, _, _ := net.SplitHostPort(c.LocalAddr().String()); host != "198.18.0.1" {
					c.Close()
					return nil, errors.New("public key request missed utun")
				}
			}
			return c, err
		}},
	}
	res, err := client.Get("https://controlplane.tailscale.com/key?v=148")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var response struct{ PublicKey string }
	if res.StatusCode != 200 || res.TLS == nil || len(res.TLS.VerifiedChains) == 0 || json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&response) != nil || response.PublicKey == "" {
		return fmt.Errorf("control key validation failed (HTTP %d)", res.StatusCode)
	}
	fmt.Println("PASS SystemDial through Connect to controlplane.tailscale.com/key?v=148: TLS verified, HTTP 200, public key present")
	return nil
}
