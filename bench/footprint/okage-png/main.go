package main

import (
	"github.com/ZhijieGears/chart/bench/adapt/okage"
	"github.com/ZhijieGears/chart/bench/footprint/measure"
)

func main() { measure.Run("png", okage.Prepare, okage.Run) }
