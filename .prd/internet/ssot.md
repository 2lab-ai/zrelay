# No-install Internet SSOT

## User request verbatim

> 그리고 지금 0.3.4로 내 다른 휴대폰으로 와이파이 연결하고 승인했는데 자동으로 인터넷 사용을 못하네? 이쪽도 지금 하던 작업(0.3.5)을 하고 나서 0.3.6으로 해결해줘 뭔가 방법을 찾아줘 그냥 연결하고 수락누르면 즉시 인터넷 사용할수 있도록 별도 설치 없이

## Fixed intent

> 1. 모든앱 켜기 안눌러도 디폴트 모든앱 켜기해 시팔 병신아 이걸 왜 누르게 만듬? 디폴트로 해
> 2. 와이파이 연결 누르면 기존에 와이파이 연결된거 종료하고 열도록 처리

The receiver includes another phone with no app installed. Its system Internet access, guest web proxy, and Mac app are three different acceptance paths.

- Wi-Fi connection plus phone approval should start Internet access automatically.
- The user should not install a separate Connect helper.
- The bundled Mac app should start the helper, apply routes after approval and show clear failures.

## Verified boundary

The phone Wi-Fi is local-only. It cannot become a mobile-data gateway without a supported Android tethering path. The safe implementation is automatic startup of the already bundled Mac helper, with All apps required for full Internet routing.

## Evidence

- [LIVE] `ui/macos/main.swift` starts `zRelay-Connect` only from `toggle()` after a menu click.
- [LIVE] `desktop/main.go` and `desktop/tunnel.go` apply full Internet routing only when the signed phone advertises `All apps`.
- [LIVE] `desktop/route_darwin.go` already has route and DNS rollback checks.
- [TARGET] Launch the bundled helper automatically, wait for approval, then apply the existing verified route path.
