package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// History dosya adı
const historyFileName = "history.json"

// HistoryData geçmiş sorgu verileri
type HistoryData struct {
	Queries []QueryResult `json:"queries"`
}

// readHistory loads the saved queries. A missing file is an empty history.
func readHistory() ([]QueryResult, error) {
	data, err := os.ReadFile(filepath.Join(".", historyFileName))
	if errors.Is(err, os.ErrNotExist) {
		return []QueryResult{}, nil
	}
	if err != nil {
		return nil, err
	}

	var history HistoryData
	if err := json.Unmarshal(data, &history); err != nil {
		return nil, err
	}
	for i := range history.Queries {
		cleanQuery(&history.Queries[i])
	}

	return history.Queries, nil
}

// cleanQuery removes control characters from a saved query. The file can come from
// somebody else, and its text goes to the terminal.
func cleanQuery(query *QueryResult) {
	for _, field := range []*string{
		&query.Domain, &query.Timestamp, &query.QueryDurationFormatted, &query.KararTarihi,
		&query.KararNumarasi, &query.DosyaNumarasi, &query.DosyaTuru, &query.Mahkeme,
		&query.TurkceAciklama, &query.IngilizceAciklama, &query.Error,
	} {
		*field = plainText(*field)
	}
}

// saveHistory replaces the saved queries with results. It first moves a file that cannot
// be read aside, because its entries may still be repaired by hand.
func saveHistory(results []QueryResult) error {
	historyPath, err := resolveLink(filepath.Join(".", historyFileName))
	if err != nil {
		return err
	}
	if _, err := readHistory(); err != nil {
		copyPath := historyPath + time.Now().Format(".unreadable-20060102-150405~")
		if err := os.Rename(historyPath, copyPath); err != nil {
			return err
		}
	}
	history := HistoryData{Queries: results}

	data, err := json.MarshalIndent(history, "", "  ")
	if err != nil {
		return err
	}

	return writeFileAtomic(historyPath, data)
}

// resolveLink returns the file that path names through symbolic links, because a rename
// over a link would replace the link itself. The file does not have to exist.
func resolveLink(path string) (string, error) {
	target, err := filepath.EvalSymlinks(path)
	if !errors.Is(err, os.ErrNotExist) {
		return target, err
	}
	link, err := os.Readlink(path)
	if errors.Is(err, os.ErrNotExist) {
		return path, nil
	}
	if err != nil {
		return "", err
	}
	if filepath.IsAbs(link) {
		return link, nil
	}
	return filepath.Join(filepath.Dir(path), link), nil
}

// writeFileAtomic replaces the file at path with data. An interrupted write leaves the
// old file complete, because the data goes to a temporary file in the same directory
// first. The temporary name ends in "~", which .gitignore covers. The new file keeps the
// mode of the old one.
func writeFileAtomic(path string, data []byte) error {
	mode := os.FileMode(0o644)
	info, err := os.Stat(path)
	if err == nil {
		mode = info.Mode().Perm()
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*~")
	if err != nil {
		return err
	}
	if err := writeAndClose(tmp, data, mode); err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	return nil
}

// writeAndClose writes data to file, flushes it to the disk and closes the file. The
// file is closed on every path.
func writeAndClose(file *os.File, data []byte, mode os.FileMode) error {
	_, err := file.Write(data)
	return errors.Join(err, file.Chmod(mode), file.Sync(), file.Close())
}

// TUI stilleri
var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("205")).
			Background(lipgloss.Color("236")).
			Padding(0, 1)

	infoStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241"))

	errorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("196")).
			Bold(true)

	successStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("46")).
			Bold(true)

	blockedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("196")).
			Bold(true)

	accessibleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("46")).
			Bold(true)

	inputStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("205")).
			Padding(0, 1)

	helpStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241")).
			MarginTop(1)

	boxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("62")).
			Padding(1, 2)
)

// tableHeight is the number of lines of the history table with its header.
const tableHeight = 7

// TUI durumları
type tuiState int

const (
	stateInput tuiState = iota
	stateQuerying
	stateResult
	stateHistory // Geçmiş tablosu aktif
)

// TUI model
type tuiModel struct {
	state          tuiState
	textInput      textinput.Model
	spinner        spinner.Model
	table          table.Model
	results        []QueryResult
	saved          []QueryResult // Content of the history file at the last read or save
	currentMsg     string
	err            error
	saveErr        error // The last result is valid, but the history was not saved
	width          int
	height         int
	apiKey         string
	queryDomain    string
	refreshingIdx  int // Güncellenen sorgunun index'i (-1 = yeni sorgu)
	lastQueriedIdx int // Son sorgulanan sonucun index'i (-1 = yok)
}

// Mesaj tipleri
type queryResultMsg struct {
	result QueryResult
}

