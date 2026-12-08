package chart

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	gearkit "github.com/ZhijieGears/gearkit/go"
)

// maxDiffer is the share of pixels of the Gear's PNG that may differ from vl-convert's for the same SVG by more than
// tolerance in a channel. vl-convert 2.0.0-rc7 draws with a newer resvg than okage v0.26.0 ports (0.49), and the two
// smooth edges a little differently: with every difference counted, up to 2.7% of the pixels of a case differ (the
// circles of a scatter chart), with differences above a quarter of the channel's range up to 0.25% (2026-12-08).
// The SVG test above already holds the layout; this one holds the drawing: fonts, glyphs and colors.
const (
	maxDiffer = 0.005
	tolerance = 0x4000
)

var titleDesc = regexp.MustCompile(`^(<svg [^>]*>)<title>[^<]*</title>(<desc>[^<]*</desc>)?`)

// The Gear draws every chart of tests/sources/charts.json as vl-convert, the reference converter, does
// (tests/sources/vl-convert-render.json, launchpad docs/platform/gears.md section 2.4): the same SVG but for the
// title and desc elements the Gear adds, and the same PNG.
func TestRenderMatchesReference(t *testing.T) {
	var ref struct {
		Entries []struct{ Note, SVG, PNG string }
	}
	b, err := os.ReadFile(filepath.Join("tests", "sources", "vl-convert-render.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &ref); err != nil {
		t.Fatal(err)
	}
	cases := map[string]map[string]any{}
	for _, c := range readCases(t, filepath.Join("tests", "cases", "render.json")).Cases {
		cases[c["note"].(string)] = c //nolint:forcetypeassert // every case has a note
	}
	s := serverWith(t, dataDir(t), gearkit.Config{})
	for _, e := range ref.Entries {
		c, ok := cases[e.Note]
		if !ok {
			t.Errorf("no render case %q", e.Note)
			continue
		}
		svg := draw(t, s.URL, c, "svg")
		pngGot := draw(t, s.URL, c, "png")
		if svg == "" || pngGot == "" {
			continue
		}
		svg = titleDesc.ReplaceAllString(svg, "$1")
		if renumber(svg) != renumber(e.SVG) {
			t.Errorf("%s: the SVG differs from vl-convert's", e.Note)
		}
		share, err := differ(pngGot, e.PNG)
		switch {
		case err != nil:
			t.Errorf("%s: %v", e.Note, err)
		case share > maxDiffer:
			t.Errorf("%s: %.3f%% of the pixels differ from vl-convert's", e.Note, share*100)
		}
	}
}

var defID = regexp.MustCompile(`\b(gradient_|clip)(\d+)\b`)

// vl-convert 2.0.0-rc7 counts the ids of gradients and clip paths across the charts its worker drew before (Vega
// 6.4.0's resetSVGDefIds, which the Gear calls before each chart).
func renumber(svg string) string {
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

func draw(t *testing.T, url string, c map[string]any, format string) string {
	t.Helper()
	req := map[string]any{"charts": []any{c["chart"]}}
	params, _ := c["params"].(map[string]any)
	for k, v := range params {
		req[k] = v
	}
	req["format"] = format
	_, _, body, err := post(url+"/render", req)
	var res struct {
		Results []struct {
			Svg string
			PNG string `json:"png"`
		}
	}
	if err != nil || json.Unmarshal(body, &res) != nil || len(res.Results) != 1 {
		t.Errorf("%v: %s %v", c["note"], body, err)
		return ""
	}
	if format == "png" {
		return res.Results[0].PNG
	}
	return res.Results[0].Svg
}

func differ(a, b string) (float64, error) {
	ia, err := decodePNG(a)
	if err != nil {
		return 0, err
	}
	ib, err := decodePNG(b)
	if err != nil {
		return 0, err
	}
	if ia.Bounds() != ib.Bounds() {
		return 1, nil
	}
	n := 0
	for y := ia.Bounds().Min.Y; y < ia.Bounds().Max.Y; y++ {
		for x := ia.Bounds().Min.X; x < ia.Bounds().Max.X; x++ {
			r1, g1, b1, a1 := ia.At(x, y).RGBA()
			r2, g2, b2, a2 := ib.At(x, y).RGBA()
			if max(dist(r1, r2), dist(g1, g2), dist(b1, b2), dist(a1, a2)) > tolerance {
				n++
			}
		}
	}
	return float64(n) / float64(ia.Bounds().Dx()*ia.Bounds().Dy()), nil
}

func dist(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}

func decodePNG(s string) (image.Image, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(b))
}

// The machine's time zone changes nothing (contract/openapi.yaml: dates are read and shown without a time zone):
// the reference test passes again in a process whose local time is 8 hours ahead of UTC, and one 5 hours behind.
func TestTimeZoneOfTheMachineChangesNothing(t *testing.T) {
	if os.Getenv("CHART_TZ_CHILD") != "" {
		t.Skip("the child process runs only TestRenderMatchesReference")
	}
	for _, tz := range []string{"Asia/Shanghai", "America/New_York"} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestRenderMatchesReference$", "-test.count=1")
		cmd.Env = append(os.Environ(), "TZ="+tz, "CHART_TZ_CHILD=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("TZ=%s: %v\n%s", tz, err, out)
		}
	}
}

// A chart gives the same bytes whichever VM draws it and whatever it drew before (contract/openapi.yaml): the same
// heatmap, whose legend has a gradient with a numbered id, and the same jittered points, between other charts.
func TestSameChartSameBytes(t *testing.T) {
	s := serverWith(t, dataDir(t), gearkit.Config{})
	heat := map[string]any{
		"data": map[string]any{"values": []any{map[string]any{"x": "a", "v": 1}, map[string]any{"x": "b", "v": 5}}},
		"mark": "rect", "encoding": map[string]any{"x": map[string]any{"field": "x", "type": "nominal"}, "color": map[string]any{"field": "v", "type": "quantitative"}},
	}
	jitter := map[string]any{
		"data": map[string]any{"values": []any{map[string]any{"x": "a"}, map[string]any{"x": "b"}}},
		"mark": "point", "encoding": map[string]any{"x": map[string]any{"field": "x", "type": "nominal"}, "yOffset": map[string]any{"field": "r", "type": "quantitative"}},
		"transform": []any{map[string]any{"sample": 2}},
	}
	for _, format := range []string{"svg", "png"} {
		_, _, body, err := post(s.URL+"/render", map[string]any{"format": format, "charts": []any{heat, jitter, heat, jitter, heat, jitter}})
		var res struct{ Results []map[string]any }
		if err != nil || json.Unmarshal(body, &res) != nil || len(res.Results) != 6 {
			t.Fatalf("%s: %s %v", format, body, err)
		}
		for i := 2; i < 6; i++ {
			if res.Results[i][format] != res.Results[i%2][format] || res.Results[i][format] == nil {
				t.Errorf("%s: chart %d differs from chart %d", format, i, i%2)
			}
		}
	}
}
