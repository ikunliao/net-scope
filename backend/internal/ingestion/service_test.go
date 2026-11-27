package ingestion

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func TestMemoryStoreAcceptsDuplicateAndOutOfOrderPhases(t *testing.T) {
	store := NewMemoryStore(10)
	ctx := context.Background()
	completed := validEnvelope(PhaseCompleted)
	result, err := store.Accept(ctx, completed)
	if err != nil || result.CurrentPhase != PhaseCompleted || result.Duplicate {
		t.Fatalf("first result = %#v, error = %v", result, err)
	}
	result, err = store.Accept(ctx, completed)
	if err != nil || !result.Duplicate || result.CurrentPhase != PhaseCompleted {
		t.Fatalf("duplicate result = %#v, error = %v", result, err)
	}
	result, err = store.Accept(ctx, validEnvelope(PhaseCreated))
	if err != nil || result.Duplicate || result.CurrentPhase != PhaseCompleted {
		t.Fatalf("late result = %#v, error = %v", result, err)
	}
}

func TestMemoryStoreRejectsConflictingDuplicateAndTerminal(t *testing.T) {
	store := NewMemoryStore(10)
	ctx := context.Background()
	created := validEnvelope(PhaseCreated)
	_, _ = store.Accept(ctx, created)
	created.Request.Host = "changed.example"
	if _, err := store.Accept(ctx, created); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting duplicate error = %v", err)
	}
	updated := validEnvelope(PhaseUpdated)
	updated.Request.URL = "https://different.example/path"
	if _, err := store.Accept(ctx, updated); !errors.Is(err, ErrConflict) {
		t.Fatalf("immutable identity error = %v", err)
	}
	completed := validEnvelope(PhaseCompleted)
	_, _ = store.Accept(ctx, completed)
	if _, err := store.Accept(ctx, validEnvelope(PhaseError)); !errors.Is(err, ErrConflict) {
		t.Fatalf("terminal conflict error = %v", err)
	}
}

func TestMemoryStoreCapacity(t *testing.T) {
	store := NewMemoryStore(1)
	_, _ = store.Accept(context.Background(), validEnvelope(PhaseCreated))
	second := validEnvelope(PhaseCreated)
	second.ID = "018f5f0e-7b2e-7000-8000-000000000002"
	if _, err := store.Accept(context.Background(), second); !errors.Is(err, ErrCapacity) {
		t.Fatalf("error = %v", err)
	}
}

func TestMemoryStoreConcurrentDuplicate(t *testing.T) {
	store := NewMemoryStore(10)
	envelope := validEnvelope(PhaseCreated)
	var wait sync.WaitGroup
	for range 50 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, _ = store.Accept(context.Background(), envelope)
		}()
	}
	wait.Wait()
	if store.Count() != 1 {
		t.Fatalf("Count() = %d", store.Count())
	}
}
