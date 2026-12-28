// BTK Site Sorgulama Aracı
// ========================
// Asks the query page of the Turkish Cyber Security Directorate (Siber Güvenlik Başkanlığı)
// for blocked sites. The page belonged to BTK before.
// Gemini API ile CAPTCHA otomatik çözümü yapar.
//
// Kullanım:
//   btk-sorgu <domain>                  Tek site sorgula
//   btk-sorgu --liste sites.txt         Liste ile sorgula
//   btk-sorgu --json <domain>           JSON formatında çıktı
//   btk-sorgu --tui                     TUI modunda çalıştır
//
// Ortam Değişkenleri (.env dosyasından veya sistem ortamından):
//   GEMINI_API_KEY    Google Gemini API anahtarı (ZORUNLU)
//   GEMINI_MODEL      Gemini model adı (varsayılan: gemini-3.5-flash-lite)

package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Version is the program version. Release and Makefile builds override it with -ldflags,
// so this value is only the fallback of a plain build.
var Version = "3.1.0"

// Config yapılandırma sabitleri
type Config struct {
	BaseURL        string
	CaptchaPath    string
	GeminiModel    string
	GeminiPrompt   string
	MaxRetries     int
	RetryDelay     time.Duration
	RequestTimeout time.Duration
	UserAgent      string
}

// Varsayılan yapılandırma
var config = Config{
	BaseURL:        "https://internet.siberguvenlik.gov.tr/sitesorgu",
	CaptchaPath:    "/captcha",
	GeminiModel:    "gemini-3.5-flash-lite",
	GeminiPrompt:   "Read the CAPTCHA text. Reply with ONLY the characters, nothing else.",
	MaxRetries:     3,
	RetryDelay:     1 * time.Second,
	RequestTimeout: 30 * time.Second,
	UserAgent:      "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
}

// QueryResult sorgu sonucu
type QueryResult struct {
	Domain                 string `json:"domain"`
	Timestamp              string `json:"timestamp"`
	Status                 bool   `json:"status"`
	QueryDuration          int64  `json:"queryDuration,omitempty"`
	QueryDurationFormatted string `json:"queryDurationFormatted,omitempty"`
	EngelliMi              bool   `json:"engelliMi"`
	KararTarihi            string `json:"kararTarihi,omitempty"`
	KararNumarasi          string `json:"kararNumarasi,omitempty"`
	DosyaNumarasi          string `json:"dosyaNumarasi,omitempty"`
	DosyaTuru              string `json:"dosyaTuru,omitempty"`
	Mahkeme                string `json:"mahkeme,omitempty"`
	TurkceAciklama         string `json:"turkceAciklama,omitempty"`
	IngilizceAciklama      string `json:"ingilizceAciklama,omitempty"`
	Error                  string `json:"error,omitempty"`
}

// GeminiRequest Gemini API istek yapısı
type GeminiRequest struct {
	Contents         []GeminiContent  `json:"contents"`
	GenerationConfig GenerationConfig `json:"generationConfig"`
}

type GeminiContent struct {
	Parts []GeminiPart `json:"parts"`
}

type GeminiPart struct {
	Text       string      `json:"text,omitempty"`
	InlineData *InlineData `json:"inline_data,omitempty"`
}

type InlineData struct {
	MimeType string `json:"mime_type"`
	Data     string `json:"data"`
}

type GenerationConfig struct {
	Temperature     float64 `json:"temperature"`
	MaxOutputTokens int     `json:"maxOutputTokens"`
}

// GeminiResponse Gemini API yanıt yapısı
type GeminiResponse struct {
	Candidates     []GeminiCandidate `json:"candidates"`
	PromptFeedback *PromptFeedback   `json:"promptFeedback,omitempty"`
}

type GeminiCandidate struct {
	Content      GeminiContent `json:"content"`
	FinishReason string        `json:"finishReason"`
}

type PromptFeedback struct {
	BlockReason string `json:"blockReason,omitempty"`
}

// Global değişkenler
var (
	jsonOutput bool
	quietLog   bool
	client     *http.Client
)

// byteOrderMark can stand at the start of a file that a Windows editor saved.
const byteOrderMark = "\ufeff"

// envVariables are the variables of this program. A .env file can set only these, because
// the directory can belong to somebody else and Go itself reads others, such as
// HTTPS_PROXY.
var envVariables = []string{"GEMINI_API_KEY", "GEMINI_MODEL", "USER_AGENT"}

