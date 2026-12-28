package main

import (
	"errors"
	"fmt"
	"os"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

var (
	keyQ     = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}
	keyTab   = tea.KeyMsg{Type: tea.KeyTab}
	keyDown  = tea.KeyMsg{Type: tea.KeyDown}
	keyEnter = tea.KeyMsg{Type: tea.KeyEnter}
	keyEsc   = tea.KeyMsg{Type: tea.KeyEsc}
	keyCtrlC = tea.KeyMsg{Type: tea.KeyCtrlC}
	keyCtrlD = tea.KeyMsg{Type: tea.KeyCtrlD}
)

// newTestModel returns a model whose saved history holds the given domains.
func newTestModel(t *testing.T, domains ...string) tuiModel {
	t.Helper()
	t.Chdir(t.TempDir())
	history := []QueryResult{}
	for _, domain := range domains {
		history = append(history, QueryResult{Domain: domain, Status: true})
	}
	if err := saveHistory(history); err != nil {
		t.Fatal(err)
	}
	return newTUIModel("test-key")
}

// send passes the messages to the model and returns the command of the last one.
func send(t *testing.T, m tuiModel, messages ...tea.Msg) (tuiModel, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, message := range messages {
		var next tea.Model
		next, cmd = m.Update(message)
		model, ok := next.(tuiModel)
		if !ok {
			t.Fatalf("model type = %T, want tuiModel", next)
		}
		m = model
	}
	return m, cmd
}

func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func assertState(t *testing.T, m tuiModel, want tuiState) {
	t.Helper()
	if m.state != want {
		t.Errorf("state = %d, want %d", m.state, want)
	}
}

// README: Q quits on the history and result screens, Ctrl+C on every screen. On the
// input screen Q is a letter of the domain.
func TestQuitKeys(t *testing.T) {
	cases := []struct {
		name  string
		state tuiState
		key   tea.KeyMsg
		want  bool
	}{
		{"q input", stateInput, keyQ, false},
		{"q querying", stateQuerying, keyQ, false},
		{"q result", stateResult, keyQ, true},
		{"q history", stateHistory, keyQ, true},
		{"ctrl+c input", stateInput, keyCtrlC, true},
		{"ctrl+c result", stateResult, keyCtrlC, true},
		{"ctrl+c history", stateHistory, keyCtrlC, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := newTestModel(t, "old.example.com")
			m.state = c.state
			if _, cmd := send(t, m, c.key); quits(cmd) != c.want {
				t.Errorf("quits = %v, want %v", !c.want, c.want)
			}
		})
	}
}

func TestCtrlCQuitsDuringQuery(t *testing.T) {
	m := newTestModel(t)
	m.state = stateQuerying
	if _, cmd := send(t, m, keyCtrlC); !quits(cmd) {
		t.Error("Ctrl+C does not quit during a query")
	}
}

func TestTypedTextReachesInput(t *testing.T) {
	m, _ := send(t, newTestModel(t), keyQ)
	if m.textInput.Value() != "q" {
		t.Errorf("input = %q, want q", m.textInput.Value())
	}
}

func TestTabSwitchesBetweenInputAndHistory(t *testing.T) {
	m, _ := send(t, newTestModel(t, "old.example.com"), keyTab)
	assertState(t, m, stateHistory)
	m, _ = send(t, m, keyTab)
	assertState(t, m, stateInput)
	if !m.textInput.Focused() {
		t.Error("input has no focus after Tab")
	}

	empty, _ := send(t, newTestModel(t), keyTab)
	assertState(t, empty, stateInput)
}

func TestEnterStartsQueryOnlyForValidDomain(t *testing.T) {
	m := newTestModel(t)
	m.textInput.SetValue(" new.example.com ")
	m, cmd := send(t, m, keyEnter)
	assertState(t, m, stateQuerying)
	if m.queryDomain != "new.example.com" || cmd == nil {
		t.Errorf("domain = %q, command set = %v, want a query for new.example.com", m.queryDomain, cmd != nil)
	}

	m = newTestModel(t)
	m.textInput.SetValue("bad_domain")
	m, _ = send(t, m, keyEnter)
	assertState(t, m, stateInput)
	assertError(t, m.err, "bad_domain")
	assertContains(t, "view", m.View(), "bad_domain")
}

// Enter on a history row queries that domain again and replaces that row.
func TestHistoryRefreshReplacesSelectedRow(t *testing.T) {
	m := newTestModel(t, "first.example.com", "second.example.com")
	m, _ = send(t, m, keyTab, keyEnter)
	assertState(t, m, stateQuerying)
	assertContains(t, "view", m.View(), "first.example.com")

	blocked := QueryResult{
		Domain: "first.example.com", Status: true, EngelliMi: true,
		KararTarihi: "09/10/2024", DosyaNumarasi: "2024/12907", Mahkeme: "Test Mahkemesi",
	}
	m, _ = send(t, m, queryResultMsg{result: blocked})

	assertState(t, m, stateResult)
	assertContains(t, "view", m.View(), "ENGELLİ", "09/10/2024", "2024/12907", "Test Mahkemesi", "second.example.com")
	saved := loadHistory()
	if len(saved) != 2 || saved[0] != blocked || saved[1].Domain != "second.example.com" {
		t.Errorf("saved history = %+v, want the first row replaced", saved)
	}
}

