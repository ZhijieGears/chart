package main

import (
	"github.com/ZhijieGears/chart/bench/adapt/own"
	"github.com/ZhijieGears/chart/bench/footprint/measure"
)

func main() { measure.Run("svg", own.Prepare, own.Run) }
