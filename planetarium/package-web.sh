#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p dist
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
cp -R synctv-app/build/web/. "$out/"
mkdir -p "$out/piik"
cp -R piik/build/picture/. "$out/piik/"
cp piik/LICENSE "$out/piik/LICENSE.txt"
cp synctv-app/LICENSE "$out/SyncTV-App-LICENSE.txt"
mkdir -p "$out/assets/fonts/site"
gzip -dc fonts/GalWatchSans.ttf.gz > "$out/assets/fonts/site/GalWatchSans-v1.ttf"
cp fonts/OFL.txt "$out/assets/fonts/site/OFL.txt"
python3 - "$out/assets/FontManifest.json" <<'PYFONT'
import json
import sys
from pathlib import Path
path = Path(sys.argv[1])
families = json.loads(path.read_text())
roboto = next(entry for entry in families if entry['family'] == 'Roboto')
if roboto['fonts'] != [{'asset': 'fonts/fallback/Roboto-Regular.ttf'}]:
    raise SystemExit('Review the new upstream Flutter fallback font before packaging.')
roboto['fonts'] = [{'asset': 'fonts/site/GalWatchSans-v1.ttf'}]
path.write_text(json.dumps(families, separators=(',', ':')))
PYFONT
# Flutter's entrypoint filenames are stable across builds. Tag their URLs
# so an existing browser cannot mix last release's code with the new shell.
python3 - "$out" <<'PYBUILD'
from hashlib import sha256
from pathlib import Path
import sys

root = Path(sys.argv[1])
def revision(path):
    return sha256(path.read_bytes()).hexdigest()[:16]

bootstrap = root / 'flutter_bootstrap.js'
loader = bootstrap.read_text()
for key, name in [('mainJsPath', 'main.dart.js'), ('mainWasmPath', 'main.dart.wasm'),
                  ('jsSupportRuntimePath', 'main.dart.mjs')]:
    field = f'"{key}":"{name}"'
    if loader.count(field) != 1:
        raise SystemExit(f'Review Flutter entrypoint {key} before publishing.')
    loader = loader.replace(field, f'"{key}":"{name}?v={revision(root / name)}"')
bootstrap.write_text(loader)
index = root / 'index.html'
markup = index.read_text()
markup = markup.replace("/piik/voice.js", "/piik/voice.js?v=" + revision(root / "piik/voice.js"))
source = 'src="flutter_bootstrap.js"'
if markup.count(source) != 1:
    raise SystemExit('Review index.html before publishing the new Flutter entrypoint.')
index.write_text(markup.replace(source, f'src="flutter_bootstrap.js?v={revision(bootstrap)}"'))
PYBUILD
COPYFILE_DISABLE=1 tar -czf dist/web.tar.gz -C "$out" .
