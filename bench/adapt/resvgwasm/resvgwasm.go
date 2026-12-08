// Package resvgwasm draws a case's SVG as PNG with resvg 0.51.0 built for WebAssembly (resvg.wasm from the recipe in
// data/recipes.go, data/resvg/src/lib.rs) and run by wazero v1.12.0 in one instance that holds the Gear's fonts: the
// delivery form of the native resvg candidate (launchpad docs/platform/gears.md section 2.3, step 2). The SVG is
// vl-convert's, as for okage and the native resvg.
package resvgwasm

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/ZhijieGears/gearkit/go/datapack"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"

	"github.com/ZhijieGears/chart/data"

	"github.com/ZhijieGears/chart/bench/adapt/chartcase"
)

type renderer struct {
	mod                                      api.Module
	alloc, free, font, done, render, res, rl api.Function
}

var instance = sync.OnceValues(func() (*renderer, error) {
	ctx := context.Background()
	r := data.Recipes()["resvg"].File
	// What a recipe builds goes into the cache Fetch reads, under its sha256 (go run ./data/build build resvg DIR;
	// github.com/ZhijieGears/gearkit/go v0.5.1 datapack/build); once released, Fetch downloads it instead.
	file, err := datapack.Fetch("https://github.com/ZhijieGears/chart/releases/download/data/resvg/"+r.Version+"/"+r.Name, r.SHA256)
	if err != nil {
		return nil, fmt.Errorf("resvg.wasm: %w (go run ./data/build build resvg DIR builds it into the cache)", err)
	}
	wasm, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2))
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		return nil, err
	}
	mod, err := rt.InstantiateWithConfig(ctx, wasm, wazero.NewModuleConfig().WithName("").WithStartFunctions("_initialize"))
	if err != nil {
		return nil, err
	}
	x := &renderer{mod: mod}
	for name, f := range map[string]*api.Function{"rv_alloc": &x.alloc, "rv_free": &x.free, "rv_font": &x.font, "rv_fonts_done": &x.done, "rv_render": &x.render, "rv_result": &x.res, "rv_result_len": &x.rl} {
		if *f = mod.ExportedFunction(name); *f == nil {
			return nil, fmt.Errorf("resvg.wasm lacks the export %s", name)
		}
	}
	files, err := fontFiles()
	if err != nil {
		return nil, err
	}
	for _, b := range files {
		p, err := x.put(ctx, b)
		if err != nil {
			return nil, err
		}
		if n, err := x.font.Call(ctx, uint64(p), uint64(len(b))); err != nil || int32(n[0]) < 1 {
			return nil, errors.Join(errors.New("resvg.wasm: a font file holds no face"), err)
		}
	}
	if _, err := x.done.Call(ctx); err != nil {
		return nil, err
	}
	return x, nil
})

// fontFiles gives the font files of the Gear's four font raw files in the order of their names, as bench/fonts.sh
// extracts them for the native resvg.
func fontFiles() ([][]byte, error) {
	dir, err := chartcase.Data()
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, n := range []string{"liberation", "noto-sans-cjk-sc", "noto-sans-arabic", "noto-sans-hebrew"} {
		r, err := datapack.OpenRaw(dir, n+".tar")
		if err != nil {
			return nil, err
		}
		t := tar.NewReader(bytes.NewReader(r.Bytes()))
		for {
			h, err := t.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, err
			}
			if name := path.Base(h.Name); strings.HasSuffix(name, ".ttf") || strings.HasSuffix(name, ".otf") {
				if files[name], err = io.ReadAll(t); err != nil {
					return nil, err
				}
			}
		}
		_ = r.Close()
	}
	var out [][]byte
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for k := range files {
			if !yield(k) {
				return
			}
		}
	}) {
		out = append(out, files[name])
	}
	return out, nil
}

func (x *renderer) put(ctx context.Context, b []byte) (uint32, error) {
	res, err := x.alloc.Call(ctx, uint64(len(b)))
	if err != nil {
		return 0, err
	}
	p := uint32(res[0])
	if p == 0 || !x.mod.Memory().Write(p, b) {
		return 0, errors.New("resvg.wasm: out of memory")
	}
	return p, nil
}

type input struct {
	svg   []byte
	scale float64
}

func Prepare(c map[string]any) any {
	if _, err := instance(); err != nil {
		panic(err)
	}
	return input{svg: []byte(chartcase.ReferenceSVG(c)), scale: chartcase.Scale(c)}
}

func Run(in any) any {
	x := in.(input) //nolint:forcetypeassert // Prepare's
	r, err := instance()
	if err != nil {
		panic(err)
	}
	ctx := context.Background()
	p, err := r.put(ctx, x.svg)
	if err != nil {
		panic(err)
	}
	defer func() { _, _ = r.free.Call(ctx, uint64(p), uint64(len(x.svg))) }()
	res, err := r.render.Call(ctx, uint64(p), uint64(len(x.svg)), api.EncodeF32(float32(x.scale)))
	if err != nil {
		panic(err)
	}
	if code := int32(res[0]); code != 0 {
		panic(fmt.Errorf("resvg.wasm: rv_render %d", code))
	}
	ptr, err := r.res.Call(ctx)
	if err != nil {
		panic(err)
	}
	n, err := r.rl.Call(ctx)
	if err != nil {
		panic(err)
	}
	b, ok := r.mod.Memory().Read(uint32(ptr[0]), uint32(n[0]))
	if !ok {
		panic("resvg.wasm: result outside memory")
	}
	return bytes.Clone(b)
}
