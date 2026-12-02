package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func NewStore(path string, identity Identity) *Store {
	return &Store{path: path, scope: fmt.Sprintf("%s|%d|%d|%d|%s|%s", identity.PageURL, identity.VendorID, identity.BranchID, identity.DoctorID, identity.TelegramURL, identity.ChatID)}
}

// Load читает состояние и проверяет соответствие врачу и получателю.
func (s *Store) Load() (Data, error) {
	var data Data
	content, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return Data{Scope: s.scope, Notified: map[string]bool{}}, nil
	}
	if err != nil {
		return Data{}, err
	}
	if err = json.Unmarshal(content, &data); err != nil {
		return Data{}, err
	}
	if data.Scope != s.scope {
		return Data{}, fmt.Errorf("state belongs to another doctor or Telegram recipient; use another STATE_PATH")
	}
	if data.Notified == nil {
		data.Notified = map[string]bool{}
	}
	return data, nil
}

// Save атомарно заменяет файл состояния через временный файл.
func (s *Store) Save(data Data) error {
	content, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return err
	}
	if err = os.WriteFile(s.path+".tmp", content, 0600); err != nil {
		return err
	}
	return os.Rename(s.path+".tmp", s.path)
}
