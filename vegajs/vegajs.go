// Package vegajs draws Vega-Lite charts with the reference implementation itself, the JavaScript of Vega 6.4.0 and
// Vega-Lite 6.5.0, in modernc.org/quickjs v0.28.0, a JavaScript engine in pure Go whose VMs are not safe for
// concurrent use.
package vegajs

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	gotime "time"

	"modernc.org/quickjs"
)

var (
	//go:embed before.js
	before string
	//go:embed after.js
	after string
)

// MemoryLimit is a backstop: ops limits the rows of a chart first, and a chart of that many rows needs at most
// 512 MiB (vegajs_test.go). When QuickJS runs out of memory inside the dataflow of Vega 6.4.0, Vega may catch the
// error without logging it and draw the chart without its data (200000 bars in 96 MiB, 2026-12-08), so the limit is
// not the way to refuse large charts.
const MemoryLimit = 1 << 30

// interruptEvery is how often a VM whose context is done is interrupted again (Render).
const interruptEvery = 5 * gotime.Millisecond

var ErrTooLarge = errors.New("the chart needs more memory than the limit of one chart")

type Measure func(style, weight, family string, size float64, text string) float64

type Engine struct {
	limit   uintptr
	code    []byte
	measure Measure
	slots   chan struct{}
	mu      sync.Mutex
	idle    []*quickjs.VM
}

type Result struct {
	SVG      string   `json:"svg"`
	Invalid  string   `json:"invalid"`
	Failed   bool     `json:"failed"`
	Warnings []string `json:"warnings"`
}

func New(bundle []byte, measure Measure) (*Engine, error) {
	return newEngine(bundle, measure, MemoryLimit)
}

func newEngine(bundle []byte, measure Measure, limit uintptr) (*Engine, error) {
	vm, err := quickjs.NewVM()
	if err != nil {
		return nil, err
	}
	defer func() { _ = vm.Close() }()
	code, err := vm.Compile(before+"\n;\n"+string(bundle)+"\n;\n"+after, quickjs.EvalGlobal)
	if err != nil {
		return nil, fmt.Errorf("vega.js: %w", err)
	}
	e := &Engine{limit: limit, code: code, measure: measure, slots: make(chan struct{}, runtime.GOMAXPROCS(0))}
	first, err := e.newVM()
	if err != nil {
		return nil, err
	}
	e.idle = append(e.idle, first)
	return e, nil
}

func (e *Engine) newVM() (*quickjs.VM, error) {
	vm, err := quickjs.NewVM()
	if err != nil {
		return nil, err
	}
	// modernc.org/quickjs v0.28.0 passes a whole font size as an int.
	measure := func(style, weight, family string, size any, text string) float64 {
		switch n := size.(type) {
		case int:
			return e.measure(style, weight, family, float64(n), text)
		case int64:
			return e.measure(style, weight, family, float64(n), text)
		case float64:
			return e.measure(style, weight, family, n, text)
		}
		return 0
	}
	if err := vm.RegisterFunc("__measure", measure, false); err != nil {
		_ = vm.Close()
		return nil, err
	}
	if _, err := vm.EvalBytecode(e.code); err != nil {
		_ = vm.Close()
		return nil, fmt.Errorf("vega.js: %w", err)
	}
	vm.SetMemoryLimit(e.limit)
	return vm, nil
}

func (e *Engine) Render(ctx context.Context, spec []byte, number, time string) (Result, error) {
	select {
	case e.slots <- struct{}{}:
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
	defer func() { <-e.slots }()
	vm, err := e.take()
	if err != nil {
		return Result{}, err
	}
	// Each Go call into QuickJS clears an interrupt requested before it (modernc.org/quickjs v0.28.0, VM.Interrupt), and
	// run makes several calls, so once the context is done the VM is interrupted again until run returns: a deadline
	// that passes before a call starts must still stop it.
	ran := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		tick := gotime.NewTicker(interruptEvery)
		defer tick.Stop()
		for {
			vm.Interrupt()
			select {
			case <-ran:
				return
			case <-tick.C:
			}
		}
	})
	r, err := run(vm, spec, number, time)
	close(ran)
	if err == nil && r.Failed && (r.Invalid == "" || strings.Contains(r.Invalid, "out of memory")) {
		// QuickJS 2026-06-04 (modernc.org/libquickjs v0.16.0) throws its InternalError "out of memory" where an allocation
		// fails (quickjs.c, JS_ThrowOutOfMemory); Vega 6.4.0's dataflow catches it and logs it as an error, without its
		// message when even that found no memory.
		err = errors.New("out of memory")
	}
	interrupted := !stop()
	if err != nil || interrupted {
		_ = vm.Close()
		switch {
		case ctx.Err() != nil:
			return Result{}, ctx.Err()
		case err != nil && strings.Contains(err.Error(), "out of memory"):
			return Result{}, ErrTooLarge
		}
		return Result{}, err
	}
	e.mu.Lock()
	e.idle = append(e.idle, vm)
	e.mu.Unlock()
	return r, nil
}

func (e *Engine) take() (*quickjs.VM, error) {
	e.mu.Lock()
	if n := len(e.idle); n > 0 {
		vm := e.idle[n-1]
		e.idle = e.idle[:n-1]
		e.mu.Unlock()
		return vm, nil
	}
	e.mu.Unlock()
	return e.newVM()
}

func run(vm *quickjs.VM, spec []byte, number, time string) (Result, error) {
	if _, err := vm.Call("__render", string(spec), number, time); err != nil {
		return Result{}, err
	}
	for {
		n, err := vm.ExecutePendingJobs()
		if err != nil {
			return Result{}, err
		}
		if n == 0 {
			break
		}
	}
	out, err := vm.Call("__result")
	if err != nil {
		return Result{}, err
	}
	s, ok := out.(string)
	if !ok {
		return Result{}, fmt.Errorf("vegajs: result %T", out)
	}
	var r Result
	if err := json.Unmarshal([]byte(s), &r); err != nil {
		return Result{}, err
	}
	if r.Failed && r.Invalid == "" {
		return r, nil
	}
	if r.SVG == "" && r.Invalid == "" {
		return Result{}, errors.New("vegajs: the chart was neither drawn nor rejected")
	}
	return r, nil
}

func (e *Engine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	var errs []error
	for _, vm := range e.idle {
		errs = append(errs, vm.Close())
	}
	e.idle = nil
	return errors.Join(errs...)
}
