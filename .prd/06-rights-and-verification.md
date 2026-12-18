# Device choice and verification

## What users should know

- T24 · Make the English and Korean declarations available offline in the app and in the repository. Explain the case for personal device choice, address congestion concerns and propose terms a carrier could adopt. Distinguish advocacy from contractual rights.
- T28 · Provide English and Korean setup instructions, platform downloads, troubleshooting and developer links. Explain how the laptop reaches websites through the phone. Keep Wi-Fi association, IP approval, pairing, internet access and carrier accounting distinct.
- T30 · Use a monochrome design in the app, local setup page, project introduction and demo. Provide a single start button and require consent for the selected sharing options.
- T31 · Document the request path and what the app can measure. Show setup and request flow without exposing credentials, personal details or subscriber-specific claims.

## What to verify

- T25 · Send local TCP traffic from three approved addresses. Revoke one during a live transfer. Verify the other two connections, per-client counts and fresh approvals at the next session.
- T26 · Keep Connect checks local by default. Allow an explicit HTTPS download or small HTTPS probes at the start, at two minutes when applicable and at the end. Stop sampling if the paired session changes. Report local and internet failures separately.
- T27 · Verify address filtering, APK signature, bundled documents, all desktop archives and published checksums. Separate automated checks from [physical-device testing](relay/loop.md).
- T29 · Measure connection setup and sustained transfers with verified payloads under controlled conditions. Make comparative speed claims only when equivalent handset trials support them.
