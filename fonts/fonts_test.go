package fonts

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ZhijieGears/gearkit/go/datapack"
)

func load(t *testing.T) *Set {
	t.Helper()
	manifest, err := os.ReadFile(filepath.Join("..", "gear.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := datapack.Install(dir, manifest); err != nil {
		t.Fatal(err)
	}
	var tars [][]byte
	for _, n := range []string{"liberation", "noto-sans-cjk-sc", "noto-sans-arabic", "noto-sans-hebrew"} {
		b, err := os.ReadFile(filepath.Join(dir, n+".tar"))
		if err != nil {
			t.Fatal(err)
		}
		tars = append(tars, b)
	}
	s, err := Load(tars...)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Liberation Sans 2.1.5 has Hebrew letters itself.
func TestFallbackTakesTheNearestWeight(t *testing.T) {
	s := load(t)
	for _, c := range []struct {
		text, weight, family string
	}{
		{"الجنوب", "", "Noto Sans Arabic"},
		{"الجنوب", "bold", "Noto Sans Arabic"},
		{"华南", "", "Noto Sans CJK SC"},
		{"华南", "bold", "Noto Sans CJK SC"},
	} {
		if got, want := s.Measure("", c.weight, "sans-serif", 10, c.text), s.Measure("", c.weight, c.family, 10, c.text); got != want || got == 0 {
			t.Errorf("%s %s: %v through fallback, %v in %s", c.text, c.weight, got, want, c.family)
		}
	}
	if r, b := s.Measure("", "", "sans-serif", 10, "الجنوب"), s.Measure("", "bold", "sans-serif", 10, "الجنوب"); r >= b {
		t.Errorf("regular %v is not narrower than bold %v", r, b)
	}
}

func TestMeasure(t *testing.T) {
	s := load(t)
	// Liberation Sans 2.1.5 digits advance 1139 of 2048 units (its hmtx), 11.123 px for two at 10 px.
	if w := s.Measure("", "", "sans-serif", 10, "55"); w < 11.12 || w > 11.13 {
		t.Errorf("55: %v", w)
	}
	if a, b := s.Measure("", "", "sans-serif", 10, "  a  b "), s.Measure("", "", "sans-serif", 10, "a b"); a != b {
		t.Errorf("white space: %v, %v", a, b)
	}
	if w := s.Measure("", "", "sans-serif", 10, "ยอด"); w <= 0 {
		t.Errorf("Thai: %v", w)
	}
	if w := s.Measure("", "", "sans-serif", 0, "a"); w != 0 {
		t.Errorf("size 0: %v", w)
	}
}

func TestKnownAndMissing(t *testing.T) {
	s := load(t)
	for f, want := range map[string]bool{
		"sans-serif": true, `"Liberation Serif"`: true, "noto sans cjk sc": true, "Helvetica, monospace": true,
		"Helvetica": false, "Comic Sans MS, Arial": false,
	} {
		if s.Known(f) != want {
			t.Errorf("Known(%s) = %v", f, !want)
		}
	}
	if got := s.Missing("a 华 ب א ยย 😀\t"); !slices.Equal(got, []rune{'ย', '😀'}) {
		t.Errorf("Missing: %q", got)
	}
}
