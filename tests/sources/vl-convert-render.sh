#!/usr/bin/env bash
# Runs tests/sources/vl-convert-render.py with vl-convert-python 2.0.0rc7 (uv), the release that bundles Vega 6.4.0
# as the Gear does, in UTC and with a fontconfig file that names only the directory given: the fonts of the Gear's
# font tars, unpacked (go run ./data/build build <name> <dir>, then tar xf). vl-convert reads the font directories
# of fontconfig's configuration, so the reference draws with the same fonts as the Gear.
set -euo pipefail
fonts=$(realpath "$1")
conf=$(mktemp -d)
trap 'rm -rf "$conf"' EXIT
cat >"$conf/fonts.conf" <<EOF
<?xml version="1.0"?>
<!DOCTYPE fontconfig SYSTEM "urn:fontconfig:fonts.dtd">
<fontconfig><dir>$fonts</dir><cachedir>$conf/cache</cachedir></fontconfig>
EOF
FONTCONFIG_FILE="$conf/fonts.conf" TZ=UTC uv run --no-project --python 3.14 --with vl-convert-python==2.0.0rc7 \
  python -I tests/sources/vl-convert-render.py