// loadEnvFile sets the variables of the program from .env in the current directory. A
// variable that is already set wins.
func loadEnvFile() {
	file, err := os.Open(".env")
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Uyarı: .env dosyası açılamadı: %v\n", err)
		return
	}

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if err := setEnvLine(scanner.Text()); err != nil {
			fmt.Fprintf(os.Stderr, "Uyarı: .env dosyasındaki %v\n", err)
		}
	}

	if err := errors.Join(scanner.Err(), file.Close()); err != nil {
		fmt.Fprintf(os.Stderr, "Uyarı: .env dosyası tam okunamadı: %v\n", err)
	}
}

// setEnvLine sets the variable of one .env line. It skips a comment, a line without a
// value, a foreign variable and a variable that is already set.
func setEnvLine(line string) error {
	line = strings.TrimSpace(strings.TrimPrefix(line, byteOrderMark))
	key, value, found := strings.Cut(line, "=")
	key = strings.TrimSpace(key)
	if !found || !slices.Contains(envVariables, key) || os.Getenv(key) != "" {
		return nil
	}
	if err := os.Setenv(key, unquote(strings.TrimSpace(value))); err != nil {
		return fmt.Errorf("%s ayarlanamadı: %w", key, err)
	}
	return nil
}

// unquote removes one pair of matching quotes around value. A lone quote stays.
func unquote(value string) string {
	for _, quote := range []string{`"`, `'`} {
		if len(value) >= 2 && strings.HasPrefix(value, quote) && strings.HasSuffix(value, quote) {
			return value[1 : len(value)-1]
		}
	}
	return value
}

// log prints a progress line to the standard output. It prints nothing in JSON mode
// and in the TUI.
func log(format string, args ...interface{}) {
	if !jsonOutput && !quietLog {
		fmt.Printf(format+"\n", args...)
	}
}

// formatDuration süreyi okunabilir formata çevirir
func formatDuration(ms int64) string {
	if ms < 1000 {
		return fmt.Sprintf("%dms", ms)
	} else if ms < 60000 {
		return fmt.Sprintf("%.2fs", float64(ms)/1000)
	}
	minutes := ms / 60000
	seconds := float64(ms%60000) / 1000
	return fmt.Sprintf("%dm %.1fs", minutes, seconds)
}

// isValidDomain domain geçerliliğini kontrol eder
func isValidDomain(domain string) bool {
	if domain == "" {
		return false
	}
	domainRegex := regexp.MustCompile(`^(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+(?:[a-zA-Z]{2,}|[xX][nN]--[a-zA-Z0-9-]{0,58}[a-zA-Z0-9])$`)
	return domainRegex.MatchString(domain)
}

// createHTTPClient HTTP client oluşturur
func createHTTPClient() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{
		Jar:     jar,
		Timeout: config.RequestTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("maksimum redirect sayısı aşıldı")
			}
			return nil
		},
	}
}

// closeInto closes c and stores a failure in err. An earlier error in err stays, because it
// is the cause and the callers compare its text.
func closeInto(c io.Closer, err *error) {
	if closeErr := c.Close(); closeErr != nil && *err == nil {
		*err = fmt.Errorf("okuma tamamlanamadı: %w", closeErr)
	}
}

// getSessionCookies starts a session.
func getSessionCookies() (err error) {
	log("🔗 Session başlatılıyor...")

	req, err := http.NewRequest("GET", config.BaseURL+"/", nil)
	if err != nil {
		return err
	}

	req.Header.Set("User-Agent", config.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8")
	req.Header.Set("Accept-Language", "tr-TR,tr;q=0.9,en-US;q=0.8,en;q=0.7")
	req.Header.Set("Accept-Encoding", "gzip, deflate")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("session başlatılamadı: %v", err)
	}
	defer closeInto(resp.Body, &err)

	if resp.StatusCode != 200 {
		return fmt.Errorf("session başlatılamadı: HTTP %d", resp.StatusCode)
	}
	// Go uses a connection again only after the whole answer was read.
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		return fmt.Errorf("session başlatılamadı: %v", err)
	}

	log("✅ Session alındı")
	return nil
}

