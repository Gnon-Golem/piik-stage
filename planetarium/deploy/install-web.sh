#!/bin/sh
set -eu
archive=${1:?provide web.tar.gz}
base=/opt/planetarium
release=$(mktemp -d "$base/web-XXXXXXXX")
tar --no-same-owner -xzf "$archive" -C "$release"
test -s "$release/main.dart.wasm"
test -s "$release/piik/picture.html"
chmod 755 "$release"
ln -s "$release" "$release.next"
mv -Tf "$release.next" "$base/current"
readlink "$base/current"
