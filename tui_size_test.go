package main

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// A view higher than the window loses its top lines. The result box stays complete, and
// the table gets the rows that are left.
func TestResultFitsWindowHeight(t *testing.T) {
	blocked := QueryResult{
		Domain: "blocked.example.com", Status: true, EngelliMi: true,
		KararTarihi: "09/10/2024", DosyaNumarasi: "2024/12907", Mahkeme: "Test Mahkemesi",
	}
	cases := []struct {
		height    int
		wantTable bool
	}{{18, false}, {20, false}, {24, true}, {40, true}}
	for _, c := range cases {
		m := newTestModel(t, "old.example.com")
		m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: c.height}, queryResultMsg{result: blocked})
		view := m.View()
		if height := lipgloss.Height(view); height > c.height {
			t.Errorf("view height = %d, want at most %d", height, c.height)
		}
		assertContains(t, "view", view, "Domain: blocked.example.com", "Test Mahkemesi")
		if got := strings.Contains(view, "Tüm Sorgular"); got != c.wantTable {
			t.Errorf("height %d: table shown = %v, want %v", c.height, got, c.wantTable)
		}
	}
}

// The terminal cuts a line that is wider than the window, so a long error must wrap.
func TestLongErrorFitsWindow(t *testing.T) {
	failure := errors.New(`session başlatılamadı: Get "https://internet.siberguvenlik.gov.tr/sitesorgu/": ` +
		`proxyconnect tcp: dial tcp 127.0.0.1:9: connect: connection refused`)
	m := newTestModel(t)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24}, queryErrorMsg{err: failure})
	view := m.View()
	assertContains(t, "view", plainText(view), "connect: connection refused")
	if width := lipgloss.Width(view); width > 80 {
		t.Errorf("view width = %d, want at most 80", width)
	}
}
