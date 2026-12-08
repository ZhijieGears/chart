package chart

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/gearkit/go/datapack"

	"github.com/ZhijieGears/chart/fonts"
	"github.com/ZhijieGears/chart/gen"
	"github.com/ZhijieGears/chart/ops"
	"github.com/ZhijieGears/chart/vegajs"
)

//go:embed gear.yaml
var Manifest []byte

var fontFiles = []string{"liberation", "noto-sans-cjk-sc", "noto-sans-arabic", "noto-sans-hebrew"}

type Gear struct {
	// The font database and the engine read the raw files in place, and gearkit v0.5.1 unmaps a file once nothing
	// holds its set (runtime.AddCleanup in datapack/file.go).
	data  *datapack.Set
	fonts func() (*fonts.Set, error)
	vega  func() (engine, error)
}

type engine struct {
	e       *vegajs.Engine
	locales ops.Locales
}

var _ gen.Handler = (*Gear)(nil)

// New builds the Gear on the data installed in dataDir. Everything it builds from code or data is a load unit
// registered in the returned Units (launchpad docs/platform/performance.md section 2): data packages, raw files
// and the models of c.Models through Units.Data, the rest through gearkit.Unit; nothing is built at package
// initialization. The units are fonts (the font database of the font files) and vega (the engine compiled from
// vega.js, with its first VM); vega measures text with fonts, so loading it loads fonts.
func New(dataDir string, c gearkit.Config) (*Gear, *gearkit.Units, error) {
	units := gearkit.NewUnits(c)
	data, err := units.Data(dataDir, Manifest)
	if err != nil {
		return nil, nil, err
	}
	g := &Gear{data: data}
	g.fonts = gearkit.Unit(units, "fonts", func() (*fonts.Set, error) {
		tars := make([][]byte, len(fontFiles))
		for i, name := range fontFiles {
			if tars[i], err = data.File(name); err != nil {
				return nil, err
			}
		}
		return fonts.Load(tars...)
	})
	g.vega = gearkit.Unit(units, "vega", func() (engine, error) {
		f, err := g.fonts()
		if err != nil {
			return engine{}, err
		}
		b, err := data.File("vega")
		if err != nil {
			return engine{}, err
		}
		locales, err := localesOf(b)
		if err != nil {
			return engine{}, err
		}
		e, err := vegajs.New(b, f.Measure)
		return engine{e: e, locales: locales}, err
	})
	if err := units.Start(); err != nil && !errors.Is(err, datapack.ErrMissing) {
		return nil, nil, err
	}
	return g, units, nil
}

func localesOf(bundle []byte) (ops.Locales, error) {
	const prefix = "\nglobalThis.vegaLocales = "
	i := bytes.LastIndex(bundle, []byte(prefix))
	if i < 0 {
		return ops.Locales{}, errors.New("vega.js has no vegaLocales")
	}
	var l map[string]map[string]json.RawMessage
	d := json.NewDecoder(bytes.NewReader(bundle[i+len(prefix):]))
	if err := d.Decode(&l); err != nil {
		return ops.Locales{}, err
	}
	names := func(m map[string]json.RawMessage) []string {
		out := make([]string, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		slices.Sort(out)
		return out
	}
	return ops.Locales{Number: names(l["number"]), Time: names(l["time"])}, nil
}

func Open(dataDir string, c gearkit.Config) (http.Handler, error) {
	g, _, err := New(dataDir, c)
	if err != nil {
		return nil, err
	}
	return Handler(g)
}

func Handler(g *Gear) (http.Handler, error) {
	srv, err := gen.NewServer(g,
		gen.WithErrorHandler(gearkit.ErrorHandler),
		gen.WithNotFound(gearkit.NotFound),
		gen.WithMethodNotAllowed(gearkit.MethodNotAllowed),
	)
	if err != nil {
		return nil, err
	}
	return srv, nil
}

func (g *Gear) Render(ctx context.Context, req *gen.RenderRequest) (*gen.RenderOK, error) {
	f, err := g.fonts()
	if err != nil {
		return nil, err
	}
	v, err := g.vega()
	if err != nil {
		return nil, err
	}
	o := ops.OptionsOf(req, v.locales)
	results, err := ops.RenderAll(ctx, ops.Renderer{Engine: v.e, Fonts: f}, o, req.Charts)
	if err != nil {
		return nil, err
	}
	return &gen.RenderOK{Locale: gen.LocaleUsed{Number: o.Number, Time: o.Time}, Results: results}, nil
}

func (g *Gear) NewError(ctx context.Context, err error) *gen.ProblemStatusCode {
	p := gearkit.ProblemFor(ctx, err)
	return &gen.ProblemStatusCode{StatusCode: p.Status, Response: gen.Problem{
		Type: "about:blank", Status: p.Status, Code: p.Code, Retryable: p.Retryable, Detail: gen.NewOptString(p.Detail),
	}}
}
