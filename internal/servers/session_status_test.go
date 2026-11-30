package servers

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestSharedBudgetKeepsActivityScopedToFolder(t *testing.T) {
	budget, err := NewTransferBudget(1, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	engines := make([]*Engine, 2)
	for i := range engines {
		root := t.TempDir()
		engines[i], err = NewEngine(filepath.Join(root, "folder"), filepath.Join(root, "state"), WithTransferBudget(budget))
		if err != nil {
			t.Fatal(err)
		}
		defer engines[i].Close()
	}
	for _, upload := range []bool{true, false} {
		release, err := engines[0].acquireTransfer(context.Background(), upload)
		if err != nil {
			t.Fatal(err)
		}
		first, second := engines[0].Status(nil, true), engines[1].Status(nil, true)
		if first.ActiveUploads+first.ActiveDownloads != 1 || second.ActiveUploads+second.ActiveDownloads != 0 {
			t.Fatal("cross-job activity leak", first, second)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
		if free, err := engines[1].acquireTransfer(ctx, upload); err == nil {
			free()
			t.Fatal("exceeded host-wide limit")
		}
		cancel()
		release()
		free, err := engines[1].acquireTransfer(context.Background(), upload)
		if err != nil {
			t.Fatal(err)
		}
		free()
		for _, engine := range engines {
			got := engine.Status(nil, true)
			if got.ActiveUploads+got.ActiveDownloads != 0 {
				t.Fatal("activity not released", got)
			}
		}
	}
}
