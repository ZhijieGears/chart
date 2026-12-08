// Package fonts measures and draws the text of charts with the bundled fonts only. Measuring and drawing are
// okage v0.26.0's ports of usvg and resvg 0.49, which vl-convert 2.0.0-rc7 measures and draws with.
package fonts

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/xo/okage"
	"github.com/xo/okage/path"
	"github.com/xo/okage/svg"
)

// Generic families map to the bundled families (CSS Fonts Level 4 section 2.1.1 names the generic families).
func generic(family string) (string, bool) {
	switch family {
	case "sans-serif", "cursive", "fantasy", "system-ui":
		return "Liberation Sans", true
	case "serif":
		return "Liberation Serif", true
	case "monospace":
		return "Liberation Mono", true
	}
	return "", false
}

var generics = []string{"sans-serif", "serif", "monospace", "cursive", "fantasy"}

type Set struct {
	db       *svg.FontDatabase
	resolver svg.Option
	families map[string]bool
	covered  sync.Map
}

func Load(tars ...[]byte) (*Set, error) {
	db := svg.NewFontDatabase()
	for _, t := range tars {
		files, err := tarFiles(t)
		if err != nil {
			return nil, err
		}
		for name, b := range files {
			if strings.HasSuffix(name, ".ttf") || strings.HasSuffix(name, ".otf") {
				if len(db.LoadFontData(b)) == 0 {
					return nil, fmt.Errorf("fonts: %s is not a font", name)
				}
			}
		}
	}
	set := []func(string){db.SetSansSerifFamily, db.SetSerifFamily, db.SetMonospaceFamily, db.SetCursiveFamily, db.SetFantasyFamily}
	for i, g := range generics {
		f, _ := generic(g)
		set[i](f)
	}
	s := &Set{db: db, families: map[string]bool{}, resolver: svg.WithFontResolver(svg.FontResolver{SelectFallback: fallback})}
	for f := range db.Faces() {
		for _, n := range f.Families {
			s.families[strings.ToLower(n.Name)] = true
		}
	}
	for _, g := range generics {
		if want, _ := generic(g); !s.families[strings.ToLower(want)] {
			return nil, fmt.Errorf("fonts: no %s", want)
		}
	}
	return s, nil
}

