package store

import "time"

// UniverseRun is isolated from Studio's per-instrument queue. A preview is
// immutable. Only the cursor, state and diagnostic change after submission.
type UniverseRun struct {
	ID        uint
	Owner     uint   `gorm:"uniqueIndex:ux_universe_input" json:"-"`
	Digest    string `gorm:"uniqueIndex:ux_universe_input;size:64"`
	Kind      string
	Version   string
	Parent    uint
	Input     []byte `json:"-"`
	Status    string `gorm:"index"`
	Done      int
	Total     int
	Message   string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type UniverseResult struct {
	ID      uint
	RunID   uint `gorm:"uniqueIndex:ux_universe_step"`
	Step    int  `gorm:"uniqueIndex:ux_universe_step"`
	State   string
	Summary []byte
	Detail  []byte
}
type UniverseNote struct {
	ID        uint
	RunID     uint `gorm:"index"`
	Candidate *int
	Symbol    string
	Date      string
	Author    string
	Kind      string
	Body      string
	Evidence  string
	CreatedAt time.Time
}
