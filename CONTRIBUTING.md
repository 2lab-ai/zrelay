# Contributing to zRelay

## Report a connection problem

If another device can use the proxy without approval or you suspect a security issue, follow [Security](SECURITY.md).

For other bugs, describe the last step that worked. Could the laptop join Wi-Fi, reach the local setup page, get approval and load an HTTPS page? Include the Android version, laptop OS, browser, connection method and whether the phone was locked. If you have an error, share its status code. The [connection guide](docs/CONNECT.md) explains the counters.

Use synthetic examples. Remove network names, addresses, pairing codes, passwords, destination URLs and personal details from any screenshots or logs.

## Make a change

1. Start a focused branch from `main`. Add a regression test that reproduces the problem.
2. Keep the English and Korean UI and instructions in sync. If a change affects what leaves a device, update the sharing notice and both privacy texts.
3. Run the relevant checks below. In the pull request, describe what changed for the user, the tests you ran and any hardware checks still needed.

### Run checks

On Linux with JDK 21, Bash, Python 3.9+ and a C compiler, run these from the repository root.

```bash
python3 scripts/check-product-text.py
bash scripts/play-host.sh
```

For zRelay Connect, also run these with Go 1.22+ and the JDK on your path.

```bash
(cd desktop && go test -count=1 ./... && go vet ./...)
bash scripts/test-discovery.sh
python3 -B tests/connect_assets_test.py
```

For changes to offline setup, join the phone’s Wi-Fi with the laptop proxy off. Check that downloads require approval, the OS suggestion has both processor choices, the ZIP matches the build checksum and revoking approval blocks new downloads. Test the [PAC option](docs/PROXY-SETUP.md#use-a-pac-url) with discovery off.

For changes to Wi-Fi or power handling, test on a phone with a laptop. Approve a connection, lock the phone, load a new page, revoke access and check that the laptop can no longer use the proxy. Restore the laptop’s original proxy settings.

See [build instructions](docs/BUILD.md) for native checks and [bundle validation](docs/PLAY-BUILD.md) for Android packaging. Keep signing keys and generated builds out of pull requests.
