package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

// loadHistory returns the saved queries of a file that must be readable.
func loadHistory() []QueryResult {
	queries, err := readHistory()
	if err != nil {
		panic(err)
	}
	return queries
}

// assertOnlyDomain checks that queries holds one entry, for domain.
func assertOnlyDomain(t *testing.T, source string, queries []QueryResult, domain string) {
	t.Helper()
	if len(queries) != 1 || queries[0].Domain != domain {
		t.Errorf("%s = %+v, want only %s", source, queries, domain)
	}
}

// A history file that cannot be read is moved aside and never overwritten, because its
// entries may still be repaired. The TUI shows the problem.
func TestUnreadableHistoryIsKept(t *testing.T) {
	t.Chdir(t.TempDir())
	damaged := `{"queries":[{"domain":"old.example.com"}`
	if err := os.WriteFile(historyFileName, []byte(damaged), 0o600); err != nil {
		t.Fatal(err)
	}
	m := newTUIModel("test-key")
	assertContains(t, "view", m.View(), "geçmiş okunamadı")

	send(t, m, queryResultMsg{result: QueryResult{Domain: "new.example.com", Status: true}})

	assertOnlyDomain(t, "saved history", loadHistory(), "new.example.com")
	copies, err := filepath.Glob(historyFileName + ".*")
	if err != nil {
		t.Fatal(err)
	}
	if len(copies) != 1 {
		t.Fatalf("copies = %v, want one", copies)
	}
	kept, err := os.ReadFile(copies[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(kept) != damaged {
		t.Errorf("kept file = %q, want %q", kept, damaged)
	}
}

// savedDomains returns the domains of the saved queries in alphabetical order.
func savedDomains() string {
	var domains []string
	for _, query := range loadHistory() {
		domains = append(domains, query.Domain)
	}
	slices.Sort(domains)
	return strings.Join(domains, " ")
}

// Two instances in one directory keep the queries of each other. A clear stays a clear.
func TestInstancesKeepEntriesOfEachOther(t *testing.T) {
	first := newTestModel(t, "old.example.com")
	second := newTUIModel("test-key")
	store := func(m tuiModel, domain string) tuiModel {
		m, _ = send(t, m, queryResultMsg{result: QueryResult{Domain: domain, Status: true}})
		assertContains(t, "view", m.View(), "Domain: "+domain)
		return m
	}

	first = store(first, "a.example.com")
	second = store(second, "b.example.com")
	first = store(first, "c.example.com")
	if got, want := savedDomains(), "a.example.com b.example.com c.example.com old.example.com"; got != want {
		t.Errorf("saved domains = %q, want %q", got, want)
	}

	send(t, second, keyEnter, keyCtrlD)
	if got := savedDomains(); got != "" {
		t.Errorf("saved domains after clear = %q, want none", got)
	}
}

// The directory can belong to somebody else, so its history must not send commands to the
// terminal, such as OSC 52, which writes to the clipboard.
func TestLoadedHistoryHasNoControlCharacters(t *testing.T) {
	const sequence = "\x1b]52;c;QQ==\x07"
	m := newTestModel(t, "old.example.com"+sequence)
	assertContains(t, "view", m.View(), "old.example.com ]52;")

	dirty := QueryResult{
		Domain: sequence, Timestamp: sequence, QueryDurationFormatted: sequence, KararTarihi: sequence,
		KararNumarasi: sequence, DosyaNumarasi: sequence, DosyaTuru: sequence, Mahkeme: sequence,
		TurkceAciklama: sequence, IngilizceAciklama: sequence, Error: sequence,
	}
	if err := saveHistory([]QueryResult{dirty}); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%+v", loadHistory()); strings.ContainsAny(got, sequence[:1]+"\x07") {
		t.Errorf("history = %q, want no control characters", got)
	}
}

// The history can be a link into a synchronized directory, also before its first save.
func TestSaveHistoryKeepsSymbolicLink(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("sync", 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join("sync", "h.json")
	if err := os.Symlink(target, historyFileName); err != nil {
		t.Fatal(err)
	}
	for _, domain := range []string{"first.example.com", "second.example.com"} {
		if err := saveHistory([]QueryResult{{Domain: domain}}); err != nil {
			t.Fatal(err)
		}
		if link, err := os.Readlink(historyFileName); err != nil || link != target {
			t.Fatalf("link = %q, error = %v, want a link to %s", link, err, target)
		}
		assertOnlyDomain(t, "saved history", loadHistory(), domain)
	}
}

// A history that the user made private stays private.
func TestSaveHistoryKeepsFileMode(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, want := range []os.FileMode{0o644, 0o600} {
		if want != 0o644 {
			if err := os.Chmod(historyFileName, want); err != nil {
				t.Fatal(err)
			}
		}
		if err := saveHistory([]QueryResult{{Domain: "example.com"}}); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(historyFileName)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Errorf("mode = %o, want %o", info.Mode().Perm(), want)
		}
	}
}

// A row that the program reads back from its own file is not the row of another instance,
// also when BTK sends a byte that is not valid UTF-8.
func TestOwnEntriesAreNotDoubled(t *testing.T) {
	m := newTestModel(t)
	page := `<span class="yazi2_2">` + "a.example.com\xff\t 01/02/2025 tarihli ve 2025/1 D. İş sayılı Ankara 1. Sulh Ceza " +
		`Hakimliği kararıyla engellenmiştir.</span>`
	for _, domain := range []string{"a.example.com", "b.example.com", "c.example.com"} {
		result := parseHTML(page)
		if !result.EngelliMi {
			t.Fatalf("result = %+v, want a blocked site", result)
		}
		result.Domain = domain
		m, _ = send(t, m, queryResultMsg{result: result})
		m, _ = send(t, m, keyEnter)
	}
	if got, want := savedDomains(), "a.example.com b.example.com c.example.com"; got != want {
		t.Errorf("saved domains = %q, want %q", got, want)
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
