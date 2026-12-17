package retention

import (
	"errors"
	"testing"
)

func TestDrainRunsUntilShortBatch(t *testing.T) {
	batches := []int64{retentionBatch, retentionBatch, 7}
	calls := 0
	total, err := drain(func() (int64, error) {
		rows := batches[calls]
		calls++
		return rows, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if total != 2*retentionBatch+7 || calls != 3 {
		t.Fatalf("total = %d after %d calls", total, calls)
	}
}

func TestDrainStopsOnErrorAndKeepsCount(t *testing.T) {
	boom := errors.New("statement timeout")
	calls := 0
	total, err := drain(func() (int64, error) {
		calls++
		if calls == 2 {
			return 0, boom
		}
		return retentionBatch, nil
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the batch error", err)
	}
	if total != retentionBatch {
		t.Fatalf("total = %d, want the rows already removed", total)
	}
}