// getCaptcha downloads the CAPTCHA image of the session.
func getCaptcha() (image []byte, err error) {
	// The page itself adds a random number between 0 and 1 against caches.
	captchaURL := fmt.Sprintf("%s%s?t=0.%09d", config.BaseURL, config.CaptchaPath, time.Now().Nanosecond())

	log("📥 CAPTCHA indiriliyor...")

	req, err := http.NewRequest("GET", captchaURL, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", config.UserAgent)
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8")
	req.Header.Set("Referer", config.BaseURL+"/")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("CAPTCHA indirilemedi: %v", err)
	}
	defer closeInto(resp.Body, &err)

	if resp.StatusCode == http.StatusTooManyRequests {
		// Without the word CAPTCHA there is no new attempt, because the server asks for fewer requests.
		return nil, fmt.Errorf("sorgu sayfasının istek sınırı aşıldı: HTTP 429")
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("CAPTCHA indirilemedi: HTTP %d", resp.StatusCode)
	}

	imageData, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("CAPTCHA indirilemedi: %v", err)
	}

	if len(imageData) == 0 {
		return nil, fmt.Errorf("CAPTCHA resmi boş döndü")
	}
	// Only a text is rejected, because the page can use an image format that Go does not know.
	if contentType := http.DetectContentType(imageData); strings.HasPrefix(contentType, "text/") {
		return nil, fmt.Errorf("CAPTCHA indirilemedi: resim yerine %s geldi", contentType)
	}

	log("✅ CAPTCHA indirildi (%d bytes)", len(imageData))
	return imageData, nil
}

// solveCaptchaWithGemini sends the CAPTCHA image to the Gemini API and returns the code.
func solveCaptchaWithGemini(imageData []byte, apiKey string) (code string, err error) {
	log("🤖 Gemini API ile CAPTCHA çözülüyor...")

	req, err := newGeminiRequest(imageData, apiKey)
	if err != nil {
		return "", err
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("Gemini API isteği başarısız: %v", err)
	}
	defer closeInto(resp.Body, &err)

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("Gemini API yanıtı okunamadı: %v", err)
	}
	if resp.StatusCode != 200 {
		return "", geminiStatusError(resp.StatusCode, body)
	}

	text, err := geminiText(body)
	if err != nil {
		return "", err
	}
	captchaCode, err := cleanCaptchaCode(text)
	if err != nil {
		return "", err
	}

	log("✅ CAPTCHA çözüldü: %s", captchaCode)
	return captchaCode, nil
}

