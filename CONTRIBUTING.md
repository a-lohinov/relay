# Contributing

## Develop

```bash
go tool mygo dev   # rebuilds and restarts Relay as you edit
go tool mygo vet
go test ./...
```

## Release

1. Set `version` in `mygo.json` and add a section for it to `CHANGELOG.md`.
2. Push a tag of that version, such as `v0.1.0`. The Release workflow builds Relay and uploads it to a draft release.
3. Publish the draft. Installed copies then offer the update.

The workflow signs updates with the repository secret `MYGO_UPDATER_PRIVATE_KEY`. If the key is lost, installed copies can no longer update.
