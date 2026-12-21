package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
)

// Interactive manual clients authenticate only after the watcher has checked
// the phone pin. Keep the same key while polling or reconnecting in this process.
type interactiveTunnel struct {
	key      *ecdsa.PrivateKey
	code     string
	register func(context.Context, phone) error
	approve  func(context.Context, phone, *ecdsa.PrivateKey) (bool, error)
	launch   func(context.Context, phone, helperEvents) (func() error, error)
}

type approvalPending struct{ detail string }

func (approvalPending) Error() string { return "waiting for phone approval" }

func (g *interactiveTunnel) connect(ctx context.Context, p phone, events helperEvents) (func() error, error) {
	if ctx.Err() != nil || !p.full || p.liveness || !validPhonePin(p.pin) {
		return nil, fullUnavailable
	}
	if g.key == nil {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, fullUnavailable
		}
		code, err := macDeviceCode(key)
		if err != nil {
			return nil, fullUnavailable
		}
		g.key, g.code = key, code
	}
	if err := g.register(ctx, p); err != nil {
		return nil, registrationError{err}
	}
	ok, err := g.approve(ctx, p, g.key)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	switch {
	case errors.Is(err, errMacDenied):
		return nil, errors.New(msg("The phone blocked this computer. Unblock the matching IP and try again.",
			"휴대전화에서 이 컴퓨터를 차단했습니다. 일치하는 IP를 차단 해제하고 다시 시도하세요."))
	case errors.Is(err, errMacUpdate):
		return nil, errors.New(msg("Update zRelay on your phone to use signed Connect approval.",
			"Connect 서명 승인을 사용하려면 휴대전화의 zRelay를 업데이트하세요."))
	case errors.Is(err, errMacKey), errors.Is(err, errMacProof):
		return nil, errors.New(msg("Could not verify Connect. If this IP has an earlier approval, block it and unblock it on the phone before retrying.",
			"Connect 승인을 확인하지 못했습니다. 이 IP에 이전 승인이 남아 있으면 휴대전화에서 차단한 뒤 차단 해제하고 다시 시도하세요."))
	case err != nil:
		return nil, err
	case !ok:
		return nil, approvalPending{g.code + " · " + p.link.address}
	}
	events.ui.emit("connecting", p.host)
	return g.launch(ctx, p, events)
}
