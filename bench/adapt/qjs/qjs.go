// Package qjs runs the Gear's JavaScript (vegajs/before.js, vega.js, vegajs/after.js) and text widths in
// github.com/fastschema/qjs v0.0.6 (QuickJS-NG compiled to WebAssembly, run by wazero) instead of
// modernc.org/quickjs v0.28.0 (QuickJS translated to Go).
package qjs

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/fastschema/qjs"

	"github.com/ZhijieGears/chart/bench/adapt/chartcase"
)

type input struct{ spec, locale string }

// settle wraps __render in a promise that resolves once Vega's toSVG chain has settled: fastschema/qjs v0.0.6 runs
// pending jobs only while it awaits a promise (value.go Value.Await, QuickJS-NG's js_std_await), and each await below
// gives the chain one more turn of jobs.
const settle = `globalThis.__settle = async function (spec, number, time) {
  __render(spec, number, time);
  while (globalThis.__out && globalThis.__out.svg === undefined && !globalThis.__out.failed) await null;
  return __result();
};`

var runtime = sync.OnceValues(func() (*qjs.Runtime, error) {
	dir, err := chartcase.Data()
	if err != nil {
		return nil, err
	}
	f, err := chartcase.Fonts()
	if err != nil {
		return nil, err
	}
	rt, err := qjs.New()
	if err != nil {
		return nil, err
	}
	ctx := rt.Context()
	ctx.SetFunc("__measure", func(this *qjs.This) (*qjs.Value, error) {
		a := this.Args()
		if len(a) != 5 {
			return nil, errors.New("__measure takes 5 arguments")
		}
		w := f.Measure(a[0].String(), a[1].String(), a[2].String(), a[3].Float64(), a[4].String())
		return this.Context().NewFloat64(w), nil
	})
	for _, file := range []string{filepath.Join(chartcase.Root(), "vegajs", "before.js"), filepath.Join(dir, "vega.js"), filepath.Join(chartcase.Root(), "vegajs", "after.js")} {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		v, err := ctx.Eval(file, qjs.Code(string(b)), qjs.TypeGlobal())
		if err != nil {
			return nil, err
		}
		v.Free()
	}
	v, err := ctx.Eval("settle.js", qjs.Code(settle), qjs.TypeGlobal())
	if err != nil {
		return nil, err
	}
	v.Free()
	return rt, nil
})

func Prepare(c map[string]any) any {
	if _, err := runtime(); err != nil {
		panic(err)
	}
	return input{chartcase.Spec(c), chartcase.Locale(c)}
}

func Run(in any) any {
	x := in.(input) //nolint:forcetypeassert // Prepare's
	rt, err := runtime()
	if err != nil {
		panic(err)
	}
	global := rt.Context().Global()
	p, err := global.Invoke("__settle", x.spec, x.locale, x.locale)
	if err != nil {
		panic(err)
	}
	v, err := p.Await() // frees p: js_std_await in QuickJS-NG's quickjs-libc.c, as fastschema/qjs v0.0.6 builds it
	if err != nil {
		panic(err)
	}
	s := v.String()
	v.Free()
	var out struct{ SVG, Invalid string }
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		panic(err)
	}
	if out.SVG == "" {
		panic(errors.Join(chartcase.ErrNotDrawn, errors.New(out.Invalid)))
	}
	return out.SVG
}
