// Package sobek runs the Gear's JavaScript (vegajs/before.js, vega.js, vegajs/after.js) and text widths in
// github.com/grafana/sobek v0.0.0-20261125131616-0e687e3d4abf (a fork of goja) instead of modernc.org/quickjs v0.28.0.
package sobek

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/grafana/sobek"

	"github.com/ZhijieGears/chart/bench/adapt/chartcase"
)

type input struct{ spec, locale string }

var runtime = sync.OnceValues(func() (*sobek.Runtime, error) {
	dir, err := chartcase.Data()
	if err != nil {
		return nil, err
	}
	f, err := chartcase.Fonts()
	if err != nil {
		return nil, err
	}
	rt := sobek.New()
	if err := rt.Set("__measure", f.Measure); err != nil {
		return nil, err
	}
	for _, file := range []string{filepath.Join(chartcase.Root(), "vegajs", "before.js"), filepath.Join(dir, "vega.js"), filepath.Join(chartcase.Root(), "vegajs", "after.js")} {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		if _, err := rt.RunScript(file, string(b)); err != nil {
			return nil, err
		}
	}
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
	render, _ := sobek.AssertFunction(rt.Get("__render"))
	result, _ := sobek.AssertFunction(rt.Get("__result"))
	if _, err := render(sobek.Undefined(), rt.ToValue(x.spec), rt.ToValue(x.locale), rt.ToValue(x.locale)); err != nil {
		panic(err)
	}
	v, err := result(sobek.Undefined())
	if err != nil {
		panic(err)
	}
	var out struct{ SVG, Invalid string }
	if err := json.Unmarshal([]byte(v.String()), &out); err != nil {
		panic(err)
	}
	if out.SVG == "" {
		panic(errors.Join(chartcase.ErrNotDrawn, errors.New(out.Invalid)))
	}
	return out.SVG
}
