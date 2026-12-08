// Text widths as vl-convert 1.9.0 gives them to Vega 6.4.0 (vl-convert-rs/src/converter.rs).
(function () {
  "use strict";
  const g = globalThis;
  const widths = new Map();
  vega.textMetrics.width = function (item, text) {
    const size = vega.fontSize(item);
    if (!(size > 0) || text == null) return 0;
    const t = String(text);
    const style = item.fontStyle == null ? "" : String(item.fontStyle);
    const weight = item.fontWeight == null ? "" : String(item.fontWeight);
    const family = vega.fontFamily(item);
    const key = style + "\u0000" + weight + "\u0000" + size + "\u0000" + family + "\u0000" + t;
    let w = widths.get(key);
    if (w === undefined) {
      if (widths.size >= 100000) widths.clear();
      w = __measure(style, weight, family, size, t);
      widths.set(key, w);
    }
    return item.limit > 0 ? Math.min(w, item.limit) : w;
  };

  function message(e) {
    return e && e.message ? String(e.message) : String(e);
  }
  const refuse = () => Promise.reject(new Error("loading data or images is not allowed"));
  const loader = { load: refuse, sanitize: refuse, http: refuse, file: refuse };

  g.__render = function (spec, number, time) {
    g.__seed();
    // Vega 6.4.0 counts the ids of gradients and clip paths across the charts of a VM (resetSVGDefIds).
    vega.resetSVGDefIds();
    // QuickJS 2026-06-04 (modernc.org/libquickjs v0.16.0) sets an existing property without allocating, so an error
    // logged after the VM ran out of memory still shows (vegajs.go).
    const out = { warnings: [], failed: false };
    g.__out = out;
    const logger = {
      level(l) { return l == null ? vega.Warn : this; },
      error(e) {
        out.failed = true;
        try { if (out.invalid == null) out.invalid = message(e); } catch (_) { return this; }
        return this;
      },
      warn(...m) { out.warnings.push(m.map(message).join(" ")); return this; },
      info() { return this; },
      debug() { return this; },
    };
    let view;
    try {
      const vg = vegaLite.compile(JSON.parse(spec), { logger }).spec;
      view = new vega.View(vega.parse(vg), {
        renderer: "none", logger, loader,
        locale: { number: vegaLocales.number[number], time: vegaLocales.time[time] },
      });
    } catch (e) {
      out.failed = true;
      out.invalid = message(e);
      return;
    }
    view.toSVG().then(
      (svg) => { out.svg = svg; view.finalize(); },
      (e) => { out.failed = true; out.invalid = message(e); view.finalize(); },
    );
  };
  g.__result = function () {
    const out = g.__out;
    g.__out = null;
    return JSON.stringify(out);
  };
})();
