#!/bin/bash
# Releases the version of mygo.json from this Mac: tests and builds what is
# committed, signs the update, pushes the tag, uploads the files to GitHub and
# publishes the release, which installed copies then offer.
#
# If the tag is there already, as after a release that stopped halfway, it
# releases the commit of the tag. A tag never moves.
#
#   scripts/release.sh           releases
#   scripts/release.sh --check   tests and builds, and leaves GitHub alone
#
# Needs gh, signed in, and the key of `mygo keygen`, which signs updates:
# RELAY_UPDATE_KEY is its path, if it is not where keygen writes it.
set -euo pipefail
cd "$(dirname "$0")/.."

fail() { echo "release: $*" >&2; exit 1; }

check=
case "${1:-}" in
"") ;;
--check) check=1 ;;
*) fail "unknown argument $1" ;;
esac

key="${RELAY_UPDATE_KEY:-$HOME/Library/Application Support/mygo/update-keys/mygo-update.key}"
[ -f "$key" ] || fail "no signing key at $key"
version=$(plutil -extract version raw -o - mygo.json)
repo=$(plutil -extract updates.github raw -o - mygo.json)
tag="v$version"

git fetch -q origin main --tags
if commit=$(git rev-parse -q --verify "refs/tags/$tag^{commit}"); then
	echo "Releasing $tag as tagged, at ${commit:0:7}"
else
	[ "$(git branch --show-current)" = main ] || fail "not on main"
	[ -z "$(git status --porcelain)" ] || fail "there are uncommitted changes"
	commit=$(git rev-parse HEAD)
	[ -n "$check" ] || [ "$commit" = "$(git rev-parse origin/main)" ] || fail "main is not what origin has: push or pull first"
	echo "Releasing $tag from main, at ${commit:0:7}"
fi
if [ -z "$check" ]; then
	gh auth status >/dev/null 2>&1 || fail "gh is not signed in: run gh auth login"
	if [ "$(gh release view "$tag" -R "$repo" --json isDraft -q .isDraft 2>/dev/null)" = false ]; then
		fail "$tag is published already: set a new version"
	fi
fi

# The commit alone, without what else is in the folder.
src="$PWD/build/release-src"
out="$PWD/build/release"
rm -rf "$src" "$out"
mkdir -p "$src"
git archive "$commit" | tar -xf - -C "$src"
trap 'rm -rf "$src"' EXIT
[ "$(plutil -extract version raw -o - "$src/mygo.json")" = "$version" ] || fail "$tag has another version in its mygo.json"
notes=$(awk -v v="## $version" '$0==v{on=1;next} /^## /{on=0} on' "$src/CHANGELOG.md")
[ -n "${notes//[[:space:]]/}" ] || fail "CHANGELOG.md has no section ## $version"

(cd "$src" && go tool mygo vet && go test -timeout 5m ./...)
(cd "$src" && MYGO_UPDATER_PRIVATE_KEY="$(cat "$key")" go tool mygo build -platform darwin/arm64 -o "$out")

files=("$out/SHA256SUMS")
for f in "$out"/darwin-arm64/*; do
	if [ -f "$f" ]; then files+=("$f"); fi
done
for f in "relay-$version-arm64.dmg" "relay-$version-darwin-arm64.tar.gz" install.sh update-darwin-arm64.json; do
	[ -f "$out/darwin-arm64/$f" ] || fail "the build made no $f"
done
codesign --verify --deep --strict "$out/darwin-arm64/Relay.app"
if [ -n "$check" ]; then
	echo "Built $tag in $out. Nothing was pushed."
	exit
fi

git rev-parse -q --verify "refs/tags/$tag" >/dev/null || git tag -a "$tag" -m "Relay $version" "$commit"
git push origin "refs/tags/$tag"
# A draft until it has all its files, for no copy to see half of them.
gh release view "$tag" -R "$repo" >/dev/null 2>&1 ||
	gh release create "$tag" -R "$repo" --draft --verify-tag --title "Relay $version" --notes "$notes"
gh release upload "$tag" -R "$repo" --clobber "${files[@]}"
gh release edit "$tag" -R "$repo" --draft=false --latest
echo "Published https://github.com/$repo/releases/tag/$tag"
