package ops

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/go-faster/jx"

	"github.com/ZhijieGears/chart/gen"
)

// The values of ChartProblem.problem (contract/openapi.yaml, x-extensible-enum).
const (
	ProblemExpression   = "expression"
	ProblemRemote       = "remote"
	ProblemUnsupported  = "unsupported"
	ProblemUnknownFont  = "unknown_font"
	ProblemMissingGlyph = "missing_glyph"
	ProblemInvalid      = "invalid"
	ProblemTooLarge     = "too_large"
)

var Problems = []string{ProblemExpression, ProblemRemote, ProblemUnsupported, ProblemUnknownFont, ProblemMissingGlyph, ProblemInvalid, ProblemTooLarge}

func specJSON(c gen.Chart) []byte {
	var b bytes.Buffer
	b.WriteByte('{')
	keys := make([]string, 0, len(c))
	for k := range c {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		name, _ := json.Marshal(k)
		b.Write(name)
		b.WriteByte(':')
		b.Write(c[k])
	}
	b.WriteByte('}')
	return b.Bytes()
}

// MaxRows is the most rows of inline data a chart may have, in all its data together: a chart of that many rows draws
// within half of the engine's memory limit (vegajs.MemoryLimit; vegajs_test.go) and in about 8 to 13 s.
const MaxRows = 100000

// fontProperty is a property of a font family in Vega-Lite 6.5.0: font, labelFont, titleFont and the like.
func fontProperty(k string) bool {
	name, ok := strings.CutSuffix(k, "Font")
	return k == "font" || (ok && name != "" && name[0] >= 'a' && name[0] <= 'z')
}

// check finds what the operation does not draw (contract/openapi.yaml, render): the properties of Vega-Lite 6.5.0
// that hold Vega expressions (vega-lite-schema.json: ExprRef.expr, SignalRef.signal, Axis.labelExpr,
// CalculateTransform.calculate, string FilterTransform.filter and predicate test), what loads from a URL, links,
// custom format types, Vega specifications and fonts the Gear does not have. Inline data (data.values, datasets) and
// usermeta are data, not read for these.
func check(spec []byte, known func(string) bool) []gen.ChartProblem {
	d := json.NewDecoder(bytes.NewReader(spec))
	d.UseNumber()
	var root any
	if err := d.Decode(&root); err != nil {
		return []gen.ChartProblem{problem(ProblemInvalid, "", err.Error())}
	}
	top, _ := root.(map[string]any)
	var out []gen.ChartProblem
	if s, _ := top["$schema"].(string); strings.Contains(s, "/schema/vega/") {
		out = append(out, problem(ProblemUnsupported, "/$schema", "a Vega specification: the operation draws Vega-Lite specifications"))
	}
	rows, rowsAt := 0, ""
	count := func(v any, path string) {
		n := 0
		switch v := v.(type) {
		case []any:
			n = len(v)
		case string:
			n = strings.Count(v, "\n")
		}
		if rows += n; rows > MaxRows && rowsAt == "" {
			rowsAt = path
		}
	}
	var walk func(v any, path string, key string)
	walk = func(v any, path, key string) {
		switch v := v.(type) {
		case map[string]any:
			for _, k := range slices.Sorted(func(yield func(string) bool) {
				for k := range v {
					if !yield(k) {
						return
					}
				}
			}) {
				child, p := v[k], path+"/"+pointer(k)
				switch {
				case k == "expr" || k == "signal" || k == "labelExpr" || k == "calculate":
					out = append(out, problem(ProblemExpression, p, k+" is a Vega expression"))
					continue
				case (k == "filter" || k == "test") && predicateHasExpression(child):
					out = append(out, problem(ProblemExpression, p, k+" with a string is a Vega expression predicate"))
					continue
				case k == "url":
					out = append(out, problem(ProblemRemote, p, "loading from a URL is not allowed: pass the data inline"))
					continue
				case k == "href":
					out = append(out, problem(ProblemUnsupported, p, "links are not drawn"))
					continue
				case k == "formatType":
					if s, ok := child.(string); ok && s != "number" && s != "time" && s != "utc" {
						out = append(out, problem(ProblemUnsupported, p, "custom format type "+strconv.Quote(s)))
					}
					continue
				case k == "customFormatTypes":
					if child == true {
						out = append(out, problem(ProblemUnsupported, p, "custom format types are not available"))
					}
					continue
				case k == "values" && key == "data":
					count(child, p)
					continue
				case k == "datasets":
					if m, ok := child.(map[string]any); ok {
						for _, name := range slices.Sorted(maps.Keys(m)) {
							count(m[name], p+"/"+pointer(name))
						}
					}
					continue
				case k == "usermeta":
					continue
				case k == "mark" || (k == "type" && key == "mark"):
					if child == "image" {
						out = append(out, problem(ProblemRemote, p, "image marks load images from URLs"))
						continue
					}
				case fontProperty(k):
					if s, ok := child.(string); ok && !known(s) {
						out = append(out, problem(ProblemUnknownFont, p, "no bundled font for "+strconv.Quote(s)+": name one, or end the list with a generic family such as sans-serif"))
						continue
					}
				}
				walk(child, p, k)
			}
		case []any:
			for i, e := range v {
				walk(e, path+"/"+strconv.Itoa(i), key)
			}
		}
	}
	walk(root, "", "")
	if rowsAt != "" {
		out = append(out, problem(ProblemTooLarge, rowsAt, fmt.Sprintf("%d rows of data; a chart has at most %d: aggregate or sample them before the call", rows, MaxRows)))
	}
	return out
}

// A predicate composition's leaves are field predicates (objects) or expression strings (Vega-Lite 6.5.0
// vega-lite-schema.json: PredicateComposition).
func predicateHasExpression(v any) bool {
	switch v := v.(type) {
	case string:
		return true
	case map[string]any:
		for _, k := range []string{"and", "or"} {
			if list, ok := v[k].([]any); ok && slices.ContainsFunc(list, predicateHasExpression) {
				return true
			}
		}
		if n, ok := v["not"]; ok {
			return predicateHasExpression(n)
		}
	}
	return false
}

// pointer escapes a property name for a JSON Pointer (RFC 6901 section 3).
func pointer(k string) string { return strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1") }

func problem(code, path, detail string) gen.ChartProblem {
	return gen.ChartProblem{Problem: code, Path: path, Detail: gen.NewOptString(detail)}
}

func rawString(r jx.Raw) string {
	var s string
	if json.Unmarshal(r, &s) != nil {
		return ""
	}
	return s
}
