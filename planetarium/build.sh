#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
# Existing working copies may have additional development edits. Build the
# checked-out files. For a clean reproducible build start in a fresh checkout.
checkout() {
  local name=$1 repo=$2 revision=$3
  if [[ ! -d "$name/.git" ]]; then
    local staging
    staging=$(mktemp -d "./${name}-checkout.XXXXXXXX")
    (
      git -C "$staging" init --quiet &&
      git -C "$staging" remote add origin "$repo" &&
      git -C "$staging" fetch --depth 1 origin "$revision" &&
      git -C "$staging" checkout --quiet --detach FETCH_HEAD &&
      git -C "$staging" apply "../patches/$name.patch"
    ) || { rm -rf "$staging"; return 1; }
    mv "$staging" "$name"
  fi
  [[ $(git -C "$name" rev-parse HEAD) == "$revision" ]]
  git -C "$name" apply --reverse --check "../patches/$name.patch"
}
checkout piik https://github.com/Gnon-Golem/piik-stage.git 233f1b2bbf654f85c9880293924a266c518c2c02
checkout synctv-app https://github.com/synctv-org/synctv-app.git f26fa4f1f34150374a1a4a2407e8fbfa6c545608
mkdir -p dist
(
 cd piik
 npm ci --no-audit
 npm run typecheck
 npx vite build --config vite.picture.config.ts
 go test ./internal/server/signal ./internal/server/app
 CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o ../dist/piik-server ./cmd/piik-server
)
(
 cd synctv-app
 flutter pub get --enforce-lockfile
 flutter build web --release --no-web-resources-cdn --wasm --no-wasm-dry-run --no-pub
)
./package-web.sh
