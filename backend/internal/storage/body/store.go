package body

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var safeFlowID = regexp.MustCompile(`^[0-9a-f-]{36}$`)

type Store struct {
	root string
}

type StagedBody struct {
	StorageKey string
	TempPath   string
	FinalPath  string
}

type QuarantinedFlow struct {
	OriginalPath string
	TrashPath    string
}

func New(root string) (*Store, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve Body root: %w", err)
	}
	if err := os.MkdirAll(absolute, 0o750); err != nil {
		return nil, fmt.Errorf("create Body root: %w", err)
	}
	return &Store{root: absolute}, nil
}

func (store *Store) StageBase64(flowID, direction, content string, startedAt time.Time) (StagedBody, error) {
	if !safeFlowID.MatchString(flowID) {
		return StagedBody{}, errors.New("invalid Flow ID for Body storage")
	}
	if direction != "request" && direction != "response" {
		return StagedBody{}, errors.New("invalid Body direction")
	}
	decoded, err := base64.StdEncoding.DecodeString(content)
	if err != nil {
		return StagedBody{}, fmt.Errorf("decode Body: %w", err)
	}
	if startedAt.IsZero() {
		startedAt = time.Now().UTC()
	}
	storageKey := filepath.ToSlash(filepath.Join(
		startedAt.UTC().Format("2006"),
		startedAt.UTC().Format("01"),
		startedAt.UTC().Format("02"),
		flowID,
		direction+".body",
	))
	finalPath, err := store.resolve(storageKey)
	if err != nil {
		return StagedBody{}, err
	}
	if err := os.MkdirAll(filepath.Dir(finalPath), 0o750); err != nil {
		return StagedBody{}, fmt.Errorf("create Body directory: %w", err)
	}
	tempFile, err := os.CreateTemp(filepath.Dir(finalPath), ".body-*.tmp")
	if err != nil {
		return StagedBody{}, fmt.Errorf("create temporary Body: %w", err)
	}
	tempPath := tempFile.Name()
	cleanup := func() { _ = os.Remove(tempPath) }
	if err := tempFile.Chmod(0o640); err != nil {
		tempFile.Close()
		cleanup()
		return StagedBody{}, fmt.Errorf("set temporary Body permissions: %w", err)
	}
	if _, err := tempFile.Write(decoded); err != nil {
		tempFile.Close()
		cleanup()
		return StagedBody{}, fmt.Errorf("write temporary Body: %w", err)
	}
	if err := tempFile.Sync(); err != nil {
		tempFile.Close()
		cleanup()
		return StagedBody{}, fmt.Errorf("sync temporary Body: %w", err)
	}
	if err := tempFile.Close(); err != nil {
		cleanup()
		return StagedBody{}, fmt.Errorf("close temporary Body: %w", err)
	}
	return StagedBody{StorageKey: storageKey, TempPath: tempPath, FinalPath: finalPath}, nil
}

func (store *Store) Commit(staged StagedBody) error {
	if err := os.Remove(staged.FinalPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("replace previous Body file: %w", err)
	}
	if err := os.Rename(staged.TempPath, staged.FinalPath); err != nil {
		return fmt.Errorf("commit Body file: %w", err)
	}
	return nil
}

func (store *Store) Abort(staged StagedBody) {
	_ = os.Remove(staged.TempPath)
}

func (store *Store) RemoveCommitted(staged StagedBody) {
	_ = os.Remove(staged.FinalPath)
}

func (store *Store) Read(storageKey string) ([]byte, error) {
	path, err := store.resolve(storageKey)
	if err != nil {
		return nil, err
	}
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, os.ErrNotExist
	}
	if err != nil {
		return nil, fmt.Errorf("read Body file: %w", err)
	}
	return content, nil
}

func (store *Store) QuarantineFlow(storageKey string) (QuarantinedFlow, error) {
	path, err := store.resolve(storageKey)
	if err != nil {
		return QuarantinedFlow{}, err
	}
	flowDirectory := filepath.Dir(path)
	if _, err := os.Stat(flowDirectory); errors.Is(err, os.ErrNotExist) {
		return QuarantinedFlow{}, nil
	} else if err != nil {
		return QuarantinedFlow{}, fmt.Errorf("inspect Flow Body directory: %w", err)
	}
	trashRoot := filepath.Join(store.root, ".trash")
	if err := os.MkdirAll(trashRoot, 0o750); err != nil {
		return QuarantinedFlow{}, fmt.Errorf("create Body trash directory: %w", err)
	}
	trashPath := filepath.Join(trashRoot, filepath.Base(flowDirectory)+"-"+fmt.Sprint(time.Now().UnixNano()))
	if err := os.Rename(flowDirectory, trashPath); err != nil {
		return QuarantinedFlow{}, fmt.Errorf("quarantine Flow Body directory: %w", err)
	}
	return QuarantinedFlow{OriginalPath: flowDirectory, TrashPath: trashPath}, nil
}

func (store *Store) RestoreFlow(quarantine QuarantinedFlow) error {
	if quarantine.TrashPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(quarantine.OriginalPath), 0o750); err != nil {
		return err
	}
	return os.Rename(quarantine.TrashPath, quarantine.OriginalPath)
}

func (store *Store) PurgeFlow(quarantine QuarantinedFlow) error {
	if quarantine.TrashPath == "" {
		return nil
	}
	return os.RemoveAll(quarantine.TrashPath)
}

func (store *Store) resolve(storageKey string) (string, error) {
	if storageKey == "" || filepath.IsAbs(storageKey) {
		return "", errors.New("invalid Body storage key")
	}
	candidate := filepath.Clean(filepath.Join(store.root, filepath.FromSlash(storageKey)))
	relative, err := filepath.Rel(store.root, candidate)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errors.New("Body storage key escapes its root")
	}
	return candidate, nil
}
