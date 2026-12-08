// Command make writes tests/cases/render.json. The charts that are drawn come from tests/sources/charts.json, and
// what they should give (drawn, and the size of the drawing) from vl-convert's drawings of the same charts,
// tests/sources/vl-convert-render.json; the charts that are not drawn are written here, each with the page of
// Vega-Lite's documentation that defines the feature the contract refuses. It never calls the Gear's code
// (launchpad docs/platform/gears.md section 2.4).
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

const docs = "https://vega.github.io/vega-lite/docs/"

type obj = map[string]any

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tests/make <directory>")
		os.Exit(2)
	}
	cases, err := drawn()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	cases = append(cases, refused()...)
	file := obj{"operation": "render", "echo": []string{"svg", "png", "warnings", "problems.detail"}, "cases": cases}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(file); err != nil {
		panic(err)
	}
	path := filepath.Join(os.Args[1], "cases", "render.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		panic(err)
	}
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	return d.Decode(v)
}

var svgSize = regexp.MustCompile(`^<svg [^>]*width="([0-9.]+)" height="([0-9.]+)"`)

func drawn() ([]any, error) {
	var in struct {
		Charts []struct {
			Note   string
			Params obj
			Chart  any
		}
	}
	var ref struct {
		Entries []struct{ Note, SVG, PNG string }
	}
	if err := readJSON(filepath.Join("tests", "sources", "charts.json"), &in); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join("tests", "sources", "vl-convert-render.json"), &ref); err != nil {
		return nil, err
	}
	if len(ref.Entries) != len(in.Charts) {
		return nil, fmt.Errorf("%d charts, %d drawings of vl-convert: run tests/sources/vl-convert-render.sh", len(in.Charts), len(ref.Entries))
	}
	var out []any
	for i, c := range in.Charts {
		e := ref.Entries[i]
		if e.Note != c.Note {
			return nil, fmt.Errorf("chart %d is %q, vl-convert's drawing %d is %q", i, c.Note, i, e.Note)
		}
		var w, h int
		if c.Params["format"] == "png" {
			b, err := base64.StdEncoding.DecodeString(e.PNG)
			if err != nil || len(b) < 24 {
				return nil, fmt.Errorf("%s: PNG of %d bytes: %w", c.Note, len(b), err)
			}
			// The IHDR chunk is first (PNG specification, 3rd edition, section 11.2.2).
			w, h = int(binary.BigEndian.Uint32(b[16:20])), int(binary.BigEndian.Uint32(b[20:24]))
		} else {
			m := svgSize.FindStringSubmatch(e.SVG)
			if m == nil {
				return nil, fmt.Errorf("%s: no SVG size", c.Note)
			}
			w, h = ceil(m[1]), ceil(m[2])
		}
		out = append(out, obj{
			"note": c.Note, "source": "reference", "params": c.Params, "chart": c.Chart,
			"valid": true, "problems": []any{}, "width": w, "height": h,
		})
	}
	return out, nil
}

func ceil(s string) int {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		panic(err)
	}
	n := int(f)
	if float64(n) < f {
		n++
	}
	return n
}

var bars = obj{"values": []any{obj{"a": "A", "b": 28}, obj{"a": "B", "b": 55}}}

func bar(extra obj) obj {
	c := obj{"data": bars, "mark": "bar", "encoding": obj{"x": obj{"field": "a", "type": "nominal"}, "y": obj{"field": "b", "type": "quantitative"}}}
	for k, v := range extra {
		c[k] = v
	}
	return c
}

func not(note, source string, chart obj, problems ...obj) obj {
	ps := make([]any, len(problems))
	for i, p := range problems {
		ps[i] = p
	}
	return obj{"note": note, "source": source, "params": obj{}, "chart": chart, "valid": false, "problems": ps}
}

func p(problem, path string) obj { return obj{"problem": problem, "path": path} }

// refused gives the charts the contract does not draw (contract/openapi.yaml, render).
func refused() []any {
	enc := obj{"x": obj{"field": "a", "type": "nominal"}, "y": obj{"field": "b", "type": "quantitative"}}
	withEnc := func(k string, v any) obj {
		e := obj{}
		for kk, vv := range enc {
			e[kk] = vv
		}
		e[k] = v
		return e
	}
	return []any{
		not("expression: a calculate transform", docs+"calculate.html",
			bar(obj{"transform": []any{obj{"calculate": "datum.b * 2", "as": "c"}}}), p("expression", "/transform/0/calculate")),
		not("expression: a filter transform with an expression string", docs+"filter.html#filter-expression",
			bar(obj{"transform": []any{obj{"filter": "datum.b > 30"}}}), p("expression", "/transform/0/filter")),
		not("expression: an expression string inside a predicate composition", docs+"predicate.html#composition",
			bar(obj{"transform": []any{obj{"filter": obj{"and": []any{obj{"field": "b", "gt": 1}, "datum.b < 50"}}}}}), p("expression", "/transform/0/filter")),
		not("expression: a condition test string", docs+"condition.html",
			bar(obj{"encoding": withEnc("color", obj{"condition": obj{"test": "datum.b > 30", "value": "red"}, "value": "grey"})}), p("expression", "/encoding/color/condition/test")),
		not("expression: labelExpr of an axis", docs+"axis.html#labels",
			bar(obj{"encoding": withEnc("x", obj{"field": "a", "type": "nominal", "axis": obj{"labelExpr": "upper(datum.label)"}})}), p("expression", "/encoding/x/axis/labelExpr")),
		not("expression: an expr reference as a mark property", docs+"parameter.html#expr",
			bar(obj{"mark": obj{"type": "bar", "opacity": obj{"expr": "0.5"}}}), p("expression", "/mark/opacity/expr")),
		not("expression: a parameter defined by an expression", docs+"parameter.html",
			bar(obj{"params": []any{obj{"name": "k", "expr": "2 * 3"}}}), p("expression", "/params/0/expr")),
		not("remote: data from a URL", docs+"data.html#url",
			obj{"data": obj{"url": "https://example.com/data.json"}, "mark": "bar", "encoding": enc}, p("remote", "/data/url")),
		not("remote: an image mark", docs+"image.html",
			obj{"data": bars, "mark": "image", "encoding": withEnc("url", obj{"field": "a"})}, p("remote", "/encoding/url"), p("remote", "/mark")),
		not("unsupported: a link channel", docs+"encoding.html#href",
			bar(obj{"encoding": withEnc("href", obj{"field": "a"})}), p("unsupported", "/encoding/href")),
		not("unsupported: a custom format type", docs+"config.html#custom-format-type",
			bar(obj{"encoding": withEnc("y", obj{"field": "b", "type": "quantitative", "axis": obj{"format": "x", "formatType": "myFormat"}})}), p("unsupported", "/encoding/y/axis/formatType")),
		not("unsupported: a Vega specification", "https://vega.github.io/vega/docs/specification/",
			obj{"$schema": "https://vega.github.io/schema/vega/v6.json", "width": 100, "height": 100, "marks": []any{}}, p("unsupported", "/$schema")),
		not("unknown_font: a font family the Gear does not bundle, without a generic family", docs+"config.html#top-level-config",
			bar(obj{"config": obj{"font": "Comic Sans MS"}}), p("unknown_font", "/config/font")),
		not("missing_glyph: Thai text, which no bundled font has", "https://github.com/notofonts/thai",
			bar(obj{"title": "ยอดขาย"}), p("missing_glyph", "")),
		not("invalid: a mark type Vega-Lite does not have", docs+"mark.html#types",
			bar(obj{"mark": "bars"}), p("invalid", "")),
	}
}
