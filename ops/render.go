package ops

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/ZhijieGears/chart/fonts"
	"github.com/ZhijieGears/chart/gen"
	"github.com/ZhijieGears/chart/vegajs"
)

type Options struct {
	PNG          bool
	Scale        float64
	Number, Time string
}

func OptionsOf(req *gen.RenderRequest, locales Locales) Options {
	number, time := locales.Pick(string(req.Locale.Or(gen.LocaleEnUS)))
	return Options{
		PNG:    req.Format.Or(gen.RenderRequestFormatSvg) == gen.RenderRequestFormatPNG,
		Scale:  req.Scale.Or(1),
		Number: number, Time: time,
	}
}

type Locales struct{ Number, Time []string }

// Pick gives the locale of each kind for name (contract/openapi.yaml, Locale): name itself, else the first of the
// same language, else en-US.
func (l Locales) Pick(name string) (number, time string) {
	pick := func(have []string) string {
		if slices.Contains(have, name) {
			return name
		}
		lang, _, _ := strings.Cut(name, "-")
		for _, h := range slices.Sorted(slices.Values(have)) {
			if strings.HasPrefix(h, lang+"-") {
				return h
			}
		}
		return "en-US"
	}
	return pick(l.Number), pick(l.Time)
}

type Renderer struct {
	Engine *vegajs.Engine
	Fonts  *fonts.Set
}

func RenderAll(ctx context.Context, r Renderer, o Options, charts []gen.Chart) ([]gen.RenderResult, error) {
	out := make([]gen.RenderResult, len(charts))
	errs := make([]error, len(charts))
	var wg sync.WaitGroup
	for i, c := range charts {
		wg.Go(func() { out[i], errs[i] = Render(ctx, r, o, c) })
	}
	wg.Wait()
	return out, errors.Join(errs...)
}

// Render draws one chart (contract/openapi.yaml, render).
func Render(ctx context.Context, r Renderer, o Options, c gen.Chart) (gen.RenderResult, error) {
	spec := specJSON(c)
	if p := check(spec, r.Fonts.Known); len(p) > 0 {
		return notDrawn(p, nil), nil
	}
	res, err := r.Engine.Render(ctx, spec, o.Number, o.Time)
	switch {
	case errors.Is(err, vegajs.ErrTooLarge):
		return notDrawn([]gen.ChartProblem{problem(ProblemTooLarge, "", err.Error())}, nil), nil
	case err != nil:
		return gen.RenderResult{}, err
	}
	warnings := slices.Clone(res.Warnings)
	if warnings == nil {
		warnings = []string{}
	}
	if res.Invalid != "" {
		return notDrawn([]gen.ChartProblem{problem(ProblemInvalid, "", res.Invalid)}, warnings), nil
	}
	texts, err := svgTexts(res.SVG)
	if err != nil {
		return gen.RenderResult{}, fmt.Errorf("vega's SVG: %w", err)
	}
	var missing []gen.ChartProblem
	for _, t := range texts {
		if m := r.Fonts.Missing(t); len(m) > 0 {
			missing = append(missing, problem(ProblemMissingGlyph, "", fmt.Sprintf("no bundled font has %s, in %q", codePoints(m), t)))
		}
	}
	if len(missing) > 0 {
		return notDrawn(missing, warnings), nil
	}
	title, desc, warn := describe(c)
	if warn != "" {
		warnings = append(warnings, warn)
	}
	doc, width, height, err := accessible(res.SVG, title, desc)
	if err != nil {
		return gen.RenderResult{}, err
	}
	out := gen.RenderResult{Valid: true, Problems: []gen.ChartProblem{}, Warnings: warnings}
	if !o.PNG {
		out.Svg = gen.NewOptString(doc)
		out.Width, out.Height = gen.NewOptInt(width), gen.NewOptInt(height)
		return out, nil
	}
	png, w, h, err := r.Fonts.PNG([]byte(doc), o.Scale)
	if err != nil {
		return gen.RenderResult{}, fmt.Errorf("drawing the SVG: %w", err)
	}
	out.PNG = png
	out.Width, out.Height = gen.NewOptInt(w), gen.NewOptInt(h)
	return out, nil
}

func notDrawn(p []gen.ChartProblem, warnings []string) gen.RenderResult {
	if warnings == nil {
		warnings = []string{}
	}
	return gen.RenderResult{Valid: false, Problems: p, Warnings: warnings}
}

func codePoints(rs []rune) string {
	parts := make([]string, len(rs))
	for i, r := range rs {
		parts[i] = fmt.Sprintf("U+%04X %q", r, r)
	}
	return strings.Join(parts, ", ")
}

func svgTexts(doc string) ([]string, error) {
	d := xml.NewDecoder(strings.NewReader(doc))
	var out []string
	var cur *strings.Builder
	depth := 0
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "text" {
				if depth == 0 {
					cur = &strings.Builder{}
				}
				depth++
			}
		case xml.EndElement:
			if t.Name.Local == "text" {
				if depth--; depth == 0 {
					out = append(out, cur.String())
				}
			}
		case xml.CharData:
			if depth > 0 {
				cur.Write(t)
			}
		}
	}
}

// describe gives the chart's accessible name and description (SVG 2 section 5.9: the title and desc elements): the
// title's text, else the description, else the mark type; and the description. A chart with neither has a warning.
func describe(c gen.Chart) (title, desc, warning string) {
	desc = rawString(c["description"])
	title = titleText(c["title"])
	if title == "" {
		title = desc
	}
	if title == "" {
		kind := "chart"
		if m := rawString(c["mark"]); m != "" {
			kind = m + " chart"
		} else if t, ok := object(c["mark"])["type"].(string); ok {
			kind = t + " chart"
		}
		title = kind
		warning = "the chart has neither title nor description; its accessible name is only " + strconv.Quote(kind)
	}
	return title, desc, warning
}

func titleText(raw []byte) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return ""
	}
	if m, ok := v.(map[string]any); ok {
		v = m["text"]
	}
	switch t := v.(type) {
	case string:
		return t
	case []any:
		var lines []string
		for _, l := range t {
			if s, ok := l.(string); ok {
				lines = append(lines, s)
			}
		}
		return strings.Join(lines, " ")
	}
	return ""
}

func object(raw []byte) map[string]any {
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return m
}

func accessible(doc, title, desc string) (out string, width, height int, err error) {
	end := strings.IndexByte(doc, '>')
	if !strings.HasPrefix(doc, "<svg ") || end < 0 {
		return "", 0, 0, errors.New("vega's SVG does not start with an svg element")
	}
	root := doc[:end]
	w, err1 := strconv.ParseFloat(attr(root, "width"), 64)
	h, err2 := strconv.ParseFloat(attr(root, "height"), 64)
	if err := errors.Join(err1, err2); err != nil {
		return "", 0, 0, fmt.Errorf("vega's SVG size: %w", err)
	}
	width, height = int(math.Ceil(w)), int(math.Ceil(h))
	var b strings.Builder
	b.WriteString(doc[:end+1])
	b.WriteString("<title>")
	_ = xml.EscapeText(&b, []byte(title))
	b.WriteString("</title>")
	if desc != "" {
		b.WriteString("<desc>")
		_ = xml.EscapeText(&b, []byte(desc))
		b.WriteString("</desc>")
	}
	b.WriteString(doc[end+1:])
	return b.String(), width, height, nil
}

func attr(tag, name string) string {
	_, rest, ok := strings.Cut(tag, " "+name+`="`)
	if !ok {
		return ""
	}
	v, _, _ := strings.Cut(rest, `"`)
	return v
}
