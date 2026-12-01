package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Recent is a game this player joined with a kept invite, remembered
// so they can join it again without finding the code.
type Recent struct {
	// Code is the invite code. It's a secret, like the file it's in.
	Code     string    `json:"code"`
	Addr     string    `json:"addr"` // the host's address: what makes two codes the same game
	HostName string    `json:"hostName,omitempty"`
	GameID   string    `json:"gameId,omitempty"`
	GameName string    `json:"gameName"`
	Last     time.Time `json:"last"`
}

// MaxRecent is how many games are remembered.
const MaxRecent = 8

func recentPath() string { return filepath.Join(Dir(), "recent.json") }

// LoadRecent returns the remembered games, most recent first.
func LoadRecent() []Recent {
	mu.Lock()
	defer mu.Unlock()
	return loadRecentLocked()
}

func loadRecentLocked() []Recent {
	data, err := os.ReadFile(recentPath())
	if err != nil {
		return nil
	}
	var list []Recent
	if json.Unmarshal(data, &list) != nil {
		return nil
	}
	return list
}

// AddRecent remembers a game, replacing an older entry for the same
// host address (a re-sent code, or a host who changed their name).
func AddRecent(r Recent) error {
	mu.Lock()
	defer mu.Unlock()
	list := []Recent{r}
	for _, old := range loadRecentLocked() {
		if old.Addr != r.Addr && len(list) < MaxRecent {
			list = append(list, old)
		}
	}
	return saveRecentLocked(list)
}

// ForgetRecent drops the remembered game with this host address.
func ForgetRecent(addr string) error {
	mu.Lock()
	defer mu.Unlock()
	old := loadRecentLocked()
	list := make([]Recent, 0, len(old))
	for _, r := range old {
		if r.Addr != addr {
			list = append(list, r)
		}
	}
	if len(list) == len(old) {
		return nil
	}
	return saveRecentLocked(list)
}

func saveRecentLocked(list []Recent) error {
	if len(list) == 0 {
		err := os.Remove(recentPath())
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(recentPath(), data, 0o600)
}