// newGeminiRequest builds the API request that asks for the text of the image.
func newGeminiRequest(imageData []byte, apiKey string) (*http.Request, error) {
	base64Image := base64.StdEncoding.EncodeToString(imageData)

	geminiReq := GeminiRequest{
		Contents: []GeminiContent{
			{
				Parts: []GeminiPart{
					{Text: config.GeminiPrompt},
					{InlineData: &InlineData{
						MimeType: "image/png",
						Data:     base64Image,
					}},
				},
			},
		},
		GenerationConfig: GenerationConfig{
			Temperature:     0,
			MaxOutputTokens: 256,
		},
	}

	jsonData, err := json.Marshal(geminiReq)
	if err != nil {
		return nil, err
	}

	apiURL := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", config.GeminiModel)
	req, err := http.NewRequest("POST", apiURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", apiKey)
	return req, nil
}

// These errors repeat for every later request, so they stop a list.
const (
	geminiQuotaError = "Gemini API kota aşıldı"
	geminiAuthError  = "Gemini API yetkilendirme hatası"
	geminiKeyError   = "Gemini API anahtarı geçersiz, GEMINI_API_KEY değerini kontrol edin"
)

// geminiStatusError describes a Gemini answer whose HTTP status is not 200.
// Gemini rejects an invalid key with status 400 and a reason in the body.
func geminiStatusError(statusCode int, body []byte) error {
	switch {
	case statusCode == 429:
		return errors.New(geminiQuotaError)
	case statusCode == 401 || statusCode == 403:
		return errors.New(geminiAuthError)
	case bytes.Contains(body, []byte("API_KEY_INVALID")):
		return errors.New(geminiKeyError)
	default:
		return fmt.Errorf("Gemini API hatası: HTTP %d", statusCode)
	}
}

// geminiText returns the text of a complete Gemini answer.
func geminiText(body []byte) (string, error) {
	var geminiResp GeminiResponse
	if err := json.Unmarshal(body, &geminiResp); err != nil {
		return "", fmt.Errorf("Gemini API yanıtı okunamadı: %v", err)
	}

	if geminiResp.PromptFeedback != nil && geminiResp.PromptFeedback.BlockReason != "" {
		return "", fmt.Errorf("Gemini güvenlik filtresi: %s", geminiResp.PromptFeedback.BlockReason)
	}

	if len(geminiResp.Candidates) == 0 {
		return "", fmt.Errorf("Gemini API boş yanıt döndü")
	}

	candidate := geminiResp.Candidates[0]
	if candidate.FinishReason != "" && candidate.FinishReason != "STOP" {
		return "", fmt.Errorf("Gemini yanıt tamamlanamadı: %s", candidate.FinishReason)
	}

	if len(candidate.Content.Parts) == 0 {
		return "", fmt.Errorf("Gemini API metin yanıtı vermedi")
	}

	return candidate.Content.Parts[0].Text, nil
}

// cleanCaptchaCode keeps the letters and digits of text. A code has 5 or 6 of them.
func cleanCaptchaCode(text string) (string, error) {
	captchaRegex := regexp.MustCompile(`[^A-Za-z0-9]`)
	captchaCode := captchaRegex.ReplaceAllString(text, "")

	if len(captchaCode) < 5 || len(captchaCode) > 6 {
		return "", fmt.Errorf("geçersiz CAPTCHA çıktısı: \"%s\" -> \"%s\" (%d karakter)", text, captchaCode, len(captchaCode))
	}
	return captchaCode, nil
}

// sorgulaSite sends the query form and returns the HTML of the answer.
func sorgulaSite(domain, captchaCode string) (page string, err error) {
	log("\n🔍 Sorgulanıyor: %s", domain)

	formData := url.Values{
		"deger":         {domain},
		"ipw":           {""},
		"kat":           {""},
		"tr":            {""},
		"eg":            {""},
		"ayrintili":     {"0"},
		"security_code": {captchaCode},
	}

	req, err := http.NewRequest("POST", config.BaseURL+"/", strings.NewReader(formData.Encode()))
	if err != nil {
		return "", err
	}

	req.Header.Set("User-Agent", config.UserAgent)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", req.URL.Scheme+"://"+req.URL.Host)
	req.Header.Set("Referer", config.BaseURL+"/")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("sorgu başarısız: %v", err)
	}
	defer closeInto(resp.Body, &err)

	if resp.StatusCode != 200 {
		return "", fmt.Errorf("sorgu başarısız: HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("sorgu yanıtı okunamadı: %v", err)
	}

	return string(body), nil
}

// isCaptchaError CAPTCHA hatası kontrol eder
func isCaptchaError(html string) bool {
	return strings.Contains(html, "Güvenlik kodu hatalı") ||
		strings.Contains(html, "security code") ||
		strings.Contains(html, "Doğrulama kodu")
}

// parseHTML HTML yanıtını parse eder
func parseHTML(html string) QueryResult {
	result := QueryResult{
		Status:    true,
		EngelliMi: false,
	}

	// A decision is in two spans. The message for a site without a decision is in a div.
	result.TurkceAciklama = elementText(html, `<span class="yazi2_2">([\s\S]*?)</span>`)
	result.IngilizceAciklama = elementText(html, `<span class="yazi3_1">([\s\S]*?)</span>`)
	if result.TurkceAciklama == "" {
		result.TurkceAciklama = elementText(html, `<div class="yazi2"[^>]*>([\s\S]*?)</div>`)
	}

	// Beklenen yanıt formatı bulunamadıysa hata döndür
	if result.TurkceAciklama == "" && result.IngilizceAciklama == "" {
		result.Status = false
		result.Error = "sorgu sayfasının yanıtı tanınamadı, beklenmeyen sayfa formatı"
		return result
	}

	// Engel durumu kontrolü
	if result.TurkceAciklama != "" && strings.Contains(result.TurkceAciklama, "engellenmiştir") {
		result.EngelliMi = true
		addDecision(&result)
		return result
	}

	// Only a known message means that no decision exists.
	if result.TurkceAciklama == "Uygulanan bir karar bulunamadı." {
		result.TurkceAciklama = "Bu site hakkında herhangi bir engel kararı bulunmamaktadır."
		return result
	}

	// Any other text is a failure, because "accessible" could be a false answer.
	result.Status = false
	result.Error = "sorgu sayfasının yanıtı anlaşılamadı: " + strings.TrimSpace(result.TurkceAciklama+" "+result.IngilizceAciklama)
	return result
}

// addDecision reads the decision details from the Turkish text of a blocked site. The
// fields stay empty when the text matches no known decision format.
func addDecision(result *QueryResult) {
	// Court decision, such as "2024/12907 D. İş sayılı Ankara 1. Sulh Ceza Hakimliği"
	mahkemeRegex := regexp.MustCompile(`(\d{2}/\d{2}/\d{4}) tarihli ve ((\d+/\d+)\s+([A-Za-zİıÜüÖöÇçŞşĞğ.\s]+?)) sayılı (.+?) kararıyla`)
	if match := mahkemeRegex.FindStringSubmatch(result.TurkceAciklama); len(match) > 5 {
		result.KararTarihi = match[1]
		result.KararNumarasi = strings.TrimSpace(match[2])
		result.DosyaNumarasi = match[3]
		result.DosyaTuru = strings.TrimSpace(match[4])
		result.Mahkeme = match[5]
		return
	}

	// Administrative decision, such as "490.05.01.2025.-772086 sayılı BTK"
	btkRegex := regexp.MustCompile(`(\d{2}/\d{2}/\d{4}) tarihli ve ([\d.\-]+) sayılı (.+?) kararıyla`)
	if match := btkRegex.FindStringSubmatch(result.TurkceAciklama); len(match) > 3 {
		result.KararTarihi = match[1]
		result.KararNumarasi = match[2]
		result.DosyaNumarasi = match[2]
		result.DosyaTuru = "İdari Karar"
		result.Mahkeme = match[3]
	}
}

// elementText returns the text of the first element in page that matches pattern. The
// first group of pattern holds the content of the element.
func elementText(page, pattern string) string {
	match := regexp.MustCompile(`(?i)` + pattern).FindStringSubmatch(page)
	if match == nil {
		return ""
	}
	return cleanHTML(match[1])
}

// cleanHTML returns the text that a browser shows for source, on one line.
func cleanHTML(source string) string {
	breakRegex := regexp.MustCompile(`(?i)</?(?:br|p|div|li|tr|td)\b[^>]*>`)
	tagRegex := regexp.MustCompile(`<[^>]*>`)
	result := breakRegex.ReplaceAllString(source, " ")
	result = tagRegex.ReplaceAllString(result, "")
	return plainText(html.UnescapeString(result))
}

// plainText puts text on one line with single spaces. It drops control characters, which
// could send commands to the terminal.
func plainText(text string) string {
	// JSON would replace invalid bytes later, and the saved text would differ from this one.
	text = strings.ToValidUTF8(text, "\uFFFD")
	words := strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	})
	return strings.Join(words, " ")
}

