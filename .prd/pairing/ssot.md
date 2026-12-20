# Pairing and Wi-Fi SSOT

## User request verbatim

> 그리고 암호를 2번 입력하게 하는게 병신임 
>
> 1. wifi 암호 입력해야하고 
> 2. 휴대폰 페어링 암호 입력해야하고 
> 3. 휴대폰에서 수락 해야 하고 
>
> 왜 3단계나 필요함 븅신아?
>
> 그냥 휴대폰에서 수락만 하면 되게 해줘 병싲ㄴ아 와이파이 암호도 필요 없음
> 휴대폰에 접속한 맥앱의 키만 확인하고 수락하면 되게해줘
>
> 꼭 필요하면 휴대폰에서 6자리 숫잨모드를 생성하고 그걸 입력하게 해줘. 그 2fa처럼 30초마다 변경되게해줘

## Fixed intent

- The user wants one visible approval action on the phone.
- The Mac app must stop asking for a Wi-Fi password inside its own flow.
- The 12-character static phone pairing prompt should disappear from the primary path.
- A six-digit rotating code is an allowed fallback when Mac-key approval cannot identify the phone safely.
- Phone approval and signed identity remain security requirements.

## Scope boundary

The Mac cannot associate with a WPA Wi-Fi network without credentials or a platform credential exchange. This work therefore removes manual credential entry from Connect and uses phone-side Mac-key approval. Removing the actual Wi-Fi PSK requires a separate open-AP plus authenticated-encryption design.

## Evidence

- [LIVE] `.prd/01-spec.md`, `.prd/02-architecture.md`, `.prd/03-connect.md` currently define Wi-Fi association, 12-character pairing and IP approval as separate steps.
- [LIVE] `desktop/main.go` currently reads `phone.sha256` and waits for a 12-character prefix before pinning a phone.
- [LIVE] `desktop/mac_proof.go` and `app/src/main/java/ai/twolab/relay/MacTrust.java` already implement a Mac P-256 challenge and phone-side remembered-Mac trust.
- [LIVE] `app/src/main/java/ai/twolab/relay/SettingsActivity.java` documents saved Wi-Fi names and encrypted passwords.
- [TARGET] Primary Connect flow uses signed Mac-key approval. Fallback uses a six-digit, 30-second code with no persistence.
