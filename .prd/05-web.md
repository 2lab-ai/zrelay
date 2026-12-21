Status: in-progress

# Website reachability

T22 · Resolve destinations on the phone's internet network. Check each address before connecting. Reject nonpublic routes and validate both the Android NAT64 prefix and the embedded IPv4 address. If the preferred family stalls, allow a connection attempt on the other family after 225 ms within the same deadline. Only the winning socket carries the request.

T23 · Show per-laptop counts for requests, upstream TCP connections, replies and failure stages in English and Korean. Keep destination names and payloads out of the connection log.

## Acceptance

- Confirm that the local setup page opens before approval and that an unapproved laptop cannot relay a public request.
- After approval, compare the same HTTPS destination on the phone and in the laptop browser using PAC or a manual proxy. Repeat in the dedicated browser when Connect is enabled.
- Verify that blocked addresses stay blocked even when a resolver also returns usable public addresses. Exercise an isolated TLS exchange and a server that closes before replying. Distinguish CONNECT success from a successful response from the site.
- Fresh settings enable public HTTP forwarding on port 80 and HTTPS proxying on 443 after the sharing notice. Verify that saved HTTP-off choices remain off. The local setup address must remain reachable with public HTTP forwarding off. Web approval never grants arbitrary ports, UDP or ping.

[Physical-device checklist](relay/loop.md)