// printResult sonucu güzel formatta yazdırır
func printResult(domain string, result QueryResult, durationMs int64) {
	fmt.Println()
	fmt.Println(strings.Repeat("═", 60))
	fmt.Printf("📌 Domain: %s\n", domain)
	if durationMs > 0 {
		fmt.Printf("⏱️  Sorgu Süresi: %s\n", formatDuration(durationMs))
	}
	fmt.Println(strings.Repeat("═", 60))

	if result.EngelliMi {
		fmt.Println("🚫 Durum: ENGELLİ")
		fmt.Println(strings.Repeat("─", 60))

		if result.KararTarihi != "" {
			fmt.Printf("📅 Karar Tarihi: %s\n", result.KararTarihi)
		}
		if result.DosyaNumarasi != "" {
			fmt.Printf("📋 Dosya Numarası: %s\n", result.DosyaNumarasi)
		}
		if result.DosyaTuru != "" {
			fmt.Printf("📂 Dosya Türü: %s\n", result.DosyaTuru)
		}
		if result.Mahkeme != "" {
			fmt.Printf("⚖️ Mahkeme: %s\n", result.Mahkeme)
		}

		fmt.Println(strings.Repeat("─", 60))

		if result.TurkceAciklama != "" {
			fmt.Println("\n📝 Türkçe Açıklama:")
			fmt.Printf("   %s\n", result.TurkceAciklama)
		}

		if result.IngilizceAciklama != "" {
			fmt.Println("\n📝 English Description:")
			fmt.Printf("   %s\n", result.IngilizceAciklama)
		}
	} else {
		fmt.Println("✅ Durum: ERİŞİLEBİLİR")
		fmt.Println(strings.Repeat("─", 60))
		fmt.Println("ℹ️ Bu site hakkında herhangi bir engel kararı bulunmamaktadır.")
	}

	fmt.Println(strings.Repeat("═", 60))
	fmt.Println()
}