type queryErrorMsg struct {
	err error
}

// TUI model oluştur
func newTUIModel(apiKey string) tuiModel {
	ti := textinput.New()
	ti.Placeholder = "discord.com"
	ti.Focus()
	ti.CharLimit = 256
	ti.Width = 40

	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))

	columns := []table.Column{
		{Title: "Domain", Width: 25},
		{Title: "Durum", Width: 15},
		{Title: "Süre", Width: 10},
		{Title: "Mahkeme", Width: 30},
	}

	t := table.New(
		table.WithColumns(columns),
		table.WithFocused(true),
		table.WithHeight(tableHeight),
	)

	ts := table.DefaultStyles()
	ts.Header = ts.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("240")).
		BorderBottom(true).
		Bold(false)
	ts.Selected = ts.Selected.
		Foreground(lipgloss.Color("229")).
		Background(lipgloss.Color("57")).
		Bold(false)
	t.SetStyles(ts)

	// Geçmiş sorguları yükle
	history, err := readHistory()
	if err != nil {
		err = fmt.Errorf("geçmiş okunamadı, ilk kayıtta dosyanın yedeği alınacak: %v", err)
	}

	model := tuiModel{
		err:            err,
		state:          stateInput,
		textInput:      ti,
		spinner:        s,
		table:          t,
		results:        history,
		saved:          slices.Clone(history),
		apiKey:         apiKey,
		refreshingIdx:  -1,
		lastQueriedIdx: -1,
	}

	// Tablo'yu geçmiş verilerle güncelle
	model.updateTable()

	return model
}

func (m tuiModel) Init() tea.Cmd {
	return textinput.Blink
}

