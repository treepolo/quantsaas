package store

import "time"

// ResearchBatch holds only recomputable summaries. Products keep their own snapshots.
type ResearchBatch struct {
	ID        uint
	Owner     uint   `gorm:"uniqueIndex:idx_research_cursor"`
	Digest    string `gorm:"uniqueIndex:idx_research_cursor;size:64"`
	Cursor    int    `gorm:"uniqueIndex:idx_research_cursor"`
	Data      []byte
	Summary   []byte
	CreatedAt time.Time
}

type ResearchProduct struct {
	ID        uint      `json:"id"`
	Owner     uint      `gorm:"index" json:"-"`
	Name      string    `json:"name"`
	Digest    string    `json:"digest"`
	Snapshot  []byte    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
	Hidden    bool      `json:"-"`
}

type ResearchJob struct {
	ID           uint
	Owner        uint   `gorm:"uniqueIndex:idx_research_job"`
	Digest       string `gorm:"uniqueIndex:idx_research_job;size:64"`
	Input        []byte
	Done         int
	Total        int
	Status       string
	Message      string
	MarketHash   string
	ResolvedAxes []byte
	Policy       string
	Target       int
	Exact        string
	Restarts     int
	Failures     int
	StartedAt    *time.Time
	UpdatedAt    time.Time
}
