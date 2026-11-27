package ingestion

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
)

var (
	ErrConflict = errors.New("Flow phase conflicts with previously accepted data")
	ErrCapacity = errors.New("in-memory ingestion capacity reached")
)

type Result struct {
	Duplicate    bool  `json:"duplicate"`
	CurrentPhase Phase `json:"current_phase"`
}

type flowRecord struct {
	connectionID string
	clientIP     string
	method       string
	requestURL   string
	currentPhase Phase
	phaseDigests map[Phase][sha256.Size]byte
}

type MemoryStore struct {
	mu       sync.Mutex
	maxFlows int
	flows    map[string]*flowRecord
}

type Acceptor interface {
	Accept(context.Context, Envelope) (Result, error)
}

type Service struct {
	maxBodyBytes int64
	store        Acceptor
}

func NewService(maxBodyBytes int64, store Acceptor) *Service {
	return &Service{maxBodyBytes: maxBodyBytes, store: store}
}

func (service *Service) Accept(ctx context.Context, envelope Envelope) (Result, error) {
	if err := Validate(envelope, service.maxBodyBytes); err != nil {
		return Result{}, err
	}
	return service.store.Accept(ctx, envelope)
}

func NewMemoryStore(maxFlows int) *MemoryStore {
	return &MemoryStore{maxFlows: maxFlows, flows: make(map[string]*flowRecord)}
}

func (store *MemoryStore) Accept(_ context.Context, envelope Envelope) (Result, error) {
	canonical, err := json.Marshal(envelope)
	if err != nil {
		return Result{}, fmt.Errorf("canonicalize Flow envelope: %w", err)
	}
	digest := sha256.Sum256(canonical)

	store.mu.Lock()
	defer store.mu.Unlock()

	record, exists := store.flows[envelope.ID]
	if !exists {
		if len(store.flows) >= store.maxFlows {
			return Result{}, ErrCapacity
		}
		record = &flowRecord{
			connectionID: envelope.ConnectionID,
			clientIP:     envelope.ClientIP,
			method:       envelope.Request.Method,
			requestURL:   envelope.Request.URL,
			currentPhase: envelope.Phase,
			phaseDigests: make(map[Phase][sha256.Size]byte),
		}
		store.flows[envelope.ID] = record
	} else if record.connectionID != envelope.ConnectionID || record.clientIP != envelope.ClientIP || record.method != envelope.Request.Method || record.requestURL != envelope.Request.URL {
		return Result{}, fmt.Errorf("%w: immutable Flow identity changed", ErrConflict)
	}

	if previous, exists := record.phaseDigests[envelope.Phase]; exists {
		if previous == digest {
			return Result{Duplicate: true, CurrentPhase: record.currentPhase}, nil
		}
		return Result{}, fmt.Errorf("%w: phase %s was already accepted with different content", ErrConflict, envelope.Phase)
	}
	if isTerminal(record.currentPhase) && isTerminal(envelope.Phase) && record.currentPhase != envelope.Phase {
		return Result{}, fmt.Errorf("%w: terminal phase is already %s", ErrConflict, record.currentPhase)
	}

	record.phaseDigests[envelope.Phase] = digest
	if phaseRank(envelope.Phase) > phaseRank(record.currentPhase) {
		record.currentPhase = envelope.Phase
	}
	return Result{CurrentPhase: record.currentPhase}, nil
}

func (store *MemoryStore) Count() int {
	store.mu.Lock()
	defer store.mu.Unlock()
	return len(store.flows)
}

func phaseRank(phase Phase) int {
	switch phase {
	case PhaseCreated:
		return 1
	case PhaseUpdated:
		return 2
	case PhaseCompleted, PhaseError:
		return 3
	default:
		return 0
	}
}

func isTerminal(phase Phase) bool {
	return phase == PhaseCompleted || phase == PhaseError
}