// fallback picks, for a character the font of the text does not have, the face that has it and is closest to that
// font: the same style first, then the nearest weight (CSS Fonts Level 4 section 5.2), then the first loaded. usvg's
// default fallback (okage v0.26.0's DefaultFallbackSelector) takes the first face that has the character whatever its
// weight, so regular text would take a bold face loaded before the regular one.
func fallback(c rune, exclude []svg.FontID, db *svg.FontDatabase) (svg.FontID, bool) {
	base, ok := db.Face(exclude[0])
	if !ok {
		return 0, false
	}
	var best svg.FontID
	bestScore := -1
	for f := range db.Faces() {
		if slices.Contains(exclude, f.ID) {
			continue
		}
		if _, ok := db.NominalGlyph(f.ID, c); !ok {
			continue
		}
		score := abs(int(f.Weight) - int(base.Weight))
		if f.Style != base.Style {
			score += 10000
		}
		if bestScore < 0 || score < bestScore {
			best, bestScore = f.ID, score
		}
	}
	return best, bestScore >= 0
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// tarFiles reads the ustar format of POSIX.1 (IEEE Std 1003.1 (2017), pax, ustar Interchange Format).
func tarFiles(b []byte) (map[string][]byte, error) {
	out := map[string][]byte{}
	for off := 0; off+512 <= len(b); {
		h := b[off : off+512]
		if bytes.Count(h, []byte{0}) == 512 {
			break
		}
		if string(h[257:262]) != "ustar" {
			return nil, errors.New("fonts: not a ustar archive")
		}
		name := strings.TrimRight(string(h[0:100]), "\x00")
		size, err := strconv.ParseInt(strings.TrimRight(strings.TrimSpace(string(h[124:136])), "\x00"), 8, 64)
		if err != nil || size < 0 || int64(off)+512+size > int64(len(b)) {
			return nil, fmt.Errorf("fonts: bad size of %s", name)
		}
		if h[156] == '0' || h[156] == 0 {
			out[name] = b[off+512 : off+512+int(size)]
		}
		off += 512 + int((size+511)/512*512)
	}
	return out, nil
}

// Known reports whether a CSS font-family list names a bundled family or a generic family, so that its text is
// drawn; family names compare without case (CSS Fonts Level 4 section 2.1.1).
func (s *Set) Known(families string) bool {
	for _, f := range strings.Split(families, ",") {
		f = strings.ToLower(strings.Trim(strings.TrimSpace(f), `"'`))
		if _, ok := generic(f); ok || s.families[f] {
			return true
		}
	}
	return false
}

// Measure gives the advance width of text as vl-convert 1.9.0 measures it for Vega's text metrics
// (op_text_width in vl-convert-rs/src/text.rs): the width of the laid out <text> element, with the missing glyph for a character no
// font has; text that cannot be laid out at all is measured as as many zeros in the default family.
func (s *Set) Measure(style, weight, family string, size float64, text string) float64 {
	text = collapse(text)
	if size <= 0 || text == "" {
		return 0
	}
	st := svg.TextStyle{Family: family, Size: float32(size), Weight: fontWeight(weight), Style: fontStyle(style)}
	if r, err := svg.ShapeText(text, st, svg.WithFontDatabase(s.db), s.resolver); err == nil {
		return float64(r.Width())
	}
	r, err := svg.ShapeText(strings.Repeat("0", len(text)), svg.TextStyle{Family: "sans-serif", Size: float32(size)}, svg.WithFontDatabase(s.db), s.resolver)
	if err != nil {
		return 0
	}
	return float64(r.Width())
}

// collapse removes leading and trailing white space and joins runs of it into one space, as an SVG <text> element
// without xml:space does (SVG 1.1 section 10.15).
func collapse(text string) string { return strings.Join(strings.Fields(text), " ") }

func fontWeight(w string) uint16 {
	switch w {
	case "", "normal":
		return 400
	case "bold":
		return 700
	case "lighter":
		return 300
	case "bolder":
		return 800
	}
	if n, err := strconv.ParseFloat(w, 64); err == nil && n >= 1 && n <= 1000 {
		return uint16(math.Round(n))
	}
	return 400
}

func fontStyle(s string) svg.FontStyle {
	switch s {
	case "italic":
		return svg.FontStyleItalic
	case "oblique":
		return svg.FontStyleOblique
	}
	return svg.FontStyleNormal
}

func (s *Set) Missing(text string) []rune {
	var out []rune
	for _, r := range text {
		if unicode.IsSpace(r) || unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r) || strings.ContainsRune(string(out), r) {
			continue
		}
		if !s.covers(r) {
			out = append(out, r)
		}
	}
	return out
}

func (s *Set) covers(r rune) bool {
	if v, ok := s.covered.Load(r); ok {
		return v.(bool) //nolint:forcetypeassert // the map holds only bools
	}
	has := false
	for f := range s.db.Faces() {
		if _, ok := s.db.NominalGlyph(f.ID, r); ok {
			has = true
			break
		}
	}
	s.covered.Store(r, has)
	return has
}

// PNG draws an SVG document at scale image pixels per SVG pixel, as vl-convert 1.9.0's svg_to_png does
// (vl-convert-rs/src/converter.rs): an image of the truncated scaled size, the drawing scaled from the origin.
func (s *Set) PNG(doc []byte, scale float64) (png []byte, width, height int, err error) {
	tree, err := svg.FromData(doc, svg.WithFontDatabase(s.db), s.resolver)
	if err != nil {
		return nil, 0, 0, err
	}
	size := tree.Size()
	w, h := uint32(float64(size.Width())*scale), uint32(float64(size.Height())*scale)
	pm, ok := okage.NewPixmap(w, h)
	if !ok {
		return nil, 0, 0, fmt.Errorf("fonts: no image of %d by %d pixels", w, h)
	}
	svg.Render(tree, path.TransformFromScale(float32(scale), float32(scale)), new(pm.AsMut()))
	b, err := pm.EncodePNG()
	return b, int(w), int(h), err
}
