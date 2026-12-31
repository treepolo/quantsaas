package structure

import "math"

// Price windows count quotes. Crossings and event windows require uninterrupted market dates.
func roll(out, x, y []float64, run []int, op string, n int) {
	for i := range out {
		out[i] = absent
	}
	if len(out) < n {
		return
	}
	fn := float64(n)
	switch op {
	case "lag":
		copy(out[n:], x[:len(x)-n])
	case "roc":
		for j := n; j < len(x); j++ {
			if p := x[j-n]; p != 0 {
				out[j] = x[j]/p - 1
			}
		}
	case "hi", "lo", "highage", "lowage":
		var stack [241]int
		lo := op == "lo" || op == "lowage"
		age := op == "lowage" || op == "highage"
		left, right, consecutive := 0, 0, 0
		for j, v := range x {
			if math.IsNaN(v) {
				left, right, consecutive = 0, 0, 0
				continue
			}
			consecutive++
			if left < right && stack[left%241] <= j-n {
				left++
			}
			for right > left {
				h := x[stack[(right-1)%241]]
				if (lo && h < v) || (!lo && h > v) {
					break
				}
				right--
			}
			stack[right%241] = j
			right++
			if consecutive >= n {
				p := stack[left%241]
				if age {
					out[j] = float64(j - p)
				} else {
					out[j] = x[p]
				}
			}
		}
	case "age", "recent", "always", "since", "when":
		latest, missing, zero := -1, -1, -1
		for j, v := range x {
			if op == "since" && run[j] >= n+1 && missing < j-n {
				out[j] = flag(latest >= j-n)
			}
			if math.IsNaN(v) {
				missing = j
			} else if v != 0 {
				latest = j
			} else {
				zero = j
			}
			if run[j] < n || missing > j-n {
				continue
			}
			switch op {
			case "recent":
				out[j] = flag(latest > j-n)
			case "always":
				out[j] = flag(zero <= j-n)
			case "age":
				if latest > j-n {
					out[j] = float64(j - latest)
				}
			case "when":
				if latest > j-n {
					out[j] = y[latest]
				}
			}
		}
	case "ema":
		alpha := 2 / (fn + 1)
		seen := 0
		sum := 0.
		for j, v := range x {
			if math.IsNaN(v) {
				seen = 0
				sum = 0
				continue
			}
			seen++
			if seen <= n {
				sum += v
				if seen == n {
					sum /= fn
				}
			} else {
				sum += alpha * (v - sum)
			}
			if seen >= n {
				out[j] = sum
			}
		}
	case "rsi":
		var up, dn float64
		seen := 0
		for j := 1; j < len(x); j++ {
			d := x[j] - x[j-1]
			if math.IsNaN(d) {
				seen = 0
				up, dn = 0, 0
				continue
			}
			seen++
			if seen <= n {
				up += max(d, 0)
				dn += max(-d, 0)
				if seen == n {
					up /= fn
					dn /= fn
				}
			} else {
				up = (up*(fn-1) + max(d, 0)) / fn
				dn = (dn*(fn-1) + max(-d, 0)) / fn
			}
			if seen >= n {
				if up+dn == 0 {
					out[j] = 50
				} else {
					out[j] = 100 * up / (up + dn)
				}
			}
		}
	case "pos":
		for j := n - 1; j < len(x); j++ {
			cnt := 0
			for _, v := range x[j+1-n : j+1] {
				if math.IsNaN(v) {
					cnt = -1
					break
				}
				if v <= x[j] {
					cnt++
				}
			}
			if cnt >= 0 {
				out[j] = float64(cnt) / fn
			}
		}
	default:
		var a, b, c, d, e, f float64
		seen := 0
		var by float64
		for j, p := range x {
			if y != nil {
				by = y[j]
			}
			if math.IsNaN(p) || math.IsNaN(by) {
				a, b, c, d, e, f = 0, 0, 0, 0, 0, 0
				seen = 0
				continue
			}
			if seen >= n {
				old := x[j-n]
				f -= a
				a -= old
				b -= old * old
				if y != nil {
					yo := y[j-n]
					c -= yo
					d -= yo * yo
					e -= old * yo
				}
			}
			seen++
			a += p
			b += p * p
			c += by
			d += by * by
			e += by * p
			f += p * float64(min(n, seen))
			if seen < n {
				continue
			}
			switch op {
			case "sum":
				out[j] = a
			case "avg":
				out[j] = a / fn
			case "sd":
				out[j] = math.Sqrt(max(0, (b-a*a/fn)/fn))
			case "wma":
				out[j] = f / (fn * (fn + 1) / 2)
			case "slope":
				if n > 1 {
					out[j] = (f - a*(fn+1)/2) / (fn * (fn*fn - 1) / 12)
				}
			case "corr":
				v1, v2 := b-a*a/fn, d-c*c/fn
				if v1 > 1e-14 && v2 > 1e-14 {
					out[j] = min(1, max(-1, (e-a*c/fn)/math.Sqrt(v1*v2)))
				}
			}
		}
	}
}
