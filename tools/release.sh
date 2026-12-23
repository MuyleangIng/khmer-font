#!/bin/sh
# Builds the files of one release into dist/. Usage: tools/release.sh 0.2.0 [system-cpu ...]
set -eu
cd "$(dirname "$0")/.."
version=$1
shift
[ $# -gt 0 ] || set -- darwin-arm64 darwin-amd64 linux-arm64 linux-amd64 windows-arm64 windows-amd64
rm -rf dist
mkdir dist
for target; do
  end=
  case $target in windows-*) end=.exe ;; esac
  CGO_ENABLED=0 GOOS=${target%-*} GOARCH=${target#*-} go build -trimpath \
    -ldflags "-s -w -X main.version=$version" -o "dist/khmer-font-$target$end" ./cmd/khmer-font
done
cd dist
if command -v sha256sum >/dev/null 2>&1; then sum=sha256sum; else sum='shasum -a 256'; fi
# Small copies for the installers and updates; the plain files stay for version 0.2.
for f in khmer-font-*; do gzip -9 -n -c "$f" > "$f.gz"; done
{ echo "version $version"; $sum khmer-font-* | sed "s/ \*/  /"; } > checksums.txt
cp ../install.sh ../install.ps1 .
cat checksums.txt
