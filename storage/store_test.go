package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func identity() Identity {
	return Identity{PageURL: "https://clinic.test/page", VendorID: 19, BranchID: 3, DoctorID: 217, TelegramURL: "https://api.telegram.org", ChatID: "1"}
}
func TestStoreLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "state.json")
	store := NewStore(path, identity())
	data, err := store.Load()
	if err != nil || data.Scope == "" || len(data.Notified) != 0 {
		t.Fatalf("missing file: %+v %v", data, err)
	}
	data.Notified["2026-12-08 16:30"] = true
	if err = store.Save(data); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load()
	if err != nil || !loaded.Notified["2026-12-08 16:30"] {
		t.Fatalf("round trip: %+v %v", loaded, err)
	}
	delete(loaded.Notified, "2026-12-08 16:30")
	if err = store.Save(loaded); err != nil {
		t.Fatal(err)
	}
	loaded, err = store.Load()
	if err != nil || len(loaded.Notified) != 0 {
		t.Fatalf("replacement: %+v %v", loaded, err)
	}
	if _, err = os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temp file remains: %v", err)
	}
	loaded.Notified = nil
	if err = store.Save(loaded); err != nil {
		t.Fatal(err)
	}
	loaded, err = store.Load()
	if err != nil || loaded.Notified == nil {
		t.Fatalf("null map: %+v %v", loaded, err)
	}
}

func TestStoreRejectsWrongIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	store := NewStore(path, identity())
	data, _ := store.Load()
	if err := store.Save(data); err != nil {
		t.Fatal(err)
	}
	cases := []Identity{identity(), identity(), identity(), identity(), identity(), identity()}
	cases[0].PageURL += "other"
	cases[1].VendorID++
	cases[2].BranchID++
	cases[3].DoctorID++
	cases[4].TelegramURL += "other"
	cases[5].ChatID = "2"
	for _, id := range cases {
		if _, err := NewStore(path, id).Load(); err == nil {
			t.Fatalf("accepted wrong identity: %+v", id)
		}
	}
}

func TestStoreLoadErrors(t *testing.T) {
	for _, body := range []string{"", "broken", "{}", "null"} {
		t.Run(body, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state.json")
			if err := os.WriteFile(path, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := NewStore(path, identity()).Load(); err == nil {
				t.Fatalf("accepted corrupt data: %q", body)
			}
		})
	}
	if _, err := NewStore(t.TempDir(), identity()).Load(); err == nil {
		t.Fatal("read directory succeeded")
	}
}

func TestStoreSaveErrors(t *testing.T) {
	t.Run("parent is file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "parent")
		if err := os.WriteFile(path, []byte("file"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := NewStore(filepath.Join(path, "state.json"), identity()).Save(Data{}); err == nil {
			t.Fatal("expected mkdir error")
		}
	})
	t.Run("temp path is directory", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "state.json")
		if err := os.Mkdir(path+".tmp", 0700); err != nil {
			t.Fatal(err)
		}
		if err := NewStore(path, identity()).Save(Data{}); err == nil {
			t.Fatal("expected write error")
		}
	})
	t.Run("target is directory", func(t *testing.T) {
		if err := NewStore(t.TempDir(), identity()).Save(Data{}); err == nil {
			t.Fatal("expected rename error")
		}
	})
}
