package main

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
)

// sessionServer answers the first page of a session with body. Any other request fails,
// because a query without a session must stop there.
type sessionServer struct {
	body io.ReadCloser
}

func (s sessionServer) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet || req.URL.Path != "/sitesorgu/" {
		return nil, errors.New("request after a failed session")
	}
	response := fakeResponse(http.StatusOK, "")
	response.Body = s.body
	return response, nil
}

type failingCloser struct {
	io.Reader
}

func (failingCloser) Close() error {
	return errors.New("connection reset")
}

// An answer that breaks off is an error of the session, not a reason to continue.
func TestBrokenSessionAnswerIsReported(t *testing.T) {
	cases := []struct {
		name string
		body io.ReadCloser
		want string
	}{
		{"read", io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF)), "unexpected EOF"},
		{"close", failingCloser{strings.NewReader("session")}, "connection reset"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			useTransport(t, sessionServer{c.body})
			result := queryWithRetry("open.example.com", "test-key")
			if result.Status {
				t.Error("the query succeeded without a session")
			}
			assertContains(t, "error", result.Error, c.want)
		})
	}
}
