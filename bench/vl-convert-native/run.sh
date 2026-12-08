#!/usr/bin/env bash
# The native measurement of vl-convert (devkit README, bench/native.yaml): bench.py with vl-convert-python 2.0.0rc7,
# in UTC and with only the Gear's fonts, as tests/sources/vl-convert-render.sh draws the reference.
set -euo pipefail
fonts=$(../fonts.sh)
conf=$(mktemp -d)
trap 'rm -rf "$conf"' EXIT
cat >"$conf/fonts.conf" <<CONF
<?xml version="1.0"?>
<!DOCTYPE fontconfig SYSTEM "urn:fontconfig:fonts.dtd">
<fontconfig><dir>$fonts</dir><cachedir>$conf/cache</cachedir></fontconfig>
CONF
FONTCONFIG_FILE="$conf/fonts.conf" TZ=UTC uv run --no-project --python 3.14 --with vl-convert-python==2.0.0rc7 \
  python -I bench.py
