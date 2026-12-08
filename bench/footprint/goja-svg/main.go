package main

import (
	"github.com/ZhijieGears/chart/bench/adapt/goja"
	"github.com/ZhijieGears/chart/bench/footprint/measure"
)

func main() { measure.Run("svg", goja.Prepare, goja.Run) }
