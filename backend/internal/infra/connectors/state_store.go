package connectors

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/connector"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/nativefs"
)

// FileStateStore persists administrator connector toggles and binary overrides on local disk.
type FileStateStore struct {
	mu    sync.RWMutex
	path  string
	items map[string]connector.ConfigState
}

func NewFileStateStore(dataDir string) *FileStateStore {
	abs, err := filepath.Abs(dataDir)
	if err != nil || abs == "" {
		abs = filepath.Join(".", "data")
	}
	dir := filepath.Join(abs, "connectors")
	_ = nativefs.EnsurePrivateDirectory(dir)
	store := &FileStateStore{
		path:  filepath.Join(dir, "registry_state.json"),
		items: map[string]connector.ConfigState{},
	}
	store.load()
	return store
}

func (s *FileStateStore) load() {
	raw, err := os.ReadFile(s.path)
	if err != nil || len(raw) == 0 {
		return
	}
	var loaded map[string]connector.ConfigState
	if json.Unmarshal(raw, &loaded) == nil && loaded != nil {
		s.items = loaded
	}
}

func (s *FileStateStore) Get(code string) (connector.ConfigState, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st, ok := s.items[code]
	return st, ok
}

func (s *FileStateStore) Upsert(state connector.ConfigState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.items == nil {
		s.items = map[string]connector.ConfigState{}
	}
	s.items[state.Code] = state
	dir := filepath.Dir(s.path)
	if err := nativefs.EnsurePrivateDirectory(dir); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s.items, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
