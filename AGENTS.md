# OriónF development rules

- Use `ponytail` in full mode for code changes. Reuse existing code and keep implementations small, readable, secure, and tested.
- Use the project `vercel-react-best-practices` skill for React changes. Do not add React or build dependencies without a concrete need.
- After a meaningful change, run `/simplify` or the behavior-preserving code-simplification workflow, then rerun relevant tests/builds.
- Use Caveman only to shorten conversational output. Never compress source code, commands, errors, tests, safety checks, or technical facts.
- Preserve real metrics and honest unavailable states. Never claim success for an operation that was not verified.
- Keep the Go service unprivileged and loopback-only. Use explicit allowlists and confirmations for mutations; never store credentials or add unrestricted root/Docker access.
- Keep Linux-specific APIs behind platform files. Share the React frontend; do not claim Windows runtime support until tested there.
