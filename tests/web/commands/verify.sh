#!/usr/bin/env bash
# Run from the repository root with Bash, Go, Buf, npm and Python Playwright.
# Optional argument: a web workspace
# with dependencies installed from templates/typescript/package.json.
set -eu
fixture=tests/web/commands
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/src"
cp templates/typescript/{package,tsconfig}.json "$work/"
cp "$fixture/main.tsx" "$work/src/"
if [ -n "${1:-}" ]; then
  ln -s "$(cd "$1" && pwd)/node_modules" "$work/node_modules"
else
  (cd "$work" && npm install --ignore-scripts --no-audit --no-fund)
fi
export PATH="$work:$work/node_modules/.bin:$PATH"
go build -o "$work/protoc-gen-sf-typescript" ./cmd/protoc-gen-sf-typescript
buf generate --path proto/testdata/factory --output "$work" --template '{
  "version": "v2",
  "plugins": [
    {"local":"protoc-gen-es","out":"src/gen","include_imports":true,"strategy":"all","opt":["target=ts","import_extension=js"]},
    {"local":"protoc-gen-sf-typescript","out":"src/gen","strategy":"all"}
  ]
}'
cd "$work"
tsc --noUnusedLocals --noUnusedParameters
echo '<!doctype html><title>waiting</title><link rel="icon" href="data:,"><div id="root"></div><script type="module" src="/src/main.tsx"></script>' > index.html
vite build --logLevel error
# Browser tooling stays outside the generated application and its package.json.
python3 - <<'PY'
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from shutil import which
from threading import Thread
from playwright.sync_api import sync_playwright

handler = partial(SimpleHTTPRequestHandler, directory="dist")
with ThreadingHTTPServer(("127.0.0.1", 0), handler) as server, sync_playwright() as playwright:
    Thread(target=server.serve_forever, daemon=True).start()
    browser = playwright.chromium.launch(executable_path=which("chromium"))
    for width, height in [(1200, 850), (385, 700)]:
        page = browser.new_page(viewport={"width": width, "height": height})
        page.on("pageerror", lambda error: print(error))
        page.goto(f"http://127.0.0.1:{server.server_port}")
        page.wait_for_function("document.title !== 'waiting'")
        assert page.title() == "PASS", page.title()
        print("command forms passed", width, height)
        page.close()
    browser.close()
PY
