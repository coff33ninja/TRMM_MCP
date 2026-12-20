package filelock

import (
	"path/filepath"
	"testing"
	"time"
)

func TestAcquireSerializesTransactionsForSameTarget(t *testing.T) {
	target := filepath.Join(t.TempDir(), "client-config.json")
	releaseFirst, err := Acquire(target)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = releaseFirst() }()

	acquired := make(chan func() error, 1)
	failed := make(chan error, 1)
	go func() {
		release, err := Acquire(target)
		if err != nil {
			failed <- err
			return
		}
		acquired <- release
	}()

	select {
	case err := <-failed:
		t.Fatalf("second transaction failed to wait for lock: %v", err)
	case <-acquired:
		t.Fatal("second transaction acquired the lock while the first held it")
	case <-time.After(100 * time.Millisecond):
	}

	if err := releaseFirst(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-failed:
		t.Fatalf("second transaction failed after release: %v", err)
	case release := <-acquired:
		if err := release(); err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("second transaction did not acquire lock after release")
	}
}
