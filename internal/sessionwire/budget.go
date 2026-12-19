package sessionwire

import "time"

// Budget is the root's current one-shot checkpoint state.
type Budget struct {
	State      string
	Generation int64
}

// BudgetLimits holds the optional limits of one checkpoint.
type BudgetLimits struct {
	CostUSD  *float64
	Duration *time.Duration
}

// BudgetChange pairs a checkpoint state with its committed chat receipt.
type BudgetChange struct {
	Budget  Budget
	Receipt string
}
