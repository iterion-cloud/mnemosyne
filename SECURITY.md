# Security policy

Mnémosyne is at the pilot stage. Only the latest commit of `main` receives fixes.

## Reporting a vulnerability

Do not open a public issue. Use GitHub's private reporting: the **Security** tab of this repository, then **Report a vulnerability**. Describe the impact, the commit, and a minimal way to reproduce it.

## What matters most

- An agent reads, guesses or changes something in a space it was not given.
- A write that was acknowledged is lost, or replaces another agent's text without a refusal.
- One agent makes the service unusable for the others.

## Known limits

- The service has no TLS and no rate limit of its own: a proxy must bring both. It limits simultaneous calls only.
- Whoever reaches FoundationDB reads and writes everything: it has no authentication here. Isolate its network. The CLI has the same privilege, including changing access for all agents. Restrict its use and shell access to the pods. The optional operator label is self-reported.
- A database restore can undo later revocations. Keep a protected change record outside the database, reconcile it in isolation and verify access before reopening traffic. Never fall back to an old policy file.
- `/readyz` and `/metrics` take no credential, and `/metrics` names the spaces. Do not expose them.
- Notes are not encrypted by the service, and history is never erased. Keep secrets and personal data out.
- An agent can write text meant to steer another one. The service presents notes as data, but only the reading agent can treat them so.