// outputJSON JSON formatında çıktı verir
func outputJSON(result QueryResult) {
	result.Timestamp = time.Now().UTC().Format(time.RFC3339)
	jsonData, _ := json.MarshalIndent(result, "", "  ")
	fmt.Println(string(jsonData))
}

// outputJSONError JSON formatında hata çıktısı verir
func outputJSONError(domain, message string) {
	result := QueryResult{
		Domain:    domain,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Status:    false,
		Error:     message,
	}
	jsonData, _ := json.MarshalIndent(result, "", "  ")
	fmt.Println(string(jsonData))
}

// readDomainsFromFile reads the domains of a --liste file, one in each line.
func readDomainsFromFile(filename string) (domains []string, err error) {
	// The user of the program chooses this file with --liste and has its rights anyway.
	file, err := os.Open(filename) // #nosec G304
	if err != nil {
		return nil, err
	}
	defer closeInto(file, &err)

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), byteOrderMark))
		if line != "" && !strings.HasPrefix(line, "#") {
			domains = append(domains, line)
		}
	}

	return domains, scanner.Err()
}

// showHelp yardım mesajını gösterir
func showHelp() {
	fmt.Printf(`
╔════════════════════════════════════════════════════════════╗
║           BTK Site Sorgulama Aracı                         ║
╚════════════════════════════════════════════════════════════╝

v%s

Kullanım:
  btk-sorgu [seçenekler] <domain>

Seçenekler:
  --tui               TUI (Terminal UI) modunda çalıştır
  --liste <dosya>     Dosyadan site listesi oku
  --json              JSON formatında çıktı
  --version, -v       Versiyon bilgisini göster
  --help, -h          Bu yardım mesajını göster

Örnekler:
  btk-sorgu --tui                        # TUI modu
  btk-sorgu discord.com
  btk-sorgu discord.com twitter.com google.com
  btk-sorgu --liste sites.txt
  btk-sorgu --json twitter.com

Ortam Değişkenleri (.env dosyası veya sistem ortamı):
  GEMINI_API_KEY      Google Gemini API anahtarı (ZORUNLU)
  GEMINI_MODEL        Gemini model adı (varsayılan: gemini-3.5-flash-lite)

API Anahtarı Alma:
  https://aistudio.google.com/app/apikey
`, Version)
}

// querySingleDomain tek domain sorgular
func querySingleDomain(domain string, apiKey string) QueryResult {
	startTime := time.Now()

	// Session başlat (cookie jar'da saklanır)
	if err := getSessionCookies(); err != nil {
		return QueryResult{Domain: domain, Status: false, Error: err.Error()}
	}

	// CAPTCHA al
	imageData, err := getCaptcha()
	if err != nil {
		return QueryResult{Domain: domain, Status: false, Error: err.Error()}
	}

	// CAPTCHA çöz
	captchaCode, err := solveCaptchaWithGemini(imageData, apiKey)
	if err != nil {
		return QueryResult{Domain: domain, Status: false, Error: err.Error()}
	}

	// Sorgu yap
	html, err := sorgulaSite(domain, captchaCode)
	if err != nil {
		return QueryResult{Domain: domain, Status: false, Error: err.Error()}
	}

	// CAPTCHA hatası kontrolü
	if isCaptchaError(html) {
		return QueryResult{Domain: domain, Status: false, Error: "CAPTCHA kodu hatalı"}
	}

	// Sonucu parse et
	result := parseHTML(html)
	result.Domain = domain
	result.Timestamp = time.Now().UTC().Format(time.RFC3339)
	result.QueryDuration = time.Since(startTime).Milliseconds()
	result.QueryDurationFormatted = formatDuration(result.QueryDuration)

	return result
}

// cliOptions holds the command line. The --json flag is in jsonOutput.
type cliOptions struct {
	listFile    string
	showVersion bool
	showHelp    bool
	tuiMode     bool
	domains     []string
}

func main() {
	loadEnvFile()
	opts, err := parseFlags(os.Args[1:])
	if err != nil {
		os.Exit(fail(err.Error(), err.Error()+"\n   Yardım için: btk-sorgu --help"))
	}
	os.Exit(run(opts))
}

