package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

type DesiredState struct {
	EnabledMACs map[string]bool `json:"enabledMacs"`
}

type Store struct {
	path string
	mu   sync.Mutex
}

func NewStore(path string) *Store { return &Store{path: path} }

func (s *Store) Load() (DesiredState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return DesiredState{EnabledMACs: make(map[string]bool)}, nil
	}
	if err != nil {
		return DesiredState{}, err
	}
	var result DesiredState
	if err := json.Unmarshal(data, &result); err != nil {
		return DesiredState{}, fmt.Errorf("decode desired state: %w", err)
	}
	if result.EnabledMACs == nil {
		result.EnabledMACs = make(map[string]bool)
	}
	return result, nil
}

func (s *Store) Save(value DesiredState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	temporary := s.path + ".tmp"
	if err := os.WriteFile(temporary, append(data, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Rename(temporary, s.path); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	return nil
}
