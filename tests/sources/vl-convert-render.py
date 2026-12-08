# Draws tests/sources/charts.json with vl-convert, the Vega-Lite reference converter, into
# tests/sources/vl-convert-render.json (launchpad docs/platform/gears.md section 2.4: the reference's output kept as
# a test vector). Run from the repository root with only the Gear's fonts and no time zone:
#
#   tests/sources/vl-convert-render.sh <directory of the unpacked font tars>
import base64
import json
import platform
import sys

import vl_convert as vlc

charts = json.load(open("tests/sources/charts.json", encoding="utf-8"))["charts"]
entries = []
for c in charts:
    p = c["params"]
    loc = p.get("locale", "en-US")
    kw = {"format_locale": loc, "time_format_locale": loc}
    svg = vlc.vegalite_to_svg(c["chart"], **kw)
    png = vlc.vegalite_to_png(c["chart"], scale=p.get("scale", 1), **kw)
    entries.append({"note": c["note"], "svg": svg, "png": base64.b64encode(png).decode()})

out = {
    "reference": {
        "name": "vl-convert",
        "version": vlc.__version__,
        "runtime": "vl-convert-python %s (Vega %s, Vega-Lite %s), Python %s"
        % (vlc.__version__, vlc.get_vega_version(), vlc.get_vegalite_versions()[-1], platform.python_version()),
        "settings": "vegalite_to_svg and vegalite_to_png (scale of the case) with format_locale and "
        "time_format_locale of the case; TZ=UTC; FONTCONFIG_FILE naming only the Gear's fonts "
        "(tests/sources/vl-convert-render.sh)",
    },
    "entries": entries,
}
json.dump(out, open("tests/sources/vl-convert-render.json", "w", encoding="utf-8"), ensure_ascii=False, indent=1)
sys.stdout.write("%d charts\n" % len(entries))
