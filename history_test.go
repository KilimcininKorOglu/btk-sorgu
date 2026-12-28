package main

import (
	"encoding/json"
	"io"
	"os"
	"testing"
)

// A save must replace the history file and never truncate it in place, because an
// interrupted write would destroy the saved queries. A handle opened before the save
// shows the difference: it still reads the complete old history.
func TestSaveHistoryReplacesFileAtomically(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := saveHistory([]QueryResult{{Domain: "old.example.com"}}); err != nil {
		t.Fatal(err)
	}
	oldFile, err := os.Open(historyFileName)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := oldFile.Close(); err != nil {
			t.Error(err)
		}
	}()

	if err := saveHistory([]QueryResult{{Domain: "new.example.com"}}); err != nil {
		t.Fatal(err)
	}

	var old HistoryData
	oldData, err := io.ReadAll(oldFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(oldData, &old); err != nil {
		t.Fatal(err)
	}
	if len(old.Queries) != 1 || old.Queries[0].Domain != "old.example.com" {
		t.Errorf("old file content = %+v, want only old.example.com", old.Queries)
	}
	if saved := loadHistory(); len(saved) != 1 || saved[0].Domain != "new.example.com" {
		t.Errorf("saved history = %+v, want only new.example.com", saved)
	}
}

// A finished save leaves no temporary file beside the history file.
func TestSaveHistoryLeavesNoTemporaryFile(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := saveHistory([]QueryResult{{Domain: "example.com"}}); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != historyFileName {
		t.Errorf("directory entries = %v, want only %s", entries, historyFileName)
	}
}
