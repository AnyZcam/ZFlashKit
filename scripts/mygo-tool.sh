#!/bin/sh
# Prints the path of the build tool a release is made with.
#
# MyGo's build tool makes the Windows installer in each language of the app,
# and stops at a language that is not in its own list of the languages of
# NSIS. That list has no Hindi, which NSIS has (Hindi.nlf, in NSIS 3.13):
# with the tool as it comes, no installer of this app can be made at all.
#
# So the tool is built here, from the framework's own source of the version
# go.mod names, with Hindi added to that list: one line. The first time
# this takes a minute, and Go fetches what the tool is made of; after that
# the tool is kept in build/tool.
#
# Once the framework's list has Hindi, this script prints the tool as it
# comes, and it can go, with the line of scripts/release.sh that asks it.
set -eu

app=$(cd "$(dirname "$0")/.." && pwd)
cd "$app"
mod=$(go list -m -f '{{.Dir}}' github.com/egoist/mygo)
ver=$(go list -m -f '{{.Version}}' github.com/egoist/mygo)
list=cmd/mygo/languages.go
[ -f "$mod/$list" ] || { echo "mygo-tool: MyGo $ver has no $list" >&2; exit 1; }

if grep -q '"hi": *"Hindi"' "$mod/$list"; then
  echo "mygo-tool: MyGo $ver knows Hindi: scripts/mygo-tool.sh is not needed any more" >&2
  echo "$app/node_modules/.bin/mygo"
  exit 0
fi

tool=$app/build/tool/mygo-$ver-hi
if [ -x "$tool" ]; then
  echo "$tool"
  exit 0
fi

work=$(mktemp -d)
trap 'chmod -R u+w "$work" 2>/dev/null; rm -rf "$work"' EXIT
cp -R "$mod" "$work/src"
chmod -R u+w "$work/src"
sed -i.orig 's/"he": "Hebrew",/"he": "Hebrew", "hi": "Hindi",/' "$work/src/$list"
[ "$(grep -c '"hi": "Hindi"' "$work/src/$list")" = 1 ] || {
  echo "mygo-tool: the list of NSIS's languages is not where it was, in MyGo $ver" >&2
  exit 1
}
echo "mygo-tool: building MyGo $ver's build tool with Hindi in its list of NSIS's languages" >&2
mkdir -p "$(dirname "$tool")"
(cd "$work/src" && GOFLAGS=-mod=mod go build -trimpath -o "$tool" ./cmd/mygo) >&2
echo "$tool"
