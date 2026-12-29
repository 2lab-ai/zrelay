package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	serviceTools   = "/Library/PrivilegedHelperTools"
	serviceDaemons = "/Library/LaunchDaemons"
	launchctl      = "/bin/launchctl"
)

// serviceEntry runs the privileged side. launchd or an administrator starts it.
func serviceEntry(args []string) error {
	if os.Geteuid() != 0 {
		return os.ErrPermission
	}
	switch {
	case len(args) == 4 && args[0] == "--network-install":
		// The approval that installs the service also covers this connection,
		// even if macOS does not accept the service.
		err := installService(args[1])
		return errors.Join(err, networkHelper(args[2], args[3]))
	case len(args) == 2 && args[0] == "--network-service":
		return serveService(args[1])
	case len(args) == 1 && args[0] == "--network-remove":
		return removeServices()
	}
	return os.ErrInvalid
}

func serviceReady() bool {
	st, err := os.Lstat(serviceSocket(strconv.Itoa(os.Getuid())))
	return err == nil && st.Mode()&os.ModeSocket != 0
}

func serveService(uid string) error {
	want, ok := serviceUser(uid)
	if !ok {
		return os.ErrInvalid
	}
	peer, err := unix.GetsockoptXucred(0, unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	if err != nil {
		return err
	}
	if peer.Uid != want {
		return os.ErrPermission
	}
	c, err := net.FileConn(os.Stdin)
	if err != nil {
		return err
	}
	// launchd also connects standard output and error to the app. Writing there
	// after the app is gone would kill the helper before it restores the routes.
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	for fd := 0; fd < 3; fd++ {
		if err := unix.Dup2(int(null.Fd()), fd); err != nil {
			return err
		}
	}
	return answerService(c, networkHelper)
}

// rootOnly reports whether nobody but root can replace what a folder contains.
func rootOnly(dir string) error {
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	owner, ok := st.Sys().(*syscall.Stat_t)
	if !ok || !st.IsDir() || owner.Uid != 0 || st.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("%s is not protected", dir)
	}
	return nil
}

// publishRoot replaces a file at once. A running copy keeps its own.
func publishRoot(path string, mode os.FileMode, write func(io.Writer) error) error {
	if err := rootOnly(filepath.Dir(path)); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".zrelay-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = errors.Join(write(tmp), tmp.Chown(0, 0), tmp.Chmod(mode), tmp.Sync(), tmp.Close())
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func installService(uid string) error {
	if _, ok := serviceUser(uid); !ok {
		return os.ErrInvalid
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	label := serviceLabel(uid)
	tool, item := filepath.Join(serviceTools, label), filepath.Join(serviceDaemons, label+".plist")
	plist, err := servicePlist(tool, uid)
	if err != nil {
		return err
	}
	source, err := os.Open(exe)
	if err != nil {
		return err
	}
	defer source.Close()
	if err := os.Mkdir(serviceTools, 0755); err != nil && !os.IsExist(err) {
		return err
	}
	if err := publishRoot(tool, 0755, func(w io.Writer) error { _, err := io.Copy(w, source); return err }); err != nil {
		return err
	}
	if err := publishRoot(item, 0644, func(w io.Writer) error { _, err := w.Write(plist); return err }); err != nil {
		return err
	}
	_, _ = macRunTool(launchctl, "bootout", "system/"+label) // Usually there is none.
	_, _ = macRunTool(launchctl, "enable", "system/"+label)
	// launchd can still be busy with the one that just ended.
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(250 * time.Millisecond) {
		if _, err = macRunTool(launchctl, "bootstrap", "system", item); err == nil || time.Now().After(end) {
			return err
		}
	}
}

func removeServices() error {
	items, err := filepath.Glob(filepath.Join(serviceDaemons, serviceName+".*.plist"))
	if err != nil {
		return err
	}
	for _, item := range items {
		name := filepath.Base(item)
		uid := name[len(serviceName)+1 : len(name)-len(".plist")]
		if _, ok := serviceUser(uid); !ok {
			continue
		}
		_, _ = macRunTool(launchctl, "bootout", "system/"+serviceLabel(uid))
		for _, path := range []string{item, filepath.Join(serviceTools, serviceLabel(uid)), serviceSocket(uid)} {
			if e := os.Remove(path); e != nil && !os.IsNotExist(e) {
				err = errors.Join(err, e)
			}
		}
	}
	return err
}

// confirmPhone asks for a click, not for a password. Without an administrator
// prompt it is the only question on the Mac before another phone replaces the
// saved one.
func confirmPhone(ctx context.Context) error {
	_, err := macDialog(ctx, replaceScript, msg("Phone identity changed. Replace the saved phone and send this Mac’s traffic through the new one?", "휴대폰 식별자가 바뀌었습니다. 저장한 휴대폰을 교체하고 이 Mac의 통신을 새 휴대폰으로 보낼까요?"),
		msg("Cancel", "취소"), msg("Replace phone", "휴대폰 교체"))
	if err != nil {
		return errPhoneKept
	}
	return nil
}
