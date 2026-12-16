#!/bin/sh
# Package an unsigned archive for local testing. The Marketplace builder signs releases.
set -eu
archive=$1
name=$2
shift 2
mkdir -p "$(dirname "$archive")"
staging=$(mktemp -d "$(dirname "$archive")/.bundle.XXXXXX")
trap 'rm -rf "$staging"' EXIT HUP INT TERM
bundle="$staging/bundle"
mkdir "$bundle"
cp -R ui/dist/. "$bundle/"
cp LICENSE README.md CHANGELOG.md "$bundle/"
for platform do
  binary="${name}_${platform}"
  if [ "${platform%_*}" = windows ]; then binary="$binary.exe"; fi
  CGO_ENABLED=0 GOOS=${platform%_*} GOARCH=${platform#*_} \
    go build -mod=readonly -trimpath -ldflags='-s -w' -o "$bundle/$binary" .
done
(
  cd "$bundle"
  find . -type f ! -name checksums.txt -printf '%P\n' | LC_ALL=C sort | xargs sha256sum > checksums.txt
  sha256sum -c checksums.txt
)
(
  cd "$bundle"
  tar --format=ustar -czf ../archive.tar.gz --sort=name --mtime='UTC 1970-01-01' \
    --owner=0 --group=0 -- *
)
mv "$staging/archive.tar.gz" "$archive"
sha256sum "$archive" > "$archive.sha256"

cp marketplace/cover.jpg "$(dirname "$archive")/cover.jpg"
