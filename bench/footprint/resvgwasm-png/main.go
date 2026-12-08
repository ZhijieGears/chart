package main

import (
	"github.com/ZhijieGears/chart/bench/adapt/resvgwasm"
	"github.com/ZhijieGears/chart/bench/footprint/measure"
)

func main() { measure.Run("png", resvgwasm.Prepare, resvgwasm.Run) }
