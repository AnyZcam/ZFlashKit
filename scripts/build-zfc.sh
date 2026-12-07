#!/bin/sh
# Builds ZFlashCli (zfc for short), the program the app runs to talk to the
# camera, into resources/<platform>/bin, where MyGo ships helper executables
# from. It is built the way ZFlashCli builds its own releases, with its
# version stamped in.
#
#   scripts/build-zfc.sh                 the platforms the app is released for
#   scripts/build-zfc.sh host            this machine only: what `mygo dev` ships
#   scripts/build-zfc.sh linux-amd64 …   the platforms named
#
# ZFLASHCLI_DIR names where ZFlashCli is: a checkout, or a repository without
# one (a bare repository, as a backup or a server keeps it). It defaults to
# ../../ZFlashCli, beside the folder this repository is in. A checkout is
# built as it is; of a repository without one, and of a checkout when
# ZFLASHCLI_REF is set, the commit ZFLASHCLI_REF names is built (HEAD when it
# is not set). The outputs are not kept in git.
set -eu

app=$(cd "$(dirname "$0")/.." && pwd)
src=${ZFLASHCLI_DIR:-$app/../../ZFlashCli}
ref=${ZFLASHCLI_REF:-}
tmp=
trap '[ -z "$tmp" ] || rm -rf "$tmp"' EXIT

channel=release
if [ -f "$src/go.mod" ] && [ -z "$ref" ]; then
  src=$(cd "$src" && pwd)
  commit=$(git -C "$src" rev-parse --short HEAD 2>/dev/null || echo unknown)
  if [ -n "$(git -C "$src" status --porcelain --untracked-files=no 2>/dev/null)" ]; then
    # What is built is not what the commit holds: it does not say it is.
    channel=dev
  fi
elif git -C "$src" rev-parse --git-dir >/dev/null 2>&1; then
  # The files of the commit are taken out of the repository, and built.
  commit=$(git -C "$src" rev-parse --short "${ref:-HEAD}^{commit}")
  tmp=$(mktemp -d)
  git -C "$src" archive "${ref:-HEAD}" | tar -x -C "$tmp"
  src=$tmp
else
  echo "build-zfc: no ZFlashCli at $src (set ZFLASHCLI_DIR to a checkout or a repository of it)" >&2
  exit 1
fi
version=$(head -n 1 "$src/VERSION")

if [ $# -eq 0 ]; then
  set -- darwin-arm64 darwin-amd64 windows-amd64
elif [ "$1" = host ]; then
  set -- "$(go env GOOS)-$(go env GOARCH)"
fi

stamp="-X main.buildProduct=ZFlashCli -X main.buildVersion=$version -X main.buildChannel=$channel"
if [ "$channel" != release ]; then
  stamp="$stamp -X main.buildCommit=$commit -X main.buildDirty=true"
fi

for platform; do
  os=${platform%-*}
  arch=${platform#*-}
  bin=$app/resources/$platform/bin
  out=$bin/ZFlashCli
  if [ "$os" = windows ]; then out=$out.exe; fi
  mkdir -p "$bin"
  # The name the program had before its version 0.2.0.
  rm -f "$bin/zfc" "$bin/zfc.exe"
  # The flags of the app's own build (GOFLAGS) are not this program's.
  (cd "$src" && GOFLAGS= CGO_ENABLED=0 GOOS=$os GOARCH=$arch \
    go build -mod=readonly -trimpath -buildvcs=false -ldflags "-s -w $stamp" -o "$out" .)
  echo "ZFlashCli $version ($commit) -> resources/$platform/bin/$(basename "$out")"
done

# Which ZFlashCli this is, for the app to say in its log, and the licence it
# is passed on under, which asks that it goes with it.
rm -f "$app/resources/zfc.txt"
printf '%s\n' "$commit" > "$app/resources/ZFlashCli.txt"
if [ -f "$src/LICENSE" ]; then
  cp "$src/LICENSE" "$app/resources/ZFlashCli-LICENSE.txt"
fi
