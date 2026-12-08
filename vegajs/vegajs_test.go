package vegajs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ZhijieGears/gearkit/go/datapack"
)

func bundle(t *testing.T) []byte {
	t.Helper()
	manifest, err := os.ReadFile(filepath.Join("..", "gear.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := datapack.Install(dir, manifest); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "vega.js"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func width(_, _, _ string, size float64, text string) float64 { return 0.6 * size * float64(len(text)) }

func bars(n int) []byte {
	var rows []string
	for i := range n {
		rows = append(rows, fmt.Sprintf(`{"a":"c%d","b":%d}`, i, i))
	}
	return []byte(`{"data":{"values":[` + strings.Join(rows, ",") + `]},"mark":"bar","encoding":{"x":{"field":"a","type":"nominal"},"y":{"field":"b","type":"quantitative"}}}`)
}

func points(n int) []byte {
	var rows []string
	for i := range n {
		rows = append(rows, fmt.Sprintf(`{"x":%d,"y":%d,"c":"g%d"}`, i, (i*37)%1000, i%5))
	}
	return []byte(`{"data":{"values":[` + strings.Join(rows, ",") + `]},"mark":"point","encoding":{"x":{"field":"x","type":"quantitative"},"y":{"field":"y","type":"quantitative"},"color":{"field":"c","type":"nominal"}}}`)
}

// 100000 points need between 128 and 256 MiB (2026-12-08).
func TestTooLargeChart(t *testing.T) {
	e, err := newEngine(bundle(t), width, 128<<20)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := e.Render(context.Background(), points(100000), "en-US", "en-US"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("100000 points: %v %q, want ErrTooLarge", err, r.Invalid)
	}
	r, err := e.Render(context.Background(), bars(3), "en-US", "en-US")
	if err != nil || r.SVG == "" {
		t.Fatalf("3 bars after: %+v %v", r, err)
	}
}

// The largest chart ops lets through, 100000 rows, draws within 512 MiB: 100000 bars, which need more than 256 MiB
// (2026-12-08).
func TestLargestChartsFitTheLimit(t *testing.T) {
	if testing.Short() || raceEnabled {
		t.Skip("draws 100000 bars: 13 s, and many times that under the race detector")
	}
	e, err := newEngine(bundle(t), width, 512<<20)
	if err != nil {
		t.Fatal(err)
	}
	for name, spec := range map[string][]byte{"bars": bars(100000)} {
		r, err := e.Render(context.Background(), spec, "en-US", "en-US")
		if err != nil || r.Invalid != "" || len(r.SVG) < 1<<20 {
			t.Errorf("100000 %s: %v %q, %d bytes of SVG", name, err, r.Invalid, len(r.SVG))
		}
	}
}

func TestChartStopsAtItsDeadline(t *testing.T) {
	e, err := New(bundle(t), width)
	if err != nil {
		t.Fatal(err)
	}
	spec := bars(deadlineRows)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := e.Render(ctx, spec, "en-US", "en-US"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err %v, want the deadline", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("stopped after %v", d)
	}
}

// Each Go call into QuickJS clears an interrupt requested before it (modernc.org/quickjs v0.28.0, VM.Interrupt), so a
// deadline that passes before Render reaches the engine, or between two of its calls, must still stop the chart.
// Render takes a free slot or the passed deadline at random, so 20 tries take the slot about 10 times.
func TestChartStopsWhenItsDeadlineHasPassed(t *testing.T) {
	e, err := New(bundle(t), width)
	if err != nil {
		t.Fatal(err)
	}
	spec := bars(deadlineRows)
	ctx, cancel := context.WithDeadline(context.Background(), time.Now())
	defer cancel()
	for i := range 20 {
		start := time.Now()
		if _, err := e.Render(ctx, spec, "en-US", "en-US"); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("try %d: err %v, want the deadline", i, err)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Fatalf("try %d: stopped after %v", i, d)
		}
	}
}

func TestInvalidAndWarnings(t *testing.T) {
	e, err := New(bundle(t), width)
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.Render(context.Background(), []byte(`{"mark":"bars"}`), "en-US", "en-US")
	if err != nil || r.Invalid == "" || r.SVG != "" {
		t.Errorf("an unknown mark: %+v %v", r, err)
	}
	r, err = e.Render(context.Background(), []byte(`{"data":{"values":[{"a":1}]},"mark":"bar","encoding":{"x":{"field":"a","type":"quantitative"},"shape":{"field":"a"}}}`), "en-US", "en-US")
	if err != nil || r.SVG == "" || len(r.Warnings) == 0 {
		t.Errorf("a channel bar marks do not have: %+v %v", r, err)
	}
}
