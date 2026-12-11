package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// EpochFile is the durable representation of per-user session revocation
// epochs. It is small and rewritten atomically on every revocation.
const epochsFile = "session-epochs.json"

type epochFile struct {
	Version int               `json:"version"`
	Epochs  map[string]uint64 `json:"epochs"`
}

// epochIO serialises writes of the epoch file independently of the main store
// mutex so a revocation never blocks (or is blocked by) unrelated disk I/O.
var epochIO sync.Mutex

// PutEpochs atomically persists the whole epoch map: temp file -> Sync -> Rename
// -> directory Sync, so a sudden kill cannot leave a partially written file.
func (s *FileStore) PutEpochs(epochs map[string]uint64) error {
	if epochs == nil {
		epochs = make(map[string]uint64)
	}
	payload, err := json.Marshal(epochFile{Version: 1, Epochs: epochs})
	if err != nil {
		return err
	}
	epochIO.Lock()
	defer epochIO.Unlock()
	return writeFileAtomic(filepath.Join(s.dir, epochsFile), payload, 0o600)
}

// GetEpochs loads the persisted epoch map. A missing file is a legitimate
// empty map (no revocation ever persisted). A corrupt or future-version
// file is an error (MINIPRO-7): silently resetting epochs to zero could
// resurrect sessions a later bump brings back into agreement. Callers that
// cannot tolerate the error already fail closed for missing stores
// (SessionManager.loadEpochs keeps epoch zero and rejects stale epochs).
func (s *FileStore) GetEpochs() (map[string]uint64, error) {
	epochIO.Lock()
	defer epochIO.Unlock()
	data, err := os.ReadFile(filepath.Join(s.dir, epochsFile))
	if os.IsNotExist(err) {
		return make(map[string]uint64), nil
	}
	if err != nil {
		return nil, err
	}
	var stored epochFile
	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, fmt.Errorf("decode %s: %w", epochsFile, err)
	}
	if stored.Version < 0 || stored.Version > 1 {
		return nil, fmt.Errorf("unsupported %s version %d", epochsFile, stored.Version)
	}
	if stored.Epochs == nil {
		stored.Epochs = make(map[string]uint64)
	}
	return stored.Epochs, nil
}
