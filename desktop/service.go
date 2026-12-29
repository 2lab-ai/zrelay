package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// The Mac keeps one administrator approval as a small launchd service. launchd
// owns the socket, which only the user who installed it can open, and starts
// the root-owned copy of Connect for each connection. Nothing runs in between.
//
//	app to service    "<port> <request digest>"
//	service to app    "ok", then nothing until the helper is gone
//
// The rest is the protocol of --network-helper on the port that the app named.

// serviceVersion names everything the app and an installed service exchange:
// this handshake, networkRequest, the control lines and linkStats. Raise it
// only if one of them or the privileged side itself has to change, since every
// Mac then asks for its administrator once more. main.swift has the same path.
const serviceVersion = "1"

const (
	serviceName   = "ai.twolab.zrelay.network"
	serviceAnswer = 30 * time.Second // The first start can wait for a scan by macOS.
)

var errServiceMissing = errors.New("zRelay network service is not installed")

func serviceLabel(uid string) string { return serviceName + "." + uid }

func serviceSocket(uid string) string {
	return "/var/run/" + serviceLabel(uid) + ".v" + serviceVersion + ".sock"
}

// serviceUser accepts the exact decimal form of an ordinary user's ID.
func serviceUser(s string) (uint32, bool) {
	n, err := strconv.ParseUint(s, 10, 32)
	return uint32(n), err == nil && n > 0 && strconv.FormatUint(n, 10) == s
}

func servicePlist(exe, uid string) ([]byte, error) {
	if _, ok := serviceUser(uid); !ok {
		return nil, errors.New("invalid user ID")
	}
	var path bytes.Buffer
	if err := xml.EscapeText(&path, []byte(exe)); err != nil {
		return nil, err
	}
	// 384 is 0600. Without ProcessType, launchd slows down the tunnel.
	return []byte(xml.Header + `<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>` + serviceLabel(uid) + `</string>
  <key>AssociatedBundleIdentifiers</key><string>ai.twolab.zrelay.connect</string>
  <key>ProgramArguments</key>
  <array>
    <string>` + path.String() + `</string>
    <string>--network-service</string>
    <string>` + uid + `</string>
  </array>
  <key>ProcessType</key><string>Interactive</string>
  <key>inetdCompatibility</key><dict><key>Wait</key><false/></dict>
  <key>Sockets</key>
  <dict>
    <key>Control</key>
    <dict>
      <key>SockPathName</key><string>` + serviceSocket(uid) + `</string>
      <key>SockPathOwner</key><integer>` + uid + `</integer>
      <key>SockPathMode</key><integer>384</integer>
    </dict>
  </dict>
</dict>
</plist>
`), nil
}

// askService has the installed service start a helper, and returns when that
// helper is gone. errServiceMissing means that no helper was started.
func askService(ctx context.Context, path, port, hash string) error {
	c, err := net.DialTimeout("unix", path, 3*time.Second)
	if err != nil {
		return errServiceMissing
	}
	defer c.Close()
	defer context.AfterFunc(ctx, func() { c.Close() })()
	c.SetDeadline(time.Now().Add(serviceAnswer))
	in := bufio.NewReaderSize(c, 1024)
	_, err = fmt.Fprintln(c, port, hash)
	if err == nil {
		var line []byte
		if line, err = in.ReadSlice('\n'); err == nil && string(line) != "ok\n" {
			err = errServiceMissing
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return errServiceMissing
	}
	c.SetDeadline(time.Time{})
	line, _ := in.ReadSlice('\n')
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if len(line) > 0 {
		return fmt.Errorf("zRelay network service: %q", bytes.TrimSpace(line))
	}
	return nil
}

// answerService handles the one connection of a service process.
func answerService(c net.Conn, help func(port, hash string) error) error {
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	line, err := bufio.NewReaderSize(c, 128).ReadSlice('\n')
	if err != nil {
		return err
	}
	port, hash, _ := strings.Cut(string(line[:len(line)-1]), " ")
	if portNumber(port) == 0 || len(hash) != 64 || !hex32(hash[:32]) || !hex32(hash[32:]) {
		return errors.New("invalid service request")
	}
	if _, err := fmt.Fprintln(c, "ok"); err != nil {
		return err
	}
	c.SetDeadline(time.Time{})
	if err = help(port, hash); err != nil {
		c.SetWriteDeadline(time.Now().Add(time.Second))
		fmt.Fprintln(c, strings.ReplaceAll(err.Error(), "\n", " "))
	}
	return err
}
