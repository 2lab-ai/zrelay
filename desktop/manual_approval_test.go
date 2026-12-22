package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// The watcher checks the manually entered phone fingerprint before connecting.
// These callbacks replace only the wire exchange and privileged route helper.
func TestInteractiveTunnelSignedApproval(t *testing.T) {
	p := verifiedTestPeer()
	p.full = true
	ctx := context.Background()
	var calls []string
	var session *ecdsa.PrivateKey
	allowed := false
	var failure error
	g := interactiveTunnel{
		register: func(_ context.Context, got phone) error {
			if p != got {
				t.Fatal("changed phone")
			}
			calls = append(calls, "register")
			return nil
		},
		approve: func(_ context.Context, got phone, key *ecdsa.PrivateKey) (bool, error) {
			if p != got || key == nil || key.Curve != elliptic.P256() {
				t.Fatal("wrong phone or device key")
			}
			if session != nil && key != session {
				t.Fatal("key changed while waiting for approval")
			}
			session = key
			calls = append(calls, "proof")
			return allowed, failure
		},
		prove: func(_ context.Context, got phone) proofResult {
			if !allowed || p != got {
				t.Fatal("checked the approval too early")
			}
			return approvalProof
		},
		launch: func(_ context.Context, got phone, events helperEvents) (func() error, error) {
			if events.keep == nil || events.lost == nil || events.failed == nil {
				t.Fatal("a signed approval did not keep the helper")
			}
			if !allowed || failure != nil || p != got {
				t.Fatal("launched before signed approval")
			}
			calls = append(calls, "launch")
			return func() error { return nil }, nil
		},
	}
	events := helperEvents{ui: func(state, detail string) {
		if state != "connecting" || detail != p.host {
			t.Fatal("wrong connection event")
		}
		calls = append(calls, state)
	}}
	for i := 0; i < 2; i++ {
		calls = nil
		stop, err := g.connect(ctx, p, events)
		var pending approvalPending
		if stop != nil || !errors.As(err, &pending) || strings.Join(calls, ",") != "register,proof" {
			t.Fatalf("missing pending approval: %v, %v", err, calls)
		}
		pub, err := x509.MarshalPKIXPublicKey(&session.PublicKey)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(pub)
		want := fmt.Sprintf("%X-%X-%X · %s", sum[:2], sum[2:4], sum[4:6], p.link.address)
		if pending.detail != want {
			t.Fatal("expected only the signing key code and the local laptop IP")
		}
	}
	for _, failure = range []error{errMacDenied, errMacProof, errMacUpdate, errPhoneBudget, errApprovalUnavailable} {
		calls = nil
		stop, err := g.connect(ctx, p, events)
		var pending approvalPending
		if stop != nil || err == nil || errors.As(err, &pending) || strings.Contains(err.Error(), "Mac") ||
			strings.Join(calls, ",") != "register,proof" {
			t.Fatal("incorrect manual approval failure handling")
		}
	}
	failure, allowed, calls = nil, true, nil
	stop, err := g.connect(ctx, p, events)
	if err != nil || stop == nil || strings.Join(calls, ",") != "register,proof,connecting,launch" {
		t.Fatalf("missing signed launch: %v, %v", err, calls)
	}
	if err = stop(); err != nil {
		t.Fatal(err)
	}
	if err = g.end(); err != nil || g.slot.helper != nil {
		t.Fatal("helper outlived the session", err)
	}
}

func TestInteractiveTunnelIneligible(t *testing.T) {
	for _, mode := range []string{"web", "heartbeat", "invalid pin", "cancelled"} {
		p := verifiedTestPeer()
		p.full = mode != "web"
		p.liveness = mode == "heartbeat"
		if mode == "invalid pin" {
			p.pin = ""
		}
		ctx, cancel := context.WithCancel(context.Background())
		if mode == "cancelled" {
			cancel()
		}
		g := interactiveTunnel{}
		stop, err := g.connect(ctx, p, helperEvents{})
		cancel()
		if stop != nil || err == nil || g.key != nil {
			t.Fatalf("started signing for ineligible %s phone", mode)
		}
	}
}
