package structures

// Overlaps compare closing eligibility targets, before delayed executions.
// AOnly/BOnly capture distinct observed groups; one group may include many rallies.
type Overlap struct {
	A, B                                                                          string
	Known, ActiveA, ActiveB, Both, Neither, Enters, Exits, AtOdds, FlipAB, FlipBA int
	AOnly, BOnly, Common                                                          int
}
type Universe struct {
	Labels []string
	IDs    []string
	Pairs  []Overlap
}
