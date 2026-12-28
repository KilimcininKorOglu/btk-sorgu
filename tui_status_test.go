package main

import (
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// The status column must stay readable on a color terminal, where the table counts
// color codes as part of the cell width.
func TestTableShowsFullStatusOnColorTerminal(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })

	m := newTestModel(t)
	m.results = []QueryResult{
		{Domain: "blocked.example.com", Status: true, EngelliMi: true},
		{Domain: "open.example.com", Status: true},
		{Domain: "failed.example.com"},
	}
	m.updateTable()
	assertContains(t, "view", m.View(), "🚫 Engelli", "✅ Erişilebilir", "❌ Hata")
}
