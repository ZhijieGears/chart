// Package okage draws a case's SVG as PNG with okage v0.26.0, the pure Go port of resvg 0.49, through the Gear's
// fonts (fonts.Set.PNG). The SVG is vl-convert's (tests/sources/vl-convert-render.json), which the Gear's equals but
// for its title and desc, as the native resvg candidate reads it.
package okage

import (
	"github.com/ZhijieGears/chart/fonts"

	"github.com/ZhijieGears/chart/bench/adapt/chartcase"
)

type input struct {
	f     *fonts.Set
	svg   []byte
	scale float64
}

func Prepare(c map[string]any) any {
	f, err := chartcase.Fonts()
	if err != nil {
		panic(err)
	}
	return input{f: f, svg: []byte(chartcase.ReferenceSVG(c)), scale: chartcase.Scale(c)}
}

func Run(in any) any {
	x := in.(input) //nolint:forcetypeassert // Prepare's
	b, _, _, err := x.f.PNG(x.svg, x.scale)
	if err != nil {
		panic(err)
	}
	return b
}
