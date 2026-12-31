// Package structures defines the authenticated, training-only exchange between
// the local research worker and the QuantSaaS universe queue.
package structures

import (
	"errors"
	"quantsaas/internal/saas/reversal"
)

const (
	Dir     = "data/contest-training/1/structure-v1"
	Version = "tw-structure-1"
	Origin  = "fb6afc67ee361f2c78b078c6ceeb0a2eacd88da3293544710623930d5c646137"
	Archive = "fe4d578a2bc66863dd3768ac2cdd4a875f735e7da16c68e4c8637ec87caf7004"
	Epoch   = "2013-01-02"
	End     = "2017-12-29"
)

var Err = errors.New("結構研究的訓練來源、範圍或檔案不符")

func Verified(c reversal.Coverage) bool {
	return c.SourceRun == 1 && c.Archive == Archive && c.From == Epoch && c.To == End && c.Edition == reversal.Edition && c.Stocks == reversal.Stocks && c.Quoted == reversal.Quoted && c.Days == reversal.Days-reversal.Warm && c.Columns == reversal.Columns
}

type Span struct{ Start, Peak, Group, Missing int }
type Source struct {
	Parent, Archive string
	Turns           [][]Span
}
