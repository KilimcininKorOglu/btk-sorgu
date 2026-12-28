package main

import (
	"os"
	"testing"
)

// loadEnvContent loads a .env file with the given content. The variable GEMINI_MODEL
// holds initial before the load and gets its old value back after the test.
func loadEnvContent(t *testing.T, initial, content string) string {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("GEMINI_MODEL", initial)
	if err := os.WriteFile(".env", []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	loadEnvFile()
	return os.Getenv("GEMINI_MODEL")
}

func TestLoadEnvFile(t *testing.T) {
	cases := []struct {
		name    string
		initial string
		content string
		want    string
	}{
		{"plain value", "", "GEMINI_MODEL=model-a\n", "model-a"},
		{"spaces around", "", "  GEMINI_MODEL = model-a  \n", "model-a"},
		{"double quotes", "", "GEMINI_MODEL=\"model-a\"\n", "model-a"},
		{"single quotes", "", "GEMINI_MODEL='model-a'\n", "model-a"},
		{"equals sign in value", "", "GEMINI_MODEL=a=b\n", "a=b"},
		{"comment and line without value", "", "#GEMINI_MODEL=x\nGEMINI_MODEL\n", ""},
		{"environment wins", "from-env", "GEMINI_MODEL=model-a\n", "from-env"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := loadEnvContent(t, c.initial, c.content); got != c.want {
				t.Errorf("GEMINI_MODEL = %q, want %q", got, c.want)
			}
		})
	}
}

// The directory can belong to somebody else, so its .env must not set variables that Go
// itself reads, such as the proxy of all requests.
func TestLoadEnvFileIgnoresForeignVariables(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "")
	model := loadEnvContent(t, "", "HTTPS_PROXY=http://proxy.example.com:8080\nGEMINI_MODEL=model-a\n")
	if model != "model-a" {
		t.Errorf("GEMINI_MODEL = %q, want model-a", model)
	}
	if proxy := os.Getenv("HTTPS_PROXY"); proxy != "" {
		t.Errorf("HTTPS_PROXY = %q, want it unchanged", proxy)
	}
}

// A broken .env file must not stop the program.
func TestLoadEnvFileSurvivesLoneQuote(t *testing.T) {
	for _, quote := range []string{`"`, `'`} {
		if got := loadEnvContent(t, "", "GEMINI_MODEL="+quote+"\n"); got != quote {
			t.Errorf("GEMINI_MODEL = %q, want %q", got, quote)
		}
	}
}
