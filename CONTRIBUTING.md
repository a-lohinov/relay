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

1. Set `version` in `mygo.json` and add a section for it to `CHANGELOG.md`.
2. Push a tag of that version, such as `v0.1.0`. The Release workflow builds Relay and uploads it to a draft release.
3. Publish the draft. Installed copies then offer the update.

The workflow signs updates with the repository secret `MYGO_UPDATER_PRIVATE_KEY`. If the key is lost, installed copies can no longer update.
