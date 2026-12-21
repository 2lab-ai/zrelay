package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMacGrantNeedsMatchingPhoneSignature(t *testing.T) {
	for status, want := range map[int]error{403: errMacDenied, 503: errApprovalUnavailable, 409: errMacProof, 429: errShortCodeLimited, 410: errShortCodeInvalid, 507: errPhoneBudget} {
		if approvalFailure(status) != want {
			t.Fatalf("approval response %d misclassified", status)
		}
	}
	t.Run("mac-approve", func(t *testing.T) { testDeviceGrant(t, false) })
	t.Run("connect-approve", func(t *testing.T) { testDeviceGrant(t, true) })
}

func testDeviceGrant(t *testing.T, temporary bool) {
	path, prefix := "/mac-approve", "zRelay-Mac-2"
	if temporary {
		path, prefix = "/connect-approve", "zRelay-Connect-2"
	}
	for _, tc := range []struct {
		name, state string
		ok          bool
		want        error
	}{
		{"first grant", "once", true, nil}, {"saved", "approved", true, nil}, {"awaiting", "pending", false, nil},
		{"unsigned", "once", false, errMacProof}, {"wrong key", "once", false, errMacProof}, {"wrong ip", "approved", false, errMacProof},
		{"old challenge", "once", false, errMacProof}, {"denied", "blocked", false, errMacDenied},
		{"wrong client", "once", false, errMacProof}, {"tampered", "pending", false, errMacProof}, {"unsupported", "", false, errMacUpdate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mac, _, err := macIdentity(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			macPublic, _ := x509.MarshalPKIXPublicKey(&mac.PublicKey)
			issuer, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			public, _ := x509.MarshalPKIXPublicKey(&issuer.PublicKey)
			pin := fmt.Sprintf("%X", sha256.Sum256(public))
			const addr = "127.0.0.1"
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/mac-challenge" {
					fmt.Fprint(w, challenge)
					return
				}
				if r.Method != "POST" || r.URL.Path != path || r.ContentLength != 0 {
					t.Error("bad request")
					w.WriteHeader(400)
					return
				}
				v := strings.Split(r.Header.Get("X-ZRelay-Login"), ".")
				if len(v) != 4 || v[0] != challenge || !hex32(v[1]) || v[2] != base64.StdEncoding.EncodeToString(macPublic) {
					t.Error("bad credential")
					w.WriteHeader(400)
					return
				}
				d := sha256.Sum256([]byte(prefix + " " + challenge + " " + sessionID + " " + addr + " " + v[1] + " " + pin))
				sig, err := base64.StdEncoding.DecodeString(v[3])
				if err != nil || !ecdsa.VerifyASN1(&mac.PublicKey, d[:], sig) {
					t.Error("Mac proof failed")
					return
				}
				switch tc.name {
				case "unsigned":
					fmt.Fprint(w, tc.state)
					return
				case "denied":
					w.WriteHeader(403)
					return
				case "unsupported":
					w.WriteHeader(404)
					return
				}
				local, nonce, request, who, state := addr, challenge, v[1], fmt.Sprintf("%x", sha256.Sum256(macPublic)), tc.state
				switch tc.name {
				case "wrong client":
					who = strings.Repeat("a", 64)
				case "old challenge":
					request = challenge
				case "wrong ip":
					local = "127.0.0.2"
				case "wrong key":
					public = macPublic
				}
				signed := sha256.Sum256([]byte(strings.Join([]string{"zRelay-Grant-2", state, nonce, request, sessionID, local, who}, " ")))
				signedByPhone, _ := ecdsa.SignASN1(rand.Reader, issuer, signed[:])
				if tc.name == "tampered" {
					state = "once"
				}
				fmt.Fprintf(w, "%s.%s.%s", state, base64.StdEncoding.EncodeToString(public), base64.StdEncoding.EncodeToString(signedByPhone))
			}))
			defer srv.Close()
			p := phone{host: addr, port: srv.Listener.Addr().(*net.TCPAddr).Port, link: linkID{address: addr}, pin: pin, full: true, session: sessionID}
			got, err := exchangeDeviceApproval(context.Background(), p, mac, func() bool { return true }, temporary)
			ok, want := tc.ok, tc.want
			if temporary && tc.name == "saved" {
				ok, want = false, errMacProof
			}
			if got != ok || err != want {
				t.Fatalf("grant=%v, err=%v", got, err)
			}
		})
	}
}
