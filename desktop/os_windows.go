package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

func browserPaths() []string {
	var list []string
	for _, dir := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		root := os.Getenv(dir)
		if !filepath.IsAbs(root) {
			continue
		}
		list = append(list, filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe"), filepath.Join(root, "Google", "Chrome", "Application", "chrome.exe"))
	}
	return list
}

var kernel32 = syscall.NewLazyDLL("kernel32.dll")

const tunnelMTU = datagramMTU

// Never load an extra system DLL from the current working directory.
func windowsLib(name string) *syscall.LazyDLL {
	var path [512]uint16
	n, _, _ := kernel32.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&path[0])), uintptr(len(path)))
	if n == 0 || n >= uintptr(len(path)) {
		panic("Windows system directory unavailable")
	}
	return syscall.NewLazyDLL(filepath.Join(syscall.UTF16ToString(path[:]), name))
}

var user32 = windowsLib("user32.dll")
var windowOwner = user32.NewProc("GetWindowThreadProcessId")
var postMessage = user32.NewProc("PostMessageW")
var sendClose = syscall.NewCallback(func(hwnd, pid uintptr) uintptr {
	var owner uint32
	windowOwner.Call(hwnd, uintptr(unsafe.Pointer(&owner)))
	if uintptr(owner) == pid {
		postMessage.Call(hwnd, 0x0010, 0, 0)
	} // WM_CLOSE
	return 1
})

func closeBrowserProcess(p *os.Process) {
	user32.NewProc("EnumWindows").Call(sendClose, uintptr(p.Pid))
}

func openPage(url string) error {
	u, e := syscall.UTF16PtrFromString(url)
	if e != nil {
		return e
	}
	n, _, _ := windowsLib("shell32.dll").NewProc("ShellExecuteW").Call(0, 0, uintptr(unsafe.Pointer(u)), 0, 0, 1)
	if n <= 32 {
		return fmt.Errorf(msg("Could not open the default browser (%d)", "기본 브라우저 실행 실패 (%d)"), n)
	}
	return nil
}

func gatewayCandidates(_ context.Context) gatewayTable {
	var n uint32
	if syscall.GetAdaptersInfo(nil, &n) != syscall.ERROR_BUFFER_OVERFLOW || n == 0 || n > 4<<20 {
		return nil
	}
	buf := make([]byte, n)
	info := (*syscall.IpAdapterInfo)(unsafe.Pointer(&buf[0]))
	if syscall.GetAdaptersInfo(info, &n) != nil {
		return nil
	}
	list := make(gatewayTable)
	for a := info; a != nil; a = a.Next {
		index := int(a.Index)
		for _, item := range []*syscall.IpAddrString{&a.DhcpServer, &a.GatewayList} {
			ip := net.ParseIP(strings.TrimRight(string(item.IpAddress.String[:]), "\x00"))
			if ip.To4() != nil && ip.IsPrivate() {
				list[index] = append(list[index], ip)
			}
		}
	}
	runtime.KeepAlive(buf)
	return list
}

type winDriver struct{}

func osDriver() proxyDriver       { return winDriver{} }
func (winDriver) slots() []string { return []string{"wininet-user-lan"} }

func (winDriver) preflight(addr string) error {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		return unsupportedSystem
	}
	// Refuse machine-wide proxy management. Leave policy and registry intact.
	path, _ := syscall.UTF16PtrFromString("SOFTWARE\\Policies\\Microsoft\\Windows\\CurrentVersion\\Internet Settings")
	var k syscall.Handle
	e := syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, path, 0, syscall.KEY_QUERY_VALUE, &k)
	if e == syscall.ERROR_FILE_NOT_FOUND {
		return nil
	}
	if e != nil {
		return settingsConflict
	}
	defer syscall.RegCloseKey(k)
	name, _ := syscall.UTF16PtrFromString("ProxySettingsPerUser")
	var value, kind uint32
	n := uint32(4)
	e = syscall.RegQueryValueEx(k, name, nil, &kind, (*byte)(unsafe.Pointer(&value)), &n)
	if e == syscall.ERROR_FILE_NOT_FOUND {
		return nil
	}
	if e != nil || kind != syscall.REG_DWORD || n != 4 || value != 1 {
		return settingsConflict
	}
	return nil
}

// INTERNET_PER_CONN_OPTION_LISTW with inline, correctly typed union members
// for flags, server and PAC URL, in that order. 64-bit builds only.
type proxyFields struct {
	flagKey   uint32
	flags     uint64
	serverKey uint32
	server    *uint16
	urlKey    uint32
	url       *uint16
}
type optionList struct {
	size          uint32
	name          *uint16
	count, failed uint32
	fields        *proxyFields
}

var wininet = windowsLib("wininet.dll")
var setInternet = wininet.NewProc("InternetSetOptionW")
var getInternet = wininet.NewProc("InternetQueryOptionW")

func perConnection(fields *proxyFields, writing bool) error {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		return unsupportedSystem
	}
	l := optionList{count: 3, fields: fields}
	l.size = uint32(unsafe.Sizeof(l))
	var ok uintptr
	var err error
	if writing {
		// Write only flags + server. Do not alter exceptions or auto config.
		l.count = 2
		ok, _, err = setInternet.Call(0, 75, uintptr(unsafe.Pointer(&l)), uintptr(l.size))
	} else {
		n := l.size
		ok, _, err = getInternet.Call(0, 75, uintptr(unsafe.Pointer(&l)), uintptr(unsafe.Pointer(&n)))
	}
	runtime.KeepAlive(fields)
	if ok == 0 {
		return fmt.Errorf(msg("WinINet proxy settings failed (%w)", "WinINet 프록시 설정 실패: %w"), err)
	}
	return nil
}

func readInternetString(p *uint16) string {
	if p == nil {
		return ""
	}
	defer kernel32.NewProc("GlobalFree").Call(uintptr(unsafe.Pointer(p)))
	n, _, _ := kernel32.NewProc("lstrlenW").Call(uintptr(unsafe.Pointer(p)))
	return syscall.UTF16ToString(unsafe.Slice(p, int(n)))
}
func (winDriver) read(string) (proxyOption, error) {
	f := proxyFields{flagKey: 10, serverKey: 2, urlKey: 4} // FLAGS_UI, PROXY_SERVER, AUTOCONFIG_URL
	err := perConnection(&f, false)
	addr, pac := readInternetString(f.server), readInternetString(f.url)
	if err != nil {
		return proxyOption{}, err
	}
	if pac != "" || f.flags&^uint64(3) != 0 || f.flags == 0 {
		return proxyOption{}, settingsConflict
	}
	return proxyOption{f.flags&2 != 0, addr}, nil
}
func setUserProxy(addr string) error {
	server, err := syscall.UTF16PtrFromString(addr)
	if err != nil {
		return err
	}
	flags := uint64(1) // DIRECT
	if addr != "" {
		flags |= 2
	} // PROXY
	f := proxyFields{flagKey: 1, flags: flags, serverKey: 2, server: server}
	if err = perConnection(&f, true); err != nil {
		return err
	}
	setInternet.Call(0, 39, 0, 0) // SETTINGS_CHANGED
	setInternet.Call(0, 37, 0, 0) // REFRESH
	return nil
}
func (winDriver) enable(_, addr string) error { return setUserProxy(addr) }
func (winDriver) disable(string) error        { return setUserProxy("") }
