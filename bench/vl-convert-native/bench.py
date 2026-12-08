# The native measurement of vl-convert 2.0.0rc7 for the part svg (devkit README, bench/native.yaml): the drawn cases
# of tests/cases/render.json, each drawn with vegalite_to_svg in its locale and checked against
# tests/sources/vl-convert-render.json as bench/adapt/chartcase checks the Go candidates. Prints
# `value <ns/value> <cpu-ns/value> <B/value>` per sample, `mem <bytes>` when GEARBENCH_MEM=1, `cases <passed>/<total>`.
# B/value and mem see what Python allocates (tracemalloc) and the resident set (/proc/self/statm, proc(5)): V8's heap
# inside vl-convert is not allocated through Python, so B/value counts only the Python side.
import json
import os
import re
import time
import tracemalloc


def rss():
    with open("/proc/self/statm") as f:
        return int(f.read().split()[1]) * os.sysconf("SC_PAGE_SIZE")


cases_file = json.load(open("../../tests/cases/render.json", encoding="utf-8"))
ref = {e["note"]: e["svg"] for e in json.load(open("../../tests/sources/vl-convert-render.json", encoding="utf-8"))["entries"]}
cases = [c for c in cases_file["cases"] if c.get("valid")]
mem = os.environ.get("GEARBENCH_MEM") == "1"
before = rss()

import vl_convert as vlc  # noqa: E402

ids = re.compile(r"\b(gradient_|clip)(\d+)\b")


def bare(svg):
    seen = {}

    def sub(m):
        return seen.setdefault(m.group(0), "%s#%d" % (m.group(1), len(seen)))

    return ids.sub(sub, svg)


def draw(c):
    loc = c.get("params", {}).get("locale", "en-US")
    return vlc.vegalite_to_svg(c["chart"], format_locale=loc, time_format_locale=loc)


passed = sum(1 for c in cases if bare(draw(c)) == bare(ref[c["note"]]))
if mem:
    for _ in range(3):
        for c in cases:
            draw(c)
    print("mem %d" % (rss() - before))
count = int(os.environ.get("GEARBENCH_COUNT", "5"))
reps = 3
n = len(cases)
tracemalloc.start()
for _ in range(count):
    tracemalloc.reset_peak()
    allocated = 0
    c0 = time.process_time_ns()
    t0 = time.perf_counter_ns()
    for _ in range(reps):
        for c in cases:
            start = tracemalloc.get_traced_memory()[0]
            tracemalloc.reset_peak()
            draw(c)
            allocated += tracemalloc.get_traced_memory()[1] - start
    ns = time.perf_counter_ns() - t0
    cpu = time.process_time_ns() - c0
    print("value %d %d %d" % (ns // (reps * n), cpu // (reps * n), allocated // (reps * n)))
print("cases %d/%d" % (passed, n))
