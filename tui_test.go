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
