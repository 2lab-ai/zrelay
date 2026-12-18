# zRelay

## Write for current use

- Describe what people can do, which settings they need and what the code guarantees today. Keep English and Korean instructions consistent with the shipped UI.
- An internal build, test installation, CI artifact, branch or tag alone creates no support obligation. Do not put build chronology, numbered test builds, obsolete setup steps or development milestones in READMEs, product docs, UI strings, comments, tests, benchmarks, badges or generated notes.
- Add a compatibility path only for a verified requirement of a supported platform, a public contract, or a version the owner explicitly distributed. Identify the affected users and test the behavior. Do not infer a contract from a development artifact.
- If a confirmed release requires action from users, put the action in that release’s notes. Keep everyday instructions focused on the current setup. Keep technical identifiers required for signing, protocol negotiation and platform checks.
- Benchmark the current implementation with reproducible commands. Avoid dependencies on historical source trees. Preserve data protection, security checks and runtime connection diagnostics.
- Run `python3 scripts/check-product-text.py` and `bash scripts/play-host.sh` before handing off changes. A clean check does not replace reviewing the actual instructions and defaults.
