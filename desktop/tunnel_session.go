package main

import (
	"context"
	"errors"
	"net/netip"
	"time"
)

// Registration uses the paired Wi-Fi link. Do not create privileged routes
// until the user also grants this laptop access on the phone.
func (m *monitor) fullActivator(dns netip.Addr) connectFunc {
	return func(parent context.Context, p phone, _ bool) (func() error, error) {
		if err := register(parent, p); err != nil {
			return nil, registrationError{err}
		}
		key, err := fetchCookie(parent, p)
		if err != nil {
			return nil, registrationError{errors.Join(errors.New(msg("Enable Full tunnel and approve this laptop on your phone.", "휴대전화에서 전체 터널을 켜고 이 노트북을 승인하세요.")), err)}
		}
		relay, err := newTunnelRelay(p, key)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithCancel(parent)
		dev, err := openSystemTunnel(ctx, p, dns)
		if err != nil {
			cancel()
			relay.Close()
			return nil, err
		}
		fail := make(chan error, 1)
		m.tunnelFailure = fail
		ended := make(chan error, 1)
		stackDone := make(chan struct{})
		go func() {
			defer close(stackDone)
			ended <- runPacketStack(ctx, dev, relay)
		}()
		done := make(chan struct{})
		go func() {
			defer close(done)
			tick := time.NewTicker(4 * time.Second)
			defer tick.Stop()
			failures := 0
			for {
				select {
				case <-ctx.Done():
					return
				case err := <-ended:
					fail <- errors.Join(errors.New(msg("Tunnel stopped.", "전체 터널이 중지됐습니다.")), err)
					return
				case <-relay.closed:
					fail <- errors.New(msg("Tunnel transport closed.", "터널 전송 연결이 끊겼습니다."))
					return
				case <-tick.C:
					current, err := fetchCookie(ctx, p)
					if err == nil && current == key {
						failures = 0
						continue
					}
					failures++
					if err != nil && failures < 2 {
						continue
					}
					fail <- errors.New(msg("Tunnel access expired. Check phone approval.", "터널 접근 권한이 만료됐습니다. 휴대전화 승인을 확인하세요."))
					return
				}
			}
		}()
		return func() error {
			m.tunnelFailure = nil
			cancel()
			relay.Close()
			restoreErr := dev.Close()
			<-done
			select {
			case <-stackDone:
				return restoreErr
			case <-time.After(5 * time.Second):
				return errors.Join(restoreErr, errors.New("timed out stopping tunnel workers"))
			}
		}, nil
	}
}
