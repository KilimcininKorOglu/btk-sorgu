package main

import "testing"

// The table shows a court name that fits its column in full. A cut in the middle of a
// Turkish letter prints a broken character.
func TestTableShowsFullCourtName(t *testing.T) {
	m := newTestModel(t)
	m.results = []QueryResult{{Domain: "blocked.example.com", Status: true, EngelliMi: true, Mahkeme: "Ankara 1. Sulh Ceza Hakimliği"}}
	m.updateTable()
	assertContains(t, "view", m.View(), "Ankara 1. Sulh Ceza Hakimliği")
}