func TestNewResultIsAppendedAndSaved(t *testing.T) {
	m := newTestModel(t, "old.example.com")
	m.textInput.SetValue("new.example.com")
	m, _ = send(t, m, keyEnter, queryResultMsg{result: QueryResult{Domain: "new.example.com", Status: true}})

	assertContains(t, "view", m.View(), "Domain: new.example.com", "ERİŞİLEBİLİR")
	saved := loadHistory()
	if len(saved) != 2 || saved[1].Domain != "new.example.com" {
		t.Errorf("saved history = %+v, want new.example.com last", saved)
	}

	m, _ = send(t, m, keyEnter)
	assertState(t, m, stateInput)
	if m.textInput.Value() != "" {
		t.Errorf("input = %q, want it empty for the next query", m.textInput.Value())
	}
}

// A failed query shows its error, leaves the history unchanged, and Esc clears it.
func TestQueryErrorIsShownAndCleared(t *testing.T) {
	m := newTestModel(t, "old.example.com")
	m, _ = send(t, m, keyTab, keyEnter, queryErrorMsg{err: errors.New("test failure")})
	assertState(t, m, stateResult)
	assertContains(t, "view", m.View(), "test failure")
	if saved := loadHistory(); len(saved) != 1 || saved[0].Domain != "old.example.com" {
		t.Errorf("saved history = %+v, want it unchanged", saved)
	}

	m, _ = send(t, m, keyEsc)
	assertState(t, m, stateInput)
	assertError(t, m.err, "")
}

// The answer of a successful query stays visible when the history cannot be saved.
func TestResultIsShownWhenSaveFails(t *testing.T) {
	m := newTestModel(t)
	if err := os.Chmod(".", 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(".", 0o755); err != nil {
			t.Error(err)
		}
	})
	m, _ = send(t, m, queryResultMsg{result: QueryResult{Domain: "new.example.com", Status: true}})
	assertContains(t, "view", m.View(), "Domain: new.example.com", "Geçmiş kaydedilemedi", "permission denied")
}

// An error of an earlier input must not hide the result of the next query.
func TestNewQueryClearsOldError(t *testing.T) {
	m := newTestModel(t)
	m.textInput.SetValue("bad_domain")
	m, _ = send(t, m, keyEnter)
	m.textInput.SetValue("new.example.com")
	m, _ = send(t, m, keyEnter, queryResultMsg{result: QueryResult{Domain: "new.example.com", Status: true}})
	assertContains(t, "view", m.View(), "Domain: new.example.com")
}

func TestEscLeavesHistory(t *testing.T) {
	m, _ := send(t, newTestModel(t, "old.example.com"), keyTab, keyEsc)
	assertState(t, m, stateInput)
}

// assertFirstRowWorks checks that the history shows domain and that Enter queries it.
func assertFirstRowWorks(t *testing.T, m tuiModel, domain string) {
	t.Helper()
	m, _ = send(t, m, keyEsc, keyTab)
	assertContains(t, "view", m.View(), domain)
	m, _ = send(t, m, keyEnter)
	assertState(t, m, stateQuerying)
	if m.queryDomain != domain {
		t.Errorf("queried domain = %q, want %q", m.queryDomain, domain)
	}
}

// The table keeps its cursor when its rows disappear. New rows must still be usable.
func TestHistoryWorksAfterClear(t *testing.T) {
	domains := []string{}
	for i := range 12 {
		domains = append(domains, fmt.Sprintf("old%d.example.com", i))
	}
	m, _ := send(t, newTestModel(t, domains...), keyTab)
	for range domains {
		m, _ = send(t, m, keyDown)
	}
	m, _ = send(t, m, keyCtrlD, queryResultMsg{result: QueryResult{Domain: "new.example.com", Status: true}})
	assertFirstRowWorks(t, m, "new.example.com")
}

// An arrow key on the error screen reaches the empty table.
func TestHistoryWorksAfterArrowKeyInEmptyTable(t *testing.T) {
	m, _ := send(t, newTestModel(t), queryErrorMsg{err: errors.New("test failure")}, keyDown, keyEnter,
		queryResultMsg{result: QueryResult{Domain: "new.example.com", Status: true}})
	assertFirstRowWorks(t, m, "new.example.com")
}

func TestInputAcceptsTextAfterClearingHistory(t *testing.T) {
	m, _ := send(t, newTestModel(t, "old.example.com"), keyTab, keyCtrlD, keyQ)
	if m.textInput.Value() != "q" {
		t.Errorf("input = %q, want q", m.textInput.Value())
	}
}

func TestCtrlDClearsHistory(t *testing.T) {
	m, _ := send(t, newTestModel(t, "old.example.com"), keyTab, keyCtrlD)
	assertState(t, m, stateInput)
	if len(m.results) != 0 || len(loadHistory()) != 0 {
		t.Errorf("results = %+v, saved = %+v, want both empty", m.results, loadHistory())
	}

	m = newTestModel(t, "old.example.com")
	m.state = stateQuerying
	if _, _ = send(t, m, keyCtrlD); len(loadHistory()) != 1 {
		t.Error("Ctrl+D cleared the history during a query")
	}
}
