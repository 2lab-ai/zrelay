package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const loginLabel = "ai.twolab.zrelay.connect"

func osLoginFile() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(home) {
		return "", errors.New("invalid home directory / 홈 디렉터리를 확인하세요")
	}
	return filepath.Join(home, "Library", "LaunchAgents", loginLabel+".plist"), nil
}

// launchd passes each argument directly. Run once at graphical login and
// leave the helper stopped if the user quits or it cannot start.
func loginBytes(exe, lang string) ([]byte, error) {
	return macLoginBytes(exe, lang, []string{exe, "-autostart", "run", "-lang", lang})
}

func wifiBytes(exe, lang string) ([]byte, error) {
	return macLoginBytes(exe, lang, []string{exe, "--wifi-run", "-lang", lang})
}

func macLoginBytes(exe, lang string, args []string) ([]byte, error) {
	if !filepath.IsAbs(exe) || !utf8.ValidString(exe) || strings.IndexFunc(exe, func(r rune) bool {
		return r < 0x20 || r == 0xfffe || r == 0xffff
	}) >= 0 || (lang != "en" && lang != "ko") {
		return nil, errors.New("invalid login settings / 로그인 설정을 확인하세요")
	}
	var b bytes.Buffer
	b.WriteString(xml.Header)
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>` + loginLabel + `</string>
  <key>LimitLoadToSessionType</key><string>Aqua</string>
  <key>RunAtLoad</key><true/>
  <key>ProgramArguments</key>
  <array>
`)
	for _, arg := range args {
		b.WriteString("    <string>")
		if err := xml.EscapeText(&b, []byte(arg)); err != nil {
			return nil, err
		}
		b.WriteString("</string>\n")
	}
	b.WriteString("  </array>\n</dict>\n</plist>\n")
	return b.Bytes(), nil
}
