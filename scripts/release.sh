#!/bin/sh
# Builds a release of ZFlashKit: the apps for macOS and Windows, their
# installers, and the files installed apps update themselves from.
#
#   scripts/release.sh             build into build/release
#   scripts/release.sh -publish    and upload it to a draft release on GitHub
#
# It needs
#   - the app's update key: the public half in ZFLASHKIT_UPDATE_KEY (or set in
#     mygo.config.ts), and the secret half in the file ZFLASHKIT_UPDATE_KEY_FILE
#     names (`mygo keygen` makes both);
#   - ZFlashCli, where ZFLASHCLI_DIR says (see scripts/build-zfc.sh);
#   - a section for the version in CHANGELOG.md: the release notes;
#   - NSIS, which makes the Windows installer (`brew install makensis`),
#     and MyGo's build tool as scripts/mygo-tool.sh builds it, which makes
#     an installer of an app that has Hindi;
#   - for -publish, `gh` signed in to the account of the repository.
#
# The Mac app is signed ad hoc, not with an Apple Developer ID: macOS does
# not open it as downloaded. Its disk image therefore carries a script that
# takes the download mark off the app once it is in Applications. An app
# that updates itself needs none of that: what it downloads has no mark.
#
# The release is a draft until it is published, which is the step that
# makes installed apps see it:
#   gh release edit v<version> --repo <owner>/ZFlashKit --draft=false
set -eu

app=$(cd "$(dirname "$0")/.." && pwd)
cd "$app"
repo=${ZFLASHKIT_REPO:-AnyZcam/ZFlashKit}
out=$app/build/release
platforms=${ZFLASHKIT_PLATFORMS:-darwin/universal,windows/amd64}
publish=
[ "${1:-}" = "-publish" ] && publish=1

version=$(sed -n 's/^  version: "\(.*\)",$/\1/p' mygo.config.ts)
[ -n "$version" ] || { echo "release: mygo.config.ts says no version" >&2; exit 1; }
grep -q "^## \[\{0,1\}$version\]\{0,1\}" CHANGELOG.md || { echo "release: CHANGELOG.md has no section for $version" >&2; exit 1; }
[ -n "${ZFLASHKIT_UPDATE_KEY_FILE:-}" ] && [ -f "$ZFLASHKIT_UPDATE_KEY_FILE" ] || { echo "release: ZFLASHKIT_UPDATE_KEY_FILE names no file: the secret half of the update key" >&2; exit 1; }
[ -n "${ZFLASHKIT_UPDATE_KEY:-}" ] || grep -q '^const updateKey = process.env.ZFLASHKIT_UPDATE_KEY || "[^"]' mygo.config.ts || { echo "release: no update key: set its public half in mygo.config.ts, or in ZFLASHKIT_UPDATE_KEY" >&2; exit 1; }
# Without NSIS the build goes through and leaves the installer out.
case ",$platforms," in
  *,windows/*)
    command -v makensis >/dev/null 2>&1 || { echo "release: makensis (NSIS) is not installed: the Windows installer cannot be made" >&2; exit 1; }
    ;;
esac
if [ -n "$publish" ] && [ -n "$(git status --porcelain)" ]; then
  echo "release: there are changes that are not committed: a release is built from a commit" >&2
  exit 1
fi

echo "ZFlashKit $version for $platforms"
sh scripts/build-zfc.sh
mygo=$(sh scripts/mygo-tool.sh)
rm -rf "$out"
# The key goes to the build in its environment, and nowhere else.
MYGO_UPDATER_PRIVATE_KEY=$(cat "$ZFLASHKIT_UPDATE_KEY_FILE") PATH="$app/node_modules/.bin:$PATH" \
  "$mygo" build -platform "$platforms" -o "$out"

# The Mac's disk image gets the script that lets the app open.
for dmg in "$out"/darwin-*/*.dmg; do
  [ -f "$dmg" ] || continue
  work=$(mktemp -d)
  hdiutil convert "$dmg" -format UDRW -o "$work/rw.dmg" >/dev/null
  hdiutil resize -size "$(( $(stat -f %z "$work/rw.dmg") / 1048576 + 4 ))m" "$work/rw.dmg" >/dev/null
  hdiutil attach "$work/rw.dmg" -mountpoint "$work/mnt" -nobrowse -noautoopen >/dev/null
  cp "scripts/mac/Allow ZFlashKit to Open.command" "$work/mnt/"
  chmod +x "$work/mnt/Allow ZFlashKit to Open.command"
  hdiutil detach "$work/mnt" >/dev/null
  rm -f "$dmg"
  hdiutil convert "$work/rw.dmg" -format UDZO -imagekey zlib-level=9 -o "$dmg" >/dev/null
  rm -rf "$work"
  # The list of checksums names the image as it was.
  name=$(basename "$dmg")
  sum=$(shasum -a 256 "$dmg" | cut -d' ' -f1)
  if [ -f "$out/SHA256SUMS" ]; then
    grep -v "  $name\$" "$out/SHA256SUMS" > "$out/SHA256SUMS.new" || true
    printf '%s  %s\n' "$sum" "$name" >> "$out/SHA256SUMS.new"
    sort -k2 "$out/SHA256SUMS.new" > "$out/SHA256SUMS"
    rm -f "$out/SHA256SUMS.new"
  fi
  echo "$name: the script that lets the app open is in it"
done

# A release has an installer for each system it is built for.
for dir in "$out"/darwin-*; do
  [ -d "$dir" ] || continue
  ls "$dir"/*.dmg >/dev/null 2>&1 || { echo "release: no disk image in $dir" >&2; exit 1; }
done
for dir in "$out"/windows-*; do
  [ -d "$dir" ] || continue
  ls "$dir"/*-setup-*.exe >/dev/null 2>&1 || { echo "release: no installer in $dir" >&2; exit 1; }
done

echo "Built in $out:"
find "$out" -type f ! -path '*.app/*' | sed "s#^$out/#  #" | sort

[ -n "$publish" ] || exit 0

# What installed apps read last goes up last: they never see a version
# whose files are not there yet.
notes=$(mktemp)
awk -v v="$version" '
  /^## / { on = ($2 == v || $2 == "[" v "]"); next }
  on { print }
' CHANGELOG.md > "$notes"
tag=v$version
if ! gh release view "$tag" --repo "$repo" >/dev/null 2>&1; then
  gh release create "$tag" --repo "$repo" --draft --title "ZFlashKit $version" --notes-file "$notes"
fi
rm -f "$notes"
files=$(find "$out" -type f ! -path '*.app/*' ! -name 'update-*.json' ! -name '.mygo-files' ! -name '*.exe' -o -type f -name '*-setup-*.exe' | sort)
manifests=$(find "$out" -type f -name 'update-*.json' | sort)
echo "$files" | tr '\n' '\0' | xargs -0 gh release upload "$tag" --repo "$repo" --clobber
echo "$manifests" | tr '\n' '\0' | xargs -0 gh release upload "$tag" --repo "$repo" --clobber
echo "Uploaded to the draft release $tag of $repo. It goes live with:"
echo "  gh release edit $tag --repo $repo --draft=false"
