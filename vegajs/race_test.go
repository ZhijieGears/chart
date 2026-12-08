//go:build race

package vegajs

const raceEnabled = true

// deadlineRows is the size of the charts the deadline tests stop. QuickJS does not stop inside one native step, and
// under the race detector JSON.parse of the spec of 100000 bars alone takes 3 to 6 s (134 ms without it, 2026-12-09),
// so the deadline tests draw 10000 bars, which still take far longer than their deadline.
const deadlineRows = 10000
