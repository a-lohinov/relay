---
name: release
description: Prepare and publish a Relay release from this Mac. Takes the version, such as 0.2.0.
argument-hint: "[version]"
disable-model-invocation: true
---

# Release Relay

Version asked for: `$ARGUMENTS`. If it is empty, propose the next one from the
changes since the last tag, and ask.

Relay is released from this Mac with `scripts/release.sh`, without GitHub
Actions: it tests, builds and signs what is committed, pushes the tag, uploads
the files and publishes the release, which installed copies are then offered.
Follow the steps in order, and stop at the first that fails.

## 1. Check the start

- The branch is `main`, and after `git fetch origin --tags` it is not behind
  `origin/main`.
- The version is `X.Y.Z`, higher than the last tag, and `vX.Y.Z` exists neither
  here nor on `origin`.
- Show `git status --short`. If there are uncommitted changes, ask whether they
  belong in the release. Never discard or stash them.

## 2. Write the version

- Set `version` in `mygo.json`.
- Add `## X.Y.Z` above the last version in `CHANGELOG.md`, exactly so: the
  script finds the release's notes by that line, and stops without it. Write what users notice since the last tag, in the file's style, from
  `git log` and the diff. Leave out refactoring and developer tooling.
- If the UI changed, say that the screenshots in `docs/images` may be out of
  date.

## 3. Verify

Run `go tool mygo vet` and `go test -timeout 5m ./...`. Then run
`scripts/test-build.sh` for the user to try Relay Test.

## 4. Ask, then publish

Show the version, the changelog section, the files to be committed and the test
results. Ask for a clear yes to commit, push and publish. Only then:

1. Commit the files agreed on, by name, as `Release X.Y.Z`, and
   `git push origin main`.
2. Run `scripts/release.sh`. It signs with the user's key: never print, copy or
   move that key.

If it stops halfway, fix the cause and run it again: it goes on with the tag
that is there. Never force a push, and never move or delete a tag that was
pushed: a mistake gets a new version.

## 5. Hand over

Check that the release is the latest and has its `.dmg`, archive, `install.sh`,
`SHA256SUMS` and `update-darwin-arm64.json`. Link to
https://github.com/a-lohinov/relay/releases.
