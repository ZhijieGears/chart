//go:build !race

package vegajs

const raceEnabled = false

// deadlineRows is the size of the charts the deadline tests stop (race_test.go).
const deadlineRows = 100000
