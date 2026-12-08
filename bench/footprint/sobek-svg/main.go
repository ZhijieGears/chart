package main

import (
	"github.com/ZhijieGears/chart/bench/adapt/sobek"
	"github.com/ZhijieGears/chart/bench/footprint/measure"
)

func main() { measure.Run("svg", sobek.Prepare, sobek.Run) }
