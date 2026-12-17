package agents

import (
	"testing"

	"bizMate/internal/data/repository"
)

func TestClosestBudgetLimit(t *testing.T) {
	account := func(limit, used, reserved int64) repository.CreditAccount {
		return repository.CreditAccount{Limit: limit, Used: used, Reserved: reserved}
	}

	tests := []struct {
		name       string
		candidates []budgetCandidate
		wantLevel  int
		wantLabel  string
	}{
		{
			name:      "no candidates",
			wantLevel: 0,
		},
		{
			name:       "a zero limit is not a limit",
			candidates: []budgetCandidate{{label: "pool", account: account(0, 10, 0)}},
			wantLevel:  0,
		},
		{
			name:       "below 80% stays quiet",
			candidates: []budgetCandidate{{label: "pool", account: account(100, 79, 0)}},
			wantLevel:  0,
		},
		{
			name:       "80% warns",
			candidates: []budgetCandidate{{label: "pool", account: account(100, 79, 1)}},
			wantLevel:  80,
			wantLabel:  "pool",
		},
		{
			name: "the closest bucket wins",
			candidates: []budgetCandidate{
				{label: "allowance", account: account(100, 10, 0)},
				{label: "pool", account: account(100, 95, 0)},
			},
			wantLevel: 80,
			wantLabel: "pool",
		},
		{
			name:       "exhaustion wins over warning",
			candidates: []budgetCandidate{{label: "pool", account: account(100, 100, 0)}},
			wantLevel:  100,
			wantLabel:  "pool",
		},
		{
			name:       "reserved counts as used",
			candidates: []budgetCandidate{{label: "pool", account: account(100, 50, 50)}},
			wantLevel:  100,
			wantLabel:  "pool",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			level, hit := closestBudgetLimit(test.candidates)
			if level != test.wantLevel {
				t.Fatalf("level = %d, want %d", level, test.wantLevel)
			}
			if hit.label != test.wantLabel {
				t.Fatalf("label = %q, want %q", hit.label, test.wantLabel)
			}
		})
	}
}
