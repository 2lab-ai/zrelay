package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestMacIdentity(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "keys")
	var wg sync.WaitGroup
	var keys [8]*ecdsa.PrivateKey
	var codes [8]string
	for i := range keys {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			var err error
			keys[i], codes[i], err = macIdentity(dir)
			if err != nil {
				t.Error("could not load Mac identity")
			}
		}(i)
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	pub, err := x509.MarshalPKIXPublicKey(&keys[0].PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(pub)
	want := strings.ToUpper(hex.EncodeToString(digest[:6]))
	for i, k := range keys {
		if !k.Equal(keys[0]) || codes[i] != want[:4]+"-"+want[4:8]+"-"+want[8:] {
			t.Fatal("device identity changed or code mismatch")
		}
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatal("expected one key with no temp files")
	}
	path := filepath.Join(dir, macKeyFile)
	if runtime.GOOS != "windows" {
		if f, err := os.Stat(path); err != nil || f.Mode().Perm() != 0600 {
			t.Fatal("unsafe key permissions")
		}
		if err := os.Chmod(path, 0644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := macIdentity(dir); err != errMacKey {
			t.Fatal("accepted exposed key")
		}
		if err := os.Chmod(path, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path, path+".original"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path+".original", path); err != nil {
			t.Fatal(err)
		}
		if _, _, err := macIdentity(dir); err != errMacKey {
			t.Fatal("accepted symlink")
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := macIdentity(dir); err != errMacKey {
		t.Fatal("replaced corrupt key")
	}
}

func TestMacProof(t *testing.T) {
	const nonce = "0123456789abcdef0123456789abcdef"
	const session = "cafecafecafecafecafecafecafecafe"
	key, _, err := macIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, challenge, reply string
		status                 int
		approved               bool
		wantErr                error
	}{
		{"approved", nonce, "approved", 200, true, nil},
		{"once", nonce, "once", 200, false, errMacOnce},
		{"pending", nonce, "pending", 200, false, nil},
		{"denied", nonce, "approved", 403, false, errMacDenied},
		{"bad status", nonce, "approved", 500, false, errMacProof},
		{"bad reply", nonce, "approved\n", 200, false, errMacProof},
		{"upper case", strings.ToUpper(nonce), "", 0, false, errMacProof},
		{"oversize", nonce + "\n", "", 0, false, errMacProof},
		{"non hex", strings.Repeat("x", 32), "", 0, false, errMacProof},
		{"truncated", nonce[:31], "", 0, false, errMacProof},
		{"redirect", "", "", 0, false, errMacProof},
		{"link changed", nonce, "", 0, false, errMacProof},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := requests.Add(1)
				if r.Host != r.Context().Value(http.LocalAddrContextKey).(net.Addr).String() || r.Proto != "HTTP/1.1" {
					t.Error("invalid authority or HTTP version")
				}
				proof := r.Header.Get("X-ZRelay-Login")
				if n == 1 {
					if r.Method != "GET" || r.RequestURI != "/mac-challenge" || proof != "" {
						t.Error("malformed challenge request")
					}
					if tc.name == "redirect" {
						http.Redirect(w, r, "/other", 302)
						return
					}
					fmt.Fprint(w, tc.challenge)
					return
				}
				if n != 2 || tc.status == 0 || r.Method != "POST" || r.RequestURI != "/mac-login" || r.Header.Get("Content-Length") != "0" || len(r.TransferEncoding) != 0 {
					t.Error("unexpected login request")
					return
				}
				parts := strings.Split(proof, ".")
				if len(parts) != 3 || parts[0] != nonce || parts[1] != base64.StdEncoding.EncodeToString(pub) {
					t.Error("invalid proof format")
					return
				}
				sig, err := base64.StdEncoding.DecodeString(parts[2])
				digest := sha256.Sum256([]byte("zRelay-Mac-1 " + nonce + " " + session + " 127.0.0.1"))
				if err != nil || !ecdsa.VerifyASN1(&key.PublicKey, digest[:], sig) {
					t.Error("invalid signature")
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.reply)
			}))
			defer srv.Close()
			p := phone{host: "127.0.0.1", port: srv.Listener.Addr().(*net.TCPAddr).Port, link: linkID{address: "127.0.0.1"}, session: session, full: true}
			if p.port == discoveryPort {
				t.Skip("ephemeral server used the discovery port")
			}
			if ok, err := requestMacTrust(context.Background(), p, key); ok || err != errMacProof || requests.Load() != 0 {
				t.Fatal("loopback should not be eligible for trust")
			}
			ok, err := exchangeMacProof(context.Background(), p, key, func() bool { return tc.name != "link changed" || requests.Load() == 0 })
			if ok != tc.approved || err != tc.wantErr {
				t.Fatalf("unexpected result approved=%v err=%v", ok, err)
			}
			want := int32(1)
			if tc.status != 0 {
				want++
			}
			if requests.Load() != want {
				t.Error("wrong number of requests")
			}
		})
	}
}
