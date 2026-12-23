# Contributing

## Develop

```bash
go tool mygo dev   # rebuilds and restarts Relay as you edit
go tool mygo vet
go test ./...
```

## Test build

```bash
scripts/test-build.sh
```

Builds `build/test/Relay Test.app` from the working tree, uncommitted changes included. It has its own settings and sessions, so it runs beside the installed Relay, and it doesn't update itself. Run it again after each change; a release is then made from the same code.

## Release

Releases are made on a Mac, without GitHub Actions. Run the checks above before merging a pull request, as nothing runs them on GitHub.

1. Set `version` in `mygo.json`, add a section for it to `CHANGELOG.md`, and push to `main`.
2. Run `scripts/release.sh --check` to test and build the release without publishing it.
3. Run `scripts/release.sh`. It tests, builds, and signs Relay, pushes the tag, uploads the files, and publishes the release. Installed copies then offer the update.

You need the [GitHub CLI](https://cli.github.com), signed in, and the key that signs updates, `mygo-update.key`, where `mygo keygen` writes it. Keep a copy of the key somewhere safe and out of the repository: if it is lost, installed copies can no longer update.
