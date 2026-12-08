package main

import (
	"github.com/ZhijieGears/chart/bench/adapt/qjs"
	"github.com/ZhijieGears/chart/bench/footprint/measure"
)

func main() { measure.Run("svg", qjs.Prepare, qjs.Run) }
