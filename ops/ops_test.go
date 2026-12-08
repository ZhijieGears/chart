package ops

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/go-faster/jx"

	"github.com/ZhijieGears/chart/gen"
)

// Problems is the contract's x-extensible-enum of ChartProblem.problem (launchpad docs/platform/gears.md section 2.2).
func TestProblemsMatchTheContract(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "contract", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`x-extensible-enum: \[([^\]]*)\]`).FindSubmatch(b)
	if m == nil {
		t.Fatal("no x-extensible-enum in the contract")
	}
	var want []string
	for _, v := range strings.Split(string(m[1]), ",") {
		want = append(want, strings.TrimSpace(v))
	}
	if !slices.Equal(Problems, want) {
		t.Errorf("Problems %v, contract %v", Problems, want)
	}
}

func known(f string) bool { return f == "sans-serif" || strings.Contains(f, "serif") }

func paths(ps []gen.ChartProblem) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Problem+" "+p.Path)
	}
	return out
}

func TestCheck(t *testing.T) {
	rows := func(n int) string { return strings.Repeat(`{"a":1},`, n-1) + `{"a":1}` }
	for _, c := range []struct {
		note, spec string
		want       []string
	}{
		{"inline data is not read for properties", `{"data":{"values":[{"url":"x","expr":"y","font":"Comic"}]},"mark":"bar"}`, nil},
		{"datasets are data too", `{"datasets":{"d":[{"signal":1}]},"data":{"name":"d"},"mark":"bar"}`, nil},
		{"a field predicate is no expression", `{"transform":[{"filter":{"field":"a","oneOf":[1,2]}}],"mark":"bar"}`, nil},
		{"not with an expression string", `{"transform":[{"filter":{"not":"datum.a"}}],"mark":"bar"}`, []string{"expression /transform/0/filter"}},
		{"a signal reference", `{"width":{"signal":"w"},"mark":"bar"}`, []string{"expression /width/signal"}},
		{"names are escaped in the pointer", `{"encoding":{"a/b~c":{"expr":"1"}},"mark":"bar"}`, []string{"expression /encoding/a~1b~0c/expr"}},
		{"a font list ending in a generic family", `{"config":{"font":"Helvetica, sans-serif"},"mark":"bar"}`, nil},
		{"number, time and utc format types", `{"encoding":{"x":{"formatType":"utc"}},"mark":"bar"}`, nil},
		{"rows up to the limit", `{"data":{"values":[` + rows(MaxRows) + `]},"mark":"bar"}`, nil},
		{"rows over the limit in values and datasets: where the count passes it", `{"datasets":{"d":[` + rows(MaxRows) + `]},"data":{"values":[{"a":1}]},"mark":"bar"}`, []string{"too_large /datasets/d"}},
		{"rows of CSV text", `{"data":{"values":"` + strings.Repeat(`1\n`, MaxRows+1) + `","format":{"type":"csv"}},"mark":"bar"}`, []string{"too_large /data/values"}},
		{"not JSON", `{"mark":`, []string{"invalid "}},
	} {
		if got := paths(check([]byte(c.spec), known)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.note, got, c.want)
		}
	}
}

func TestLocalesPick(t *testing.T) {
	l := Locales{Number: []string{"ar-AE", "ar-EG", "en-US", "zh-CN"}, Time: []string{"ar-EG", "en-US", "zh-CN", "zh-TW"}}
	for name, want := range map[string][2]string{
		"zh-CN": {"zh-CN", "zh-CN"},
		"zh-TW": {"zh-CN", "zh-TW"},
		"ar-AE": {"ar-AE", "ar-EG"},
		"fi-FI": {"en-US", "en-US"},
	} {
		if n, tm := l.Pick(name); [2]string{n, tm} != want {
			t.Errorf("%s: %s %s, want %v", name, n, tm, want)
		}
	}
}

func TestDescribe(t *testing.T) {
	raw := func(s string) jx.Raw { return jx.Raw(s) }
	for _, c := range []struct {
		chart                gen.Chart
		title, desc, warning string
	}{
		{gen.Chart{"title": raw(`"Sales"`), "description": raw(`"Sales by region"`)}, "Sales", "Sales by region", ""},
		{gen.Chart{"title": raw(`{"text":["Sales","2026"],"subtitle":"x"}`)}, "Sales 2026", "", ""},
		{gen.Chart{"description": raw(`"Sales by region"`)}, "Sales by region", "Sales by region", ""},
		{gen.Chart{"mark": raw(`{"type":"arc"}`)}, "arc chart", "", `the chart has neither title nor description; its accessible name is only "arc chart"`},
		{gen.Chart{"layer": raw(`[]`)}, "chart", "", `the chart has neither title nor description; its accessible name is only "chart"`},
	} {
		title, desc, warning := describe(c.chart)
		if got := []string{title, desc, warning}; !reflect.DeepEqual(got, []string{c.title, c.desc, c.warning}) {
			t.Errorf("%v: %q", c.chart, got)
		}
	}
}

func TestAccessible(t *testing.T) {
	out, w, h, err := accessible(`<svg xmlns="http://www.w3.org/2000/svg" width="104.5" height="345" viewBox="0 0 104.5 345"><rect/></svg>`, "A & B", "<desc>")
	if err != nil || w != 105 || h != 345 || !strings.Contains(out, `viewBox="0 0 104.5 345"><title>A &amp; B</title><desc>&lt;desc&gt;</desc><rect/>`) {
		t.Errorf("%s %d %d %v", out, w, h, err)
	}
}
