package main

import (
	"encoding/json"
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
	if err := json.NewDecoder(oldFile).Decode(&old); err != nil {
		t.Fatal(err)
	}
	assertOnlyDomain(t, "old file", old.Queries, "old.example.com")
	assertOnlyDomain(t, "saved history", loadHistory(), "new.example.com")
}

// assertOnlyDomain checks that queries holds one entry, for domain.
func assertOnlyDomain(t *testing.T, source string, queries []QueryResult, domain string) {
	t.Helper()
	if len(queries) != 1 || queries[0].Domain != domain {
		t.Errorf("%s = %+v, want only %s", source, queries, domain)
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