func (m tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	if key, ok := msg.(tea.KeyMsg); ok {
		if cmd := m.handleKey(key.String()); cmd != nil {
			return m, cmd
		}
	} else {
		cmds = append(cmds, m.handleEvent(msg))
	}

	// Input güncellemesi
	if m.state == stateInput {
		var cmd tea.Cmd
		m.textInput, cmd = m.textInput.Update(msg)
		cmds = append(cmds, cmd)
	}

	// Tablo güncellemesi (history veya result modunda)
	if m.state == stateHistory || m.state == stateResult {
		var cmd tea.Cmd
		m.table, cmd = m.table.Update(msg)
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

// handleKey runs the action of a key. It returns nil when the focused component must
// still receive the key.
func (m *tuiModel) handleKey(key string) tea.Cmd {
	switch key {
	case "ctrl+c":
		return tea.Quit
	case "q":
		if m.state == stateHistory || m.state == stateResult {
			return tea.Quit
		}
	case "ctrl+d":
		m.clearHistory()
	case "tab":
		return m.toggleHistory()
	case "enter":
		return m.handleEnter()
	case "esc":
		return m.handleEsc()
	}
	return nil
}

// handleEvent applies a message that is not a key press.
func (m *tuiModel) handleEvent(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case spinner.TickMsg:
		if m.state == stateQuerying {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return cmd
		}

	case queryResultMsg:
		m.storeResult(msg.result)

	case queryErrorMsg:
		m.state = stateResult
		m.err = msg.err
		m.refreshingIdx = -1
		m.lastQueriedIdx = -1
	}
	return nil
}

// focusInput opens the input screen and gives the focus to the text input.
func (m *tuiModel) focusInput() tea.Cmd {
	m.state = stateInput
	m.textInput.Focus()
	return textinput.Blink
}

// clearHistory deletes the saved queries on the input and history screens.
func (m *tuiModel) clearHistory() {
	if (m.state != stateInput && m.state != stateHistory) || len(m.results) == 0 {
		return
	}
	m.results = []QueryResult{}
	m.updateTable()
	if err := saveHistory(m.results); err != nil {
		m.err = err
	} else {
		m.saved = nil
	}
	m.focusInput()
}

// toggleHistory moves the focus between the text input and the history table.
func (m *tuiModel) toggleHistory() tea.Cmd {
	if m.state == stateHistory {
		return m.focusInput()
	}
	if m.state == stateInput && len(m.results) > 0 {
		m.state = stateHistory
		m.textInput.Blur()
	}
	return nil
}

func (m *tuiModel) handleEnter() tea.Cmd {
	switch m.state {
	case stateInput:
		return m.submitInput()
	case stateHistory:
		return m.refreshSelected()
	case stateResult:
		m.textInput.SetValue("")
		m.err = nil
		return m.focusInput()
	}
	return nil
}

func (m *tuiModel) handleEsc() tea.Cmd {
	switch m.state {
	case stateResult:
		m.err = nil
		return m.focusInput()
	case stateHistory:
		return m.focusInput()
	}
	return nil
}

// submitInput queries the typed domain.
func (m *tuiModel) submitInput() tea.Cmd {
	if m.textInput.Value() == "" {
		return nil
	}
	domain := strings.TrimSpace(m.textInput.Value())
	if !isValidDomain(domain) {
		m.err = fmt.Errorf("geçersiz domain: %s", domain)
		return nil
	}
	return m.beginQuery(domain, -1, "BTK sorgusu yapılıyor...")
}

// refreshSelected queries the domain of the selected history row again.
func (m *tuiModel) refreshSelected() tea.Cmd {
	selectedIdx := m.table.Cursor()
	if selectedIdx < 0 || selectedIdx >= len(m.results) {
		return nil
	}
	return m.beginQuery(m.results[selectedIdx].Domain, selectedIdx, "Yeniden sorgulanıyor...")
}

// beginQuery starts a query. The result replaces the row refreshingIdx, or becomes a
// new row when refreshingIdx is -1.
func (m *tuiModel) beginQuery(domain string, refreshingIdx int, message string) tea.Cmd {
	m.state = stateQuerying
	m.err = nil
	m.queryDomain = domain
	m.refreshingIdx = refreshingIdx
	m.currentMsg = message
	return tea.Batch(m.spinner.Tick, m.startQuery(domain))
}

// storeResult adds a finished query to the history, or replaces the refreshed row.
func (m *tuiModel) storeResult(result QueryResult) {
	m.state = stateResult
	if m.refreshingIdx >= 0 && m.refreshingIdx < len(m.results) {
		m.results[m.refreshingIdx] = result
		m.lastQueriedIdx = m.refreshingIdx
	} else {
		m.results = append(m.results, result)
		m.lastQueriedIdx = len(m.results) - 1
	}
	m.refreshingIdx = -1
	m.updateTable()
	m.saveErr = m.mergeAndSave()
}

// mergeAndSave saves the results together with the queries that another instance saved in
// this directory since the last read. The new rows go to the end, so no index changes.
func (m *tuiModel) mergeAndSave() error {
	// saveHistory handles a file that cannot be read.
	if current, err := readHistory(); err == nil {
		m.results = append(m.results, addedQueries(m.saved, current)...)
		m.saved = current
		m.updateTable()
	}
	if err := saveHistory(m.results); err != nil {
		return err
	}
	m.saved = slices.Clone(m.results)
	return nil
}

// addedQueries returns the queries of current that are not in known.
func addedQueries(known, current []QueryResult) []QueryResult {
	count := map[QueryResult]int{}
	for _, query := range known {
		count[query]++
	}
	var added []QueryResult
	for _, query := range current {
		if count[query] == 0 {
			added = append(added, query)
			continue
		}
		count[query]--
	}
	return added
}

func (m *tuiModel) updateTable() {
	var rows []table.Row
	for _, r := range m.results {
		// No styles here: the table counts color codes as cell width and cuts the text.
		status := "✅ Erişilebilir"
		if r.EngelliMi {
			status = "🚫 Engelli"
		}
		if !r.Status {
			status = "❌ Hata"
		}

		mahkeme := r.Mahkeme
		if mahkeme == "" {
			mahkeme = "-"
		}

		rows = append(rows, table.Row{
			r.Domain,
			status,
			r.QueryDurationFormatted,
			mahkeme,
		})
	}
	m.table.SetRows(rows)
	// SetRows keeps a cursor outside the new rows. SetCursor moves it to the nearest row.
	m.table.SetCursor(m.table.Cursor())
}

func (m tuiModel) startQuery(domain string) tea.Cmd {
	return func() tea.Msg {
		// The TUI owns the terminal, so progress lines would corrupt the screen.
		quietLog = true

		// Create the HTTP client.
		client = createHTTPClient()

		result := querySingleDomain(domain, m.apiKey)
		if !result.Status {
			return queryErrorMsg{err: errors.New(result.Error)}
		}
		return queryResultMsg{result: result}
	}
}

func (m tuiModel) View() string {
	var s strings.Builder

	// Başlık
	title := titleStyle.Render(" 🔍 BTK Site Sorgulama Aracı v" + Version + " ")
	s.WriteString(title + "\n\n")

	switch m.state {
	case stateInput:
		s.WriteString(m.viewInput())
	case stateHistory:
		s.WriteString(m.viewHistory())
	case stateQuerying:
		s.WriteString(m.viewQuerying())
	case stateResult:
		s.WriteString(m.viewResult())
	}

	return s.String()
}

// errorText wraps an error to the window, because the terminal cuts longer lines. The
// width is 0, which means no limit, until the terminal reports its size.
func (m tuiModel) errorText(text string) string {
	return errorStyle.Width(m.width).Render(text)
}

func (m tuiModel) viewInput() string {
	var s strings.Builder
	s.WriteString("Domain girin:\n\n")
	s.WriteString(inputStyle.Render(m.textInput.View()) + "\n")

	if m.err != nil {
		s.WriteString("\n" + m.errorText("❌ "+m.err.Error()) + "\n")
	}

	if len(m.results) > 0 {
		s.WriteString("\n📊 Önceki Sorgular " + infoStyle.Render("(Tab ile seç)") + ":\n\n")
		s.WriteString(m.table.View() + "\n")
	}

	if len(m.results) > 0 {
		s.WriteString(helpStyle.Render("\n[Enter] Sorgula • [Tab] Geçmişe Git • [Ctrl+D] Temizle • [Ctrl+C] Çıkış"))
	} else {
		s.WriteString(helpStyle.Render("\n[Enter] Sorgula • [Ctrl+C] Çıkış"))
	}

	return s.String()
}

func (m tuiModel) viewHistory() string {
	var s strings.Builder
	s.WriteString("Domain girin:\n\n")
	s.WriteString(infoStyle.Render(m.textInput.View()) + "\n")

	s.WriteString("\n📊 Geçmiş Sorgular " + successStyle.Render("(↑↓ ile seç, Enter ile yenile)") + ":\n\n")
	s.WriteString(m.table.View() + "\n")

	s.WriteString(helpStyle.Render("\n[Enter] Seçili Sorguyu Yenile • [Tab/Esc] Geri • [Ctrl+D] Temizle • [Q] Çıkış"))

	return s.String()
}

func (m tuiModel) viewQuerying() string {
	return m.spinner.View() + " " + m.currentMsg + "\n" +
		helpStyle.Render("\nSorgulanıyor: "+m.queryDomain)
}

func (m tuiModel) viewResult() string {
	var s strings.Builder
	help := helpStyle.Render("\n[Enter] Yeni Sorgu • [Q] Çıkış")
	if m.err != nil {
		s.WriteString(m.errorText("❌ Hata: "+m.err.Error()) + "\n")
	} else if m.lastQueriedIdx >= 0 && m.lastQueriedIdx < len(m.results) {
		s.WriteString(boxStyle.Render(resultDetail(m.results[m.lastQueriedIdx])) + "\n")
		if m.saveErr != nil {
			s.WriteString(m.errorText("❌ Geçmiş kaydedilemedi: "+m.saveErr.Error()) + "\n")
		}

		if len(m.results) > 1 {
			s.WriteString(m.viewAllResults(lipgloss.Height(s.String()) + lipgloss.Height(help)))
		}
	}

	s.WriteString(help)
	return s.String()
}

// viewAllResults returns the table of all results in the space that usedLines leave in
// the window. A view higher than the window would lose its top lines, so the table gets
// fewer rows or stays hidden. The height is 0 until the terminal reports its size.
func (m tuiModel) viewAllResults(usedLines int) string {
	const surroundingLines = 4 // Program title and table title, each with an empty line
	const smallestTable = 3    // Header, border and one row
	if m.height > 0 {
		free := m.height - usedLines - surroundingLines
		if free < smallestTable {
			return ""
		}
		m.table.SetHeight(min(free, tableHeight))
	}
	return "\n📊 Tüm Sorgular:\n\n" + m.table.View() + "\n"
}

// resultDetail returns the text of the result box.
func resultDetail(lastResult QueryResult) string {
	var detail strings.Builder
	detail.WriteString(fmt.Sprintf("📌 Domain: %s\n", lastResult.Domain))
	detail.WriteString(fmt.Sprintf("⏱️  Süre: %s\n\n", lastResult.QueryDurationFormatted))

	if lastResult.EngelliMi {
		detail.WriteString(blockedStyle.Render("🚫 DURUM: ENGELLİ") + "\n\n")
		if lastResult.KararTarihi != "" {
			detail.WriteString(fmt.Sprintf("📅 Karar Tarihi: %s\n", lastResult.KararTarihi))
		}
		if lastResult.DosyaNumarasi != "" {
			detail.WriteString(fmt.Sprintf("📋 Dosya No: %s\n", lastResult.DosyaNumarasi))
		}
		if lastResult.Mahkeme != "" {
			detail.WriteString(fmt.Sprintf("⚖️  Mahkeme: %s\n", lastResult.Mahkeme))
		}
	} else {
		detail.WriteString(accessibleStyle.Render("✅ DURUM: ERİŞİLEBİLİR") + "\n\n")
		detail.WriteString("Bu site hakkında engel kararı bulunmamaktadır.\n")
	}

	return detail.String()
}

// runTUI TUI modunu başlatır
func runTUI(apiKey string) error {
	p := tea.NewProgram(newTUIModel(apiKey), tea.WithAltScreen())
	_, err := p.Run()
	return err
}
