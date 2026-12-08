package main

import (
	"os"

	gearkit "github.com/ZhijieGears/gearkit/go"

	"github.com/ZhijieGears/chart"
)

var version = "dev"

func main() {
	os.Exit(gearkit.Main(gearkit.Gear{
		Name: "chart", Version: version, Manifest: chart.Manifest, Open: chart.Open,
	}, os.Args[1:], os.Stdout, os.Stderr))
}
