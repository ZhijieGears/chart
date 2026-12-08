// Runs before the bundles of Vega 6.4.0 and Vega-Lite 6.5.0, which are built for browsers (build/vega.min.js).
(function () {
  "use strict";
  const g = globalThis;
  g.self = g;
  g.window = undefined;

  // structuredClone (HTML Living Standard section 2.7.10) for the plain data Vega-Lite clones: objects, arrays,
  // dates and primitives.
  g.structuredClone = function clone(v) {
    if (v === null || typeof v !== "object") return v;
    if (v instanceof Date) return new Date(v.getTime());
    if (Array.isArray(v)) return v.map(clone);
    const o = {};
    for (const k of Object.keys(v)) o[k] = clone(v[k]);
    return o;
  };

  // Local time is UTC: the getters and setters of local time are the UTC ones, and a date-time string without a
  // zone is that wall-clock time in UTC (ECMA-262 section 21.4.3.2 reads it as local time).
  const D = Date;
  const P = D.prototype;
  const localOffset = P.getTimezoneOffset;
  for (const k of ["FullYear", "Month", "Date", "Hours", "Minutes", "Seconds", "Milliseconds"]) {
    P["get" + k] = P["getUTC" + k];
    P["set" + k] = P["setUTC" + k];
  }
  P.getDay = P.getUTCDay;
  P.getTimezoneOffset = function () { return 0; };
  P.toString = P.toUTCString;
  P.toDateString = function () { return this.toUTCString().slice(0, 16); };
  P.toTimeString = function () { return this.toUTCString().slice(17); };
  P.toLocaleString = P.toUTCString;
  P.toLocaleDateString = P.toDateString;
  P.toLocaleTimeString = P.toTimeString;
  const zoned = /(Z|[+-]\d\d(:?\d\d)?|GMT|UTC)(\s*\(.*\))?$/i;
  const dateOnly = /^[+-]?\d{4,6}(-\d\d){0,2}$/;
  function parse(s) {
    s = String(s).trim();
    const t = D.parse(s);
    if (isNaN(t) || zoned.test(s) || dateOnly.test(s)) return t;
    return t - localOffset.call(new D(t)) * 60000;
  }
  function UTCDate(...a) {
    if (!new.target) return new D().toUTCString();
    if (a.length === 0) return new D();
    if (a.length === 1) return new D(typeof a[0] === "string" ? parse(a[0]) : a[0]);
    return new D(D.UTC(...a));
  }
  UTCDate.prototype = P;
  Object.defineProperty(P, "constructor", { value: UTCDate, writable: true, configurable: true });
  UTCDate.UTC = D.UTC;
  UTCDate.now = D.now;
  UTCDate.parse = parse;
  g.Date = UTCDate;

  // Math.random from a fixed seed, set again before each chart: mulberry32
  // (https://gist.github.com/tommyettinger/46a874533244883189143505d203312c).
  let seed = 1;
  Math.random = function () {
    seed = (seed + 0x6d2b79f5) | 0;
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
  g.__seed = function () { seed = 1; };
})();
