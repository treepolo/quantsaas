package structures

import (
	"fmt"
	"strings"
)

var Periods = []int{1, 3, 5, 10, 20, 40, 60, 120, 240}
var Bench = strings.Fields("rank risk cohort mean advance breadth newhigh newlow scatter rotation")
var Peer = strings.Fields("peers lead follow inverse")

func NetworkKey(role string, n, h int) string { return fmt.Sprintf("%s%d_%d", role, n, h) }
func Fields() map[string]bool {
	out := map[string]bool{"o": true, "h": true, "l": true, "c": true}
	for _, n := range Periods {
		for _, stem := range Bench {
			out[fmt.Sprint(stem, n)] = true
		}
	}
	for _, n := range []int{20, 60, 120, 240} {
		for _, h := range []int{1, 5} {
			for _, k := range Peer {
				for _, suf := range []string{"", "_breadth", "_effective"} {
					out[NetworkKey(k, n, h)+suf] = true
				}
			}
		}
	}
	return out
}
