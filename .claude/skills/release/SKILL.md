---
name: release
description: Prepare and tag a Relay release. Takes the version, such as 0.2.0.
argument-hint: "[version]"
disable-model-invocation: true
---

# Release Relay

Version asked for: `$ARGUMENTS`. If it is empty, propose the next one from the
changes since the last tag, and ask.

A pushed tag starts `.github/workflows/release.yml`, which tests, builds and
signs Relay and uploads it to a draft release. Installed copies are offered the
update once the draft is published. Follow the steps in order, and stop at the
first that fails.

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
  workflow finds the release's notes by that line, and without it they are
  empty. Write what users notice since the last tag, in the file's style, from
  `git log` and the diff. Leave out refactoring and developer tooling.
- If the UI changed, say that the screenshots in `docs/images` may be out of
  date.

## 3. Verify

Run `go tool mygo vet` and `go test -timeout 5m ./...`, as the workflow does.
Then run `scripts/test-build.sh` for the user to try Relay Test.

## 4. Ask, then publish

Show the version, the changelog section, the files to be committed and the test
results. Ask for a clear yes to commit, tag and push. Only then:

1. Commit the files agreed on, by name, as `Release X.Y.Z`.
2. `git tag -a vX.Y.Z -m "Relay X.Y.Z"`
3. `git push origin main`, then `git push origin vX.Y.Z`.

Never force a push, and never move or delete a tag that was pushed: a mistake
gets a new version.

## 5. Hand over

Link to https://github.com/a-lohinov/relay/actions and
https://github.com/a-lohinov/relay/releases. Tell the user to check the draft
once the workflow ends, and to publish it themselves. Never publish it.
