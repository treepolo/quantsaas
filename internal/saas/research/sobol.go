package research

import "math/bits"

// Each row supplies the polynomial's interior bits and odd initial
// direction numerators. Dimension one uses the base-two van der Corput net.
var sobolSeeds = []struct {
	a uint64
	m []uint64
}{
	{0, nil}, {0, []uint64{1}}, {1, []uint64{1, 3}}, {1, []uint64{1, 3, 1}},
	{2, []uint64{1, 1, 1}}, {1, []uint64{1, 1, 3, 3}}, {4, []uint64{1, 3, 5, 13}},
	{2, []uint64{1, 1, 5, 5, 17}}, {4, []uint64{1, 1, 5, 5, 5}}, {7, []uint64{1, 1, 7, 11, 19}},
	{11, []uint64{1, 1, 5, 1, 1}}, {13, []uint64{1, 1, 1, 3, 11}}, {14, []uint64{1, 3, 5, 5, 31}},
}
var directions = func() [][64]uint64 {
	table := make([][64]uint64, len(sobolSeeds))
	for axis, seed := range sobolSeeds {
		row := &table[axis]
		degree := len(seed.m)
		for j := 0; j < 64; j++ {
			switch {
			case axis == 0:
				row[j] = uint64(1) << (63 - j)
			case j < degree:
				row[j] = seed.m[j] << (63 - j)
			default:
				v := row[j-degree]
				row[j] = v ^ (v >> degree)
				for k := 1; k < degree; k++ {
					if seed.a>>(degree-1-k)&1 != 0 {
						row[j] ^= row[j-k]
					}
				}
			}
		}
	}
	return table
}()

func (d Design) sobol(ordinal int) int {
	if d.tree != nil || d.jump != nil || len(d.Axes) > len(directions) {
		return -1
	}
	index, scale := 0, 1
	for axis, a := range d.Axes {
		var part uint64
		for g := uint64(ordinal ^ (ordinal >> 1)); g != 0; g &= g - 1 {
			part ^= directions[axis][bits.TrailingZeros64(g)]
		}
		digit, _ := bits.Mul64(part, uint64(len(a.Values)))
		index += int(digit) * scale
		scale *= len(a.Values)
	}
	return index
}
