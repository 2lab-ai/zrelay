Status: in-progress

# A Mac asks for the administrator password once

## User request verbatim

> mac 앱에 이거 안나오도록 처음 설치할때만 한번 물어서 어드민 권한으로 실행하고 다시는 묻지 않도록해줘 그래서 항상 자동으로 연결하도록 개선해줘

## Contract

- The first administrator prompt installs a launchd service for this macOS user and also starts the connection that asked. Later connections of the menu, `zRelay.command` and the terminal start their helper through the service, without a prompt.
- The service is a root-owned copy of Connect. launchd holds its socket with owner = user and mode 0600, and the process checks the user of its peer again. It takes a port and a request digest, nothing else. The protocol and every check of [14](14-mac-recovery-and-status.md) follow.
- launchd starts one process per connection. Nothing runs without a connection.
- An update of the app keeps the service. Only a higher `serviceVersion` leads to another prompt.
- Another phone key does not need a password. The Mac asks before it replaces the saved phone.
- A Mac that does not accept the service still connects, with a prompt each time.

## Vertical traces

### T80 · First connection

1. `requestAdmin` finds no socket → administrator prompt → `--network-install uid port digest` as root → copy, plist, `launchctl bootstrap` → `networkHelper(port, digest)` → `tunnel`.
2. Prompt refused → `adminNeeded`, `error`, waits for **Retry**. Nothing is installed.

### T81 · Every other connection

1. `requestAdmin` finds the socket → `askService` → launchd starts `--network-service uid` → peer check → `ok` → `networkHelper(port, digest)` → `tunnel`.
2. No connection or no `ok` → `errServiceMissing` → T80, which installs it again.

### T82 · Another phone

1. `changed` → **Replace phone** → T81. **Cancel** → `errPhoneKept`, `error`, waits for **Retry**.

### T83 · The app ends without a word

1. The control connection closes → the helper restores routes and DNS → ends. Its standard output is `/dev/null`, so a closed socket cannot end it earlier.

## Verification boundary

CI installs, reinstalls, starts and removes the service on macOS 15 without a phone. The password dialog and a tunnel to a phone need a real Mac.
