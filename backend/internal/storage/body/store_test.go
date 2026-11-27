package body

import (
	"encoding/base64"
	"errors"
	"os"
	"testing"
	"time"
)

func TestStoreStagesCommitsReadsAndDeletesFlow(t *testing.T) {
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	content := base64.StdEncoding.EncodeToString([]byte("hello"))
	staged, err := store.StageBase64("018f5f0e-7b2e-7000-8000-000000000001", "request", content, time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Commit(staged); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Read(staged.StorageKey)
	if err != nil || string(loaded) != "hello" {
		t.Fatalf("Read() = %q, %v", loaded, err)
	}

	quarantine, err := store.QuarantineFlow(staged.StorageKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Read(staged.StorageKey); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Read after quarantine error = %v", err)
	}
	if err := store.RestoreFlow(quarantine); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Read(staged.StorageKey); err != nil {
		t.Fatal(err)
	}
	quarantine, err = store.QuarantineFlow(staged.StorageKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PurgeFlow(quarantine); err != nil {
		t.Fatal(err)
	}
}

func TestStoreRejectsUnsafeIdentifiersAndKeys(t *testing.T) {
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	content := base64.StdEncoding.EncodeToString([]byte("test"))
	if _, err := store.StageBase64("../../escape", "request", content, time.Now()); err == nil {
		t.Fatal("unsafe Flow ID accepted")
	}
	if _, err := store.StageBase64("018f5f0e-7b2e-7000-8000-000000000001", "other", content, time.Now()); err == nil {
		t.Fatal("unsafe direction accepted")
	}
	if _, err := store.Read("../../escape"); err == nil {
		t.Fatal("unsafe key accepted")
	}
}
