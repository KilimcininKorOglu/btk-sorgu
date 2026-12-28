package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

// captureStdout returns what run writes to the standard output.
func captureStdout(t *testing.T, run func()) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stdout
	os.Stdout = writer
	run()
	os.Stdout = previous
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	return string(output)
}

// The TUI owns the terminal, so a query must not print progress lines into it.
func TestTUIQueryPrintsNothing(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	useBaseURL(t, server.URL)

	output := captureStdout(t, func() {
		tuiModel{}.startQuery("example.com")()
	})

	if output != "" {
		t.Errorf("stdout = %q, want it empty", output)
	}
}
