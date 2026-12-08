// Package chartcase checks every candidate against vl-convert's drawings of the cases
// (tests/sources/vl-convert-render.json), as the Gear's reference test checks the Gear.
package chartcase

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"

	"github.com/go-faster/jx"

	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/gearkit/go/datapack"

	"github.com/ZhijieGears/chart"
	"github.com/ZhijieGears/chart/fonts"
	"github.com/ZhijieGears/chart/gen"
)

func Root() string {
	dir, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "gear.yaml")); err == nil {
			return dir
		}
		up := filepath.Dir(dir)
		if up == dir {
			panic("no gear.yaml above the working directory")
		}
		dir = up
	}
}

var Data = sync.OnceValues(func() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cache, "gears", "load", "chart")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	return dir, datapack.Install(dir, chart.Manifest)
})

var Gear = sync.OnceValues(func() (*chart.Gear, error) {
	dir, err := Data()
	if err != nil {
		return nil, err
	}
	g, _, err := chart.New(dir, gearkit.LoadModes()["eager"])
	return g, err
})

var mapped []*datapack.Raw

var Fonts = sync.OnceValues(func() (*fonts.Set, error) {
	dir, err := Data()
	if err != nil {
		return nil, err
	}
	var tars [][]byte
	for _, n := range []string{"liberation", "noto-sans-cjk-sc", "noto-sans-arabic", "noto-sans-hebrew"} {
		r, err := datapack.OpenRaw(dir, n+".tar")
		if err != nil {
			return nil, err
		}
		mapped = append(mapped, r)
		tars = append(tars, r.Bytes())
	}
	return fonts.Load(tars...)
})

func Request(c map[string]any, format gen.RenderRequestFormat) *gen.RenderRequest {
	params, _ := c["params"].(map[string]any)
	req := &gen.RenderRequest{Format: gen.NewOptRenderRequestFormat(format), Charts: []gen.Chart{Chart(c)}}
	if s, ok := params["scale"].(json.Number); ok {
		f, err := s.Float64()
		if err != nil {
			panic(err)
		}
		req.Scale = gen.NewOptFloat64(f)
	}
	if l, ok := params["locale"].(string); ok {
		req.Locale = gen.NewOptLocale(gen.Locale(l))
	}
	return req
}

func Chart(c map[string]any) gen.Chart {
	m, ok := c["chart"].(map[string]any)
	if !ok {
		panic("a case without a chart")
	}
	out := gen.Chart{}
	for k, v := range m {
		b, err := json.Marshal(v)
		if err != nil {
			panic(err)
		}
		out[k] = jx.Raw(b)
	}
	return out
}

func Spec(c map[string]any) string {
	b, err := json.Marshal(c["chart"])
	if err != nil {
		panic(err)
	}
	return string(b)
}

func Locale(c map[string]any) string {
	params, _ := c["params"].(map[string]any)
	if l, ok := params["locale"].(string); ok {
		return l
	}
	return "en-US"
}

func Scale(c map[string]any) float64 {
	params, _ := c["params"].(map[string]any)
	if s, ok := params["scale"].(json.Number); ok {
		f, err := s.Float64()
		if err == nil {
			return f
		}
	}
	return 1
}

type drawing struct{ SVG, PNG string }

var reference = sync.OnceValues(func() (map[string]drawing, error) {
	b, err := os.ReadFile(filepath.Join(Root(), "tests", "sources", "vl-convert-render.json"))
	if err != nil {
		return nil, err
	}
	var ref struct {
		Entries []struct{ Note, SVG, PNG string }
	}
	if err := json.Unmarshal(b, &ref); err != nil {
		return nil, err
	}
	out := map[string]drawing{}
	for _, e := range ref.Entries {
		out[e.Note] = drawing{e.SVG, e.PNG}
	}
	return out, nil
})

func ref(c map[string]any) drawing {
	r, err := reference()
	if err != nil {
		panic(err)
	}
	note, _ := c["note"].(string)
	d, ok := r[note]
	if !ok {
		panic("no reference drawing for " + note)
	}
	return d
}

func ReferenceSVG(c map[string]any) string { return ref(c).SVG }

var (
	titleDesc = regexp.MustCompile(`^(<svg [^>]*>)<title>[^<]*</title>(<desc>[^<]*</desc>)?`)
	defID     = regexp.MustCompile(`\b(gradient_|clip)(\d+)\b`)
)

func Bare(svg string) string {
	svg = titleDesc.ReplaceAllString(svg, "$1")
	ids := map[string]string{}
	return defID.ReplaceAllStringFunc(svg, func(id string) string {
		if n, ok := ids[id]; ok {
			return n
		}
		m := defID.FindStringSubmatch(id)
		ids[id] = m[1] + "#" + strconv.Itoa(len(ids))
		return ids[id]
	})
}

func SVGMatches(svg string, c map[string]any) bool { return Bare(svg) == Bare(ReferenceSVG(c)) }

func PNGMatches(b []byte, c map[string]any) bool {
	want, err := base64.StdEncoding.DecodeString(ref(c).PNG)
	if err != nil {
		panic(err)
	}
	share, err := Differ(b, want)
	return err == nil && share <= 0.005
}

func Differ(a, b []byte) (float64, error) {
	ia, err := png.Decode(bytes.NewReader(a))
	if err != nil {
		return 0, err
	}
	ib, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return 0, err
	}
	if ia.Bounds() != ib.Bounds() {
		return 1, nil
	}
	n := 0
	for y := ia.Bounds().Min.Y; y < ia.Bounds().Max.Y; y++ {
		for x := ia.Bounds().Min.X; x < ia.Bounds().Max.X; x++ {
			if far(ia, ib, x, y) {
				n++
			}
		}
	}
	return float64(n) / float64(ia.Bounds().Dx()*ia.Bounds().Dy()), nil
}

func far(a, b image.Image, x, y int) bool {
	r1, g1, b1, a1 := a.At(x, y).RGBA()
	r2, g2, b2, a2 := b.At(x, y).RGBA()
	d := func(p, q uint32) uint32 {
		if p > q {
			return p - q
		}
		return q - p
	}
	return max(d(r1, r2), d(g1, g2), d(b1, b2), d(a1, a2)) > 0x4000
}

var ErrNotDrawn = errors.New("the chart was not drawn")
