# Contributing

We don't accept pull requests. The maintainers make every change to
kameow-term, working with AI coding agents and following
[AGENTS.md](../AGENTS.md). Pull requests are closed without review.

You can still help a lot by opening an issue.

## Opening an issue

Pick the template that fits:

- **Behavior that does not match the documentation**: a button sends the
  wrong keys, the page breaks on a phone, a flag does not do what
  [Usage](../docs/usage.md) says, the session does not survive a reconnect.
- **Feature request**: something kameow-term does not do yet, such as a new
  key, a deployment option or a packaging format.

Include the kameow-term version (`kameow-term -version`), the operating
system, the browser and device, and how kameow-term is deployed (behind which
proxy, with which flags).

Before posting, remove anything sensitive: Access tokens, hostnames you do not
want public, IP addresses, shell history and personal information.

**Security problems never go into a public issue.** Follow
[SECURITY.md](SECURITY.md).

## What happens next

Maintainers triage new issues, but there is no fixed timeline. Confirmed
problems are written up as files in [`issues/`](../issues) and move from
`things-that-do-not-work/` to `things-that-now-work/` once fixed. If an issue
already exists, add a 👍 reaction instead of a new comment; it helps
prioritise.

## Releasing (maintainers)

Release also when the weekly *release check* workflow fails: a vulnerability
has become known in what the newest release was built with.

1. Move the *Unreleased* entries in `docs/CHANGELOG.md` under a new version heading.
2. Tag that commit on GitHub's `main`, not whatever is checked out; a pushed tag
   cannot be moved: `git fetch && git tag v0.1.0 origin/main && git push origin v0.1.0`.
3. The release workflow builds the binaries and publishes the GitHub release.
4. Update `url` and `sha256` in the Homebrew formula (and in the tap, once
   there is one).
