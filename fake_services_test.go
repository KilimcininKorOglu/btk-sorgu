package main

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
)

const (
	envRunMain         = "BTK_SORGU_TEST_RUN_MAIN"
	envCaptchaFailures = "BTK_SORGU_TEST_CAPTCHA_FAILURES"
	envGeminiFailures  = "BTK_SORGU_TEST_GEMINI_FAILURES"
	envGeminiStatus    = "BTK_SORGU_TEST_GEMINI_STATUS"
)

const (
	blockedText = "blocked.example.com, 09/10/2024 tarihli ve 2024/12907 D. İş sayılı " +
		"Ankara 1. Sulh Ceza Hakimliği kararıyla erişime engellenmiştir."
	accessibleText = "Uygulanan bir karar bulunamadı."
	wrongCodePage  = `<div class="form-error" role="alert">Güvenlik kodu hatalı veya süresi dolmuş. ` +
		`Lütfen yeni kodla tekrar deneyiniz.</div>`
)

const (
	fakeCaptcha  = "\x89PNG\r\n\x1a\ncaptcha"
	fakeCode     = "abc12"
	defaultModel = "gemini-3.5-flash-lite"
)

// fakeServices answers the query page and Gemini requests without a network. It rejects the
// first captchaFailures codes and the first geminiFailures Gemini requests. A request
// without the right key, model, image or code never succeeds.
type fakeServices struct {
	captchaFailures int
	geminiFailures  int
	geminiStatus    int // Status of a rejected Gemini request
}

func (f *fakeServices) RoundTrip(req *http.Request) (*http.Response, error) {
	switch {
	case req.URL.Host == "generativelanguage.googleapis.com":
		if err := checkGeminiRequest(req); err != nil {
			return nil, err
		}
		return f.answerGemini(), nil
	case req.URL.Host != "internet.siberguvenlik.gov.tr":
		return nil, fmt.Errorf("fake services: unknown host %q", req.URL.Host)
	case req.URL.Path == "/sitesorgu/captcha":
		return fakeResponse(http.StatusOK, fakeCaptcha), nil
	case req.URL.Path != "/sitesorgu/":
		return fakeResponse(http.StatusNotFound, ""), nil
	case req.Method == http.MethodPost:
		return f.answerForm(req), nil
	default:
		return fakeResponse(http.StatusOK, "session"), nil
	}
}

func (f *fakeServices) answerForm(req *http.Request) *http.Response {
	if req.PostFormValue("security_code") != fakeCode {
		return fakeResponse(http.StatusOK, wrongCodePage)
	}
	return f.answerQuery(req.PostFormValue("deger"))
}

// checkGeminiRequest accepts only a request with the test key, the configured model and
// the CAPTCHA image of the fake query page.
func checkGeminiRequest(req *http.Request) error {
	model := os.Getenv("GEMINI_MODEL")
	if model == "" {
		model = defaultModel
	}
	if want := "/v1beta/models/" + model + ":generateContent"; req.URL.Path != want {
		return fmt.Errorf("fake Gemini: path %q, want %q", req.URL.Path, want)
	}
	if key := req.Header.Get("x-goog-api-key"); key != "test-key" {
		return fmt.Errorf("fake Gemini: wrong key %q", key)
	}
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return err
	}
	image := base64.StdEncoding.EncodeToString([]byte(fakeCaptcha))
	if !strings.Contains(string(body), `"data":"`+image+`"`) {
		return fmt.Errorf("fake Gemini: no CAPTCHA image in %q", body)
	}
	return nil
}

func (f *fakeServices) answerGemini() *http.Response {
	if f.geminiFailures > 0 {
		f.geminiFailures--
		return fakeResponse(f.geminiStatus, "")
	}
	return fakeResponse(http.StatusOK, geminiAnswer(fakeCode, "STOP"))
}

func (f *fakeServices) answerQuery(domain string) *http.Response {
	if f.captchaFailures > 0 {
		f.captchaFailures--
		return fakeResponse(http.StatusOK, wrongCodePage)
	}
	switch {
	case strings.HasPrefix(domain, "blocked."):
		return fakeResponse(http.StatusOK, btkPage(blockedText))
	case strings.HasPrefix(domain, "broken."):
		return fakeResponse(http.StatusOK, "<html>maintenance</html>")
	default:
		return fakeResponse(http.StatusOK, noDecisionPage(accessibleText))
	}
}

func fakeResponse(code int, body string) *http.Response {
	return &http.Response{
		StatusCode: code,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func btkPage(turkish string) string {
	return `<html><span class="yazi2_2">` + turkish + `</span></html>`
}

// noDecisionPage has the markup that the query page uses for a site without a decision.
func noDecisionPage(message string) string {
	return `<div class="kararSonucInner"><div class="yazi2" style="font-size: 15px;">` + "\n\t" + message + "\n</div></div>"
}

func geminiAnswer(text, finishReason string) string {
	return fmt.Sprintf(`{"candidates":[{"content":{"parts":[{"text":%q}]},"finishReason":%q}]}`, text, finishReason)
}

// TestMain runs the program itself instead of the tests when runProgram started this
// binary, so the tests can check exit codes and output streams.
func TestMain(m *testing.M) {
	if os.Getenv(envRunMain) == "" {
		os.Exit(m.Run())
	}
	http.DefaultTransport = &fakeServices{
		captchaFailures: envCount(envCaptchaFailures, 0),
		geminiFailures:  envCount(envGeminiFailures, 0),
		geminiStatus:    envCount(envGeminiStatus, http.StatusTooManyRequests),
	}
	config.RetryDelay = 0
	main()
	os.Exit(0)
}

func envCount(name string, fallback int) int {
	value := os.Getenv(name)
	if value == "" {
		return fallback
	}
	count, err := strconv.Atoi(value)
	if err != nil {
		panic(err)
	}
	return count
}
