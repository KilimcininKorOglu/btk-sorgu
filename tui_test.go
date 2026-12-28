package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// useBaseURL points the BTK requests at url until the test ends.
func useBaseURL(t *testing.T, url string) {
	t.Helper()
	previous := config.BaseURL
	config.BaseURL = url
	t.Cleanup(func() { config.BaseURL = previous })
}

// The TUI makes up to 3 attempts after a CAPTCHA failure, as the CLI does.
func TestTUIQueryRetriesAfterCaptchaFailure(t *testing.T) {
	cases := []struct {
		name      string
		failures  int
		wantError string
	}{
		{"third attempt succeeds", 2, ""},
		{"three failures are final", 3, "CAPTCHA kodu hatalı"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			useTransport(t, &fakeServices{captchaFailures: c.failures})
			msg := tuiModel{apiKey: "test-key"}.startQuery("blocked.example.com")()
			if failure, ok := msg.(queryErrorMsg); ok {
				assertError(t, failure.err, c.wantError)
				return
			}
			success, ok := msg.(queryResultMsg)
			if !ok || c.wantError != "" || !success.result.EngelliMi {
				t.Errorf("message = %+v, want error %q or a blocked site", msg, c.wantError)
			}
		})
	}
}

// A percent sign in an error message is text, not a format verb.
func TestStartQueryKeepsPercentSignInError(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	useBaseURL(t, server.URL+"/a%20b")

	msg := tuiModel{}.startQuery("example.com")()

	failure, ok := msg.(queryErrorMsg)
	if !ok {
		t.Fatalf("message type = %T, want queryErrorMsg", msg)
	}
	if !strings.Contains(failure.err.Error(), "/a%20b/") {
		t.Errorf("error = %q, want it to contain the unchanged URL path /a%%20b/", failure.err)
	}
}
