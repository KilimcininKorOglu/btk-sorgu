package main

import (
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
)

const (
	blockedText = "blocked.example.com, 09/10/2024 tarihli ve 2024/12907 D. İş sayılı " +
		"Ankara 1. Sulh Ceza Hakimliği kararıyla erişime engellenmiştir."
	accessibleText = "open.example.com hakkında herhangi bir idari karar bulunmamaktadır."
)

// fakeServices answers the BTK and Gemini requests without a network. It rejects the
// first captchaFailures codes and the first geminiFailures Gemini requests.
type fakeServices struct {
	captchaFailures int
	geminiFailures  int
}

func (f *fakeServices) RoundTrip(req *http.Request) (*http.Response, error) {
	switch {
	case req.URL.Host == "generativelanguage.googleapis.com":
		return f.answerGemini(), nil
	case req.Method == http.MethodPost:
		return f.answerQuery(req.PostFormValue("deger")), nil
	default:
		return fakeResponse(http.StatusOK, "session or image"), nil
	}
}

func (f *fakeServices) answerGemini() *http.Response {
	if f.geminiFailures > 0 {
		f.geminiFailures--
		return fakeResponse(http.StatusTooManyRequests, "")
	}
	return fakeResponse(http.StatusOK, geminiAnswer("abc12", "STOP"))
}

func (f *fakeServices) answerQuery(domain string) *http.Response {
	if f.captchaFailures > 0 {
		f.captchaFailures--
		return fakeResponse(http.StatusOK, "Güvenlik kodu hatalı")
	}
	switch {
	case strings.HasPrefix(domain, "blocked."):
		return fakeResponse(http.StatusOK, btkPage(blockedText))
	case strings.HasPrefix(domain, "broken."):
		return fakeResponse(http.StatusOK, "<html>maintenance</html>")
	default:
		return fakeResponse(http.StatusOK, btkPage(accessibleText))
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
		captchaFailures: envCount(envCaptchaFailures),
		geminiFailures:  envCount(envGeminiFailures),
	}
	config.RetryDelay = 0
	main()
	os.Exit(0)
}

func envCount(name string) int {
	value := os.Getenv(name)
	if value == "" {
		return 0
	}
	count, err := strconv.Atoi(value)
	if err != nil {
		panic(err)
	}
	return count
}