// applyEnvironment removes the space around the variables of the program and copies the
// optional ones into config. A control character in a value is an error, because an HTTP
// header cannot carry it.
func applyEnvironment() error {
	for _, name := range envVariables {
		value := strings.TrimSpace(os.Getenv(name))
		if strings.ContainsFunc(value, unicode.IsControl) {
			return fmt.Errorf("%s geçersiz karakter içeriyor", name)
		}
		if err := os.Setenv(name, value); err != nil {
			return err
		}
	}
	if model := os.Getenv("GEMINI_MODEL"); model != "" {
		config.GeminiModel = model
	}
	if userAgent := os.Getenv("USER_AGENT"); userAgent != "" {
		config.UserAgent = userAgent
	}
	return nil
}

// parseFlags reads the command line. showHelp describes the options, so they have no
// usage text here.
func parseFlags(args []string) (cliOptions, error) {
	var opts cliOptions
	flags := flag.NewFlagSet("btk-sorgu", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&opts.listFile, "liste", "", "")
	flags.BoolVar(&jsonOutput, "json", false, "")
	flags.BoolVar(&opts.tuiMode, "tui", false, "")
	flags.BoolVar(&opts.showVersion, "version", false, "")
	flags.BoolVar(&opts.showVersion, "v", false, "")
	flags.BoolVar(&opts.showHelp, "help", false, "")
	flags.BoolVar(&opts.showHelp, "h", false, "")
	// Parse stops at each domain, so the loop goes on behind it.
	for rest := args; len(rest) > 0; {
		if err := flags.Parse(rest); err != nil {
			// The parser stops at the wrong option, so --json can stand after it.
			jsonOutput = jsonOutput || slices.Contains(args, "--json") || slices.Contains(args, "-json")
			return opts, translateFlagError(err)
		}
		rest = flags.Args()
		if len(rest) > 0 {
			opts.domains = append(opts.domains, rest[0])
			rest = rest[1:]
		}
	}
	return opts, nil
}

// translateFlagError returns the Turkish text of an error of the flag package, which has
// no error types for these cases.
func translateFlagError(err error) error {
	for _, text := range []struct{ english, turkish string }{
		{"flag provided but not defined: ", "Bilinmeyen seçenek: "},
		{"flag needs an argument: ", "Seçeneğin değeri eksik: "},
		{"bad flag syntax: ", "Geçersiz seçenek: "},
		{"invalid boolean value ", "Geçersiz seçenek değeri: "},
	} {
		if detail, ok := strings.CutPrefix(err.Error(), text.english); ok {
			detail, _, _ = strings.Cut(detail, " for -")
			return errors.New(text.turkish + detail)
		}
	}
	return err
}

// wantsTUI reports whether the TUI starts. It is the default without any input.
func (o cliOptions) wantsTUI() bool {
	return o.tuiMode || (len(o.domains) == 0 && o.listFile == "" && !jsonOutput)
}

// run starts the requested mode and returns the exit code.
func run(opts cliOptions) int {
	if opts.showVersion {
		fmt.Printf("BTK Site Sorgulama Aracı v%s\n", Version)
		return 0
	}
	if opts.showHelp {
		showHelp()
		return 0
	}

	if err := applyEnvironment(); err != nil {
		return fail(err.Error(), err.Error())
	}

	// Both modes need the API key.
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		return fail("GEMINI_API_KEY ayarlanmamış", `GEMINI_API_KEY ayarlanmamış!

   .env dosyası oluşturun:
   GEMINI_API_KEY=your_api_key

   API anahtarı almak için: https://aistudio.google.com/app/apikey`)
	}

	if opts.wantsTUI() {
		if err := runTUI(apiKey); err != nil {
			fmt.Fprintf(os.Stderr, "❌ TUI hatası: %v\n", err)
			return 1
		}
		return 0
	}
	return runCLI(opts, apiKey)
}

// fail reports an error that stops the program and returns the exit code 1. JSON mode
// prints jsonMessage, text mode prints textMessage.
func fail(jsonMessage, textMessage string) int {
	if jsonOutput {
		outputJSONError("", jsonMessage)
	} else {
		fmt.Fprintf(os.Stderr, "❌ %s\n", textMessage)
	}
	return 1
}

