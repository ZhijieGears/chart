// Package own draws with the Gear itself: Vega 6.4.0 and Vega-Lite 6.5.0 in modernc.org/quickjs v0.28.0, text
// measured with okage v0.26.0, through the operation's code (ops.Render).
package own

import (
	"context"

	"github.com/ZhijieGears/chart/gen"

	"github.com/ZhijieGears/chart/bench/adapt/chartcase"
)

func Prepare(c map[string]any) any {
	if _, err := chartcase.Gear(); err != nil {
		panic(err)
	}
	return chartcase.Request(c, gen.RenderRequestFormatSvg)
}

func Run(in any) any {
	g, err := chartcase.Gear()
	if err != nil {
		panic(err)
	}
	res, err := g.Render(context.Background(), in.(*gen.RenderRequest)) //nolint:forcetypeassert // Prepare's
	if err != nil {
		panic(err)
	}
	return res.Results[0].Svg.Value
}
