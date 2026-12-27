#!/bin/bash
# Builds "Relay Dev" from the working tree, uncommitted changes included,
# into build/dev/Relay Dev.app. Its name and identifier are its own, so it
# runs beside the installed Relay with its own settings and tabs, and it never
# updates itself to a release.
set -euo pipefail
cd "$(dirname "$0")/.."

name="Relay Dev"
out="$PWD/build/dev"
src="$out/src"
mkdir -p "$out"
rm -rf "$src" "$out/dist"
mkdir "$src"

# What Git tracks or would add, without the files deleted since.
git ls-files -coz --exclude-standard | while IFS= read -r -d '' f; do
	if [ -e "$f" ]; then printf '%s\0' "$f"; fi
done | tar -cf - --null -T - | tar -xf - -C "$src"

edit() { /usr/bin/plutil "$@" "$src/mygo.json"; }
edit -replace name -string "$name"
edit -replace identifier -string "$(/usr/bin/plutil -extract identifier raw -o - mygo.json).dev"
edit -remove updates
edit -replace urlSchemes -json '["relay-dev"]' # commandName in cli.go
services=macos.infoPlist.NSServices
for i in $(seq 0 $(($(/usr/bin/plutil -extract $services raw -o - mygo.json) - 1))); do
	label=$(/usr/bin/plutil -extract "$services.$i.NSMenuItem.default" raw -o - mygo.json)
	edit -replace "$services.$i.NSMenuItem.default" -string "${label/Relay/$name}"
	edit -replace "$services.$i.NSPortName" -string "$name"
done

(cd "$src" && go tool mygo build -platform darwin/arm64 -skip-dmg -o "$out/dist")

# Only a build that succeeded replaces the last one.
rm -rf "$out/$name.app"
mv "$out/dist/darwin-arm64/$name.app" "$out/"
rm -rf "$src" "$out/dist"
echo "Built $out/$name.app"
