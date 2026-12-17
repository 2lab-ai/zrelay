package main

import (
	"os"
	"testing"
)

func TestInvalidShortcutArguments(t *testing.T) {
	for _, path := range []string{"Connect.exe", "C:\\test.bat", "C:\\%PATH%\\Connect.exe", "\\\\server\\zrelay\\Connect.exe"} {
		if _, err := loginBytes(path, "en"); err == nil {
			t.Fatal("invalid shortcut target", path)
		}
	}
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loginBytes(path, "en -system"); err == nil {
		t.Fatal("invalid login language")
	}
}

// The real Windows API creates the shortcut in a disposable directory.
// This test never writes to the user's Startup folder or launches the target.
func TestWindowsShortcutEncoding(t *testing.T) {
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = loginBytes(path, "ko"); err != nil {
		t.Fatal(err)
	}
}