// runCLI queries the domains of the list file and the command line. The exit code is 1
// when no query succeeded.
func runCLI(opts cliOptions, apiKey string) int {
	var domains []string
	if opts.listFile != "" {
		var err error
		domains, err = readDomainsFromFile(opts.listFile)
		if err != nil {
			message := fmt.Sprintf("Dosya okunamadı: %s", err)
			return fail(message, message)
		}
	}
	domains = append(domains, opts.domains...)
	if len(domains) == 0 {
		return fail("Sorgulanacak domain belirtilmedi", "Sorgulanacak domain belirtilmedi!")
	}

	validDomains := filterValidDomains(domains)
	if len(validDomains) == 0 {
		return fail("Geçerli domain bulunamadı", "Geçerli domain bulunamadı!")
	}
	if jsonOutput {
		// JSON output has one object per domain, so the invalid ones stay in the list.
		validDomains = domains
	}
	results := queryDomains(validDomains, apiKey)
	if !slices.ContainsFunc(results, func(r QueryResult) bool { return r.Status }) {
		return 1
	}
	return 0
}

// filterValidDomains drops the invalid domains and logs each of them.
func filterValidDomains(domains []string) []string {
	var validDomains []string
	for _, d := range domains {
		if isValidDomain(d) {
			validDomains = append(validDomains, d)
		} else {
			// %q escapes control characters, which could send commands to the terminal.
			log("⚠️ Geçersiz domain atlandı: %q", d)
		}
	}
	return validDomains
}

// queryDomains queries the domains one after the other and prints each result. After an
// error of Gemini that would repeat, it reports the remaining domains as not queried.
func queryDomains(validDomains []string, apiKey string) []QueryResult {
	log(`
╔════════════════════════════════════════════════════════════╗
║           BTK Site Sorgulama Aracı                         ║
╚════════════════════════════════════════════════════════════╝
`)
	log("📋 Sorgulanacak %d site: %s", len(validDomains), strings.Join(validDomains, ", "))
	log("🤖 Model: %s\n", config.GeminiModel)

	client = createHTTPClient()
	var results []QueryResult
	stopReason := ""
	for i, domain := range validDomains {
		result := QueryResult{Domain: domain, Error: "sorgulanmadı: " + stopReason}
		if stopReason == "" || !isValidDomain(domain) {
			// Rate limiting
			if i > 0 {
				time.Sleep(500 * time.Millisecond)
			}
			result = queryWithRetry(domain, apiKey)
		}
		if slices.Contains([]string{geminiQuotaError, geminiAuthError, geminiKeyError}, result.Error) {
			stopReason = result.Error
		}
		reportResult(result)
		results = append(results, result)
	}

	if !jsonOutput && len(results) > 1 {
		printSummary(results)
	}
	return results
}

// queryWithRetry queries a domain again after a CAPTCHA failure, up to
// config.MaxRetries attempts. Each new attempt uses a new client for a new session. An
// invalid domain fails without a request.
func queryWithRetry(domain, apiKey string) QueryResult {
	if !isValidDomain(domain) {
		return QueryResult{Domain: domain, Error: "Geçersiz domain"}
	}
	result := querySingleDomain(domain, apiKey)
	for attempt := 2; attempt <= config.MaxRetries; attempt++ {
		if result.Status || !strings.Contains(result.Error, "CAPTCHA") {
			break
		}
		log("🔄 %s, yeniden deneniyor (%d/%d)...", result.Error, attempt, config.MaxRetries)
		time.Sleep(config.RetryDelay)
		client = createHTTPClient()
		result = querySingleDomain(domain, apiKey)
	}
	return result
}

// reportResult prints the result of one domain in the selected format.
func reportResult(result QueryResult) {
	switch {
	case result.Status && jsonOutput:
		outputJSON(result)
	case result.Status:
		printResult(result.Domain, result, result.QueryDuration)
	case jsonOutput:
		outputJSONError(result.Domain, result.Error)
	default:
		fmt.Fprintf(os.Stderr, "❌ %s sorgulanırken hata: %s\n", result.Domain, result.Error)
	}
}

// printSummary prints how many domains are blocked, accessible and failed.
func printSummary(results []QueryResult) {
	blocked, accessible, failed := 0, 0, 0
	for _, result := range results {
		switch {
		case !result.Status:
			failed++
		case result.EngelliMi:
			blocked++
		default:
			accessible++
		}
	}

	fmt.Println("\n📊 ÖZET")
	fmt.Println(strings.Repeat("═", 60))
	fmt.Printf("   🚫 Engelli: %d\n", blocked)
	fmt.Printf("   ✅ Erişilebilir: %d\n", accessible)
	if failed > 0 {
		fmt.Printf("   ❓ Hatalı: %d\n", failed)
	}
	fmt.Println(strings.Repeat("═", 60))
}
