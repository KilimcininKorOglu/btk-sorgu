package main

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
)

// captchaServer answers each CAPTCHA download with answer and counts the downloads. No
// request may reach Gemini, because no test here delivers an image.
type captchaServer struct {
	answer    func() *http.Response
	downloads int
}

func (s *captchaServer) RoundTrip(req *http.Request) (*http.Response, error) {
	switch {
	case strings.HasSuffix(req.URL.Path, "/captcha.php"):
		s.downloads++
		return s.answer(), nil
	case req.Method == http.MethodPost:
		return nil, fmt.Errorf("unexpected request to %s", req.URL.Host)
	default:
		return fakeResponse(http.StatusOK, "session"), nil
	}
}

// useTransport sends the requests of the program to transport until the test ends.
func useTransport(t *testing.T, transport http.RoundTripper) {
	t.Helper()
	oldTransport, oldClient, oldDelay, oldQuiet := http.DefaultTransport, client, config.RetryDelay, quietLog
	t.Cleanup(func() {
		http.DefaultTransport, client, config.RetryDelay, quietLog = oldTransport, oldClient, oldDelay, oldQuiet
	})
	http.DefaultTransport, client, config.RetryDelay, quietLog = transport, createHTTPClient(), 0, true
}

// A failed download gets 3 attempts, but not when BTK asks for fewer requests.
func TestFailedCaptchaDownload(t *testing.T) {
	cases := []struct {
		name          string
		answer        func() *http.Response
		wantError     string
		wantDownloads int
	}{
		{"server error", func() *http.Response { return fakeResponse(http.StatusBadGateway, "") },
			"CAPTCHA indirilemedi: HTTP 502", 3},
		{"rate limit", func() *http.Response { return fakeResponse(http.StatusTooManyRequests, "") },
			"HTTP 429", 1},
		{"broken body", func() *http.Response {
			response := fakeResponse(http.StatusOK, "")
			response.Body = io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF))
			return response
		}, "CAPTCHA indirilemedi: unexpected EOF", 3},
		{"error page", func() *http.Response { return fakeResponse(http.StatusOK, "<html>maintenance</html>") },
			"CAPTCHA indirilemedi: BTK resim yerine text/html", 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			server := &captchaServer{answer: c.answer}
			useTransport(t, server)
			result := queryWithRetry("open.example.com", "test-key")
			assertContains(t, "error", result.Error, c.wantError)
			if server.downloads != c.wantDownloads {
				t.Errorf("downloads = %d, want %d", server.downloads, c.wantDownloads)
			}
		})
	}
}
