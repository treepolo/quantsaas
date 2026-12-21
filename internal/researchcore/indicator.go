package researchcore

// Indicator returns the same initialized values used by trading rules.
// Non-finite entries are warm-up values, never threshold observations.
func Indicator(bars []Bar, input Input) ([]float64, error) {
	if err := input.check(); err != nil {
		return nil, err
	}
	s := series{bars: bars, values: map[Input][]float64{}}
	return s.get(input), nil
}
