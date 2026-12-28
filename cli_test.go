package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const testKey = "GEMINI_API_KEY=test-key"

type programRun struct {
	stdout string
	stderr string
	code   int
}

// runProgram starts the program in dir with only the given environment variables.
func runProgram(t *testing.T, dir string, env []string, args ...string) programRun {
	t.Helper()
	var stdout, stderr strings.Builder
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir = dir
	cmd.Env = append([]string{envRunMain + "=1"}, env...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return programRun{stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()}
}

func assertContains(t *testing.T, name, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("%s = %q, want it to contain %q", name, text, part)
		}
	}
}

// decodeResults reads the JSON objects that the program prints one after the other.
func decodeResults(t *testing.T, output string) []QueryResult {
	t.Helper()
	var results []QueryResult
	decoder := json.NewDecoder(strings.NewReader(output))
	for {
		var result QueryResult
		err := decoder.Decode(&result)
		if errors.Is(err, io.EOF) {
			return results
		}
		if err != nil {
			t.Fatalf("output %q is not JSON: %v", output, err)
		}
		results = append(results, result)
	}
}

func TestVersionAndHelpNeedNoKey(t *testing.T) {
	for _, flag := range []string{"--version", "-v"} {
		run := runProgram(t, t.TempDir(), nil, flag)
		if run.code != 0 || strings.TrimSpace(run.stdout) != "BTK Site Sorgulama Aracı v"+Version {
			t.Errorf("%s: %+v, want the version and exit code 0", flag, run)
		}
	}
	for _, flag := range []string{"--help", "-h"} {
		run := runProgram(t, t.TempDir(), nil, flag)
		if run.code != 0 {
			t.Errorf("%s: exit code = %d, want 0", flag, run.code)
		}
		assertContains(t, "help", run.stdout, "--liste", "--json", "--tui", "GEMINI_API_KEY")
	}
}

// Wrong use ends with exit code 1. The message goes to stderr, or to stdout as one JSON
// object with --json.
func TestWrongUseFails(t *testing.T) {
	cases := []struct {
		name    string
		env     []string
		args    []string
		message string
	}{
		{"no key", nil, []string{"open.example.com"}, "GEMINI_API_KEY ayarlanmamış"},
		{"control character in key", []string{"GEMINI_API_KEY=te\x01st"}, []string{"open.example.com"},
			"GEMINI_API_KEY geçersiz karakter içeriyor"},
		{"control character in user agent", []string{testKey, "USER_AGENT=a\x1bb"}, []string{"open.example.com"},
			"USER_AGENT geçersiz karakter içeriyor"},
		{"unknown option", []string{testKey}, []string{"--bogus", "open.example.com"}, "Bilinmeyen seçenek: -bogus"},
		{"option without value", []string{testKey}, []string{"--liste"}, "Seçeneğin değeri eksik: -liste"},
		{"option with wrong value", []string{testKey}, []string{"--tui=x"}, `Geçersiz seçenek değeri: "x"`},
		{"missing list file", []string{testKey}, []string{"--liste", "missing.txt"}, "Dosya okunamadı"},
		{"only invalid domains", []string{testKey}, []string{"not_a_domain"}, "Geçerli domain bulunamadı"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			run := runProgram(t, t.TempDir(), c.env, c.args...)
			if run.code != 1 {
				t.Errorf("exit code = %d, want 1", run.code)
			}
			assertContains(t, "stderr", run.stderr, c.message)
		})
		t.Run(c.name+" json", func(t *testing.T) {
			run := runProgram(t, t.TempDir(), c.env, append([]string{"--json"}, c.args...)...)
			assertJSONFailure(t, run, c.message)
		})
	}
	t.Run("json after unknown option", func(t *testing.T) {
		run := runProgram(t, t.TempDir(), []string{testKey}, "--bogus", "--json", "open.example.com")
		assertJSONFailure(t, run, "Bilinmeyen seçenek: -bogus")
	})
	t.Run("no domain json", func(t *testing.T) {
		run := runProgram(t, t.TempDir(), []string{testKey}, "--json")
		assertJSONFailure(t, run, "Sorgulanacak domain belirtilmedi")
	})
}

func assertJSONFailure(t *testing.T, run programRun, message string) {
	t.Helper()
	if run.code != 1 {
		t.Errorf("exit code = %d, want 1", run.code)
	}
	results := decodeResults(t, run.stdout)
	if len(results) != 1 || results[0].Status {
		t.Fatalf("results = %+v, want one failure", results)
	}
	assertContains(t, "error", results[0].Error, message)
}

func TestTextOutputShowsDecisionAndSummary(t *testing.T) {
	t.Parallel()
	run := runProgram(t, t.TempDir(), []string{testKey},
		"blocked.example.com", "bad_domain", "open.example.com", "broken.example.com")

	if run.code != 0 {
		t.Errorf("exit code = %d, want 0", run.code)
	}
	assertContains(t, "stdout", run.stdout,
		`Geçersiz domain atlandı: "bad_domain"`,
		"ENGELLİ", "09/10/2024", "2024/12907", "Ankara 1. Sulh Ceza Hakimliği",
		"ERİŞİLEBİLİR",
		"Engelli: 1", "Erişilebilir: 1", "Hatalı: 1")
	assertContains(t, "stderr", run.stderr, "broken.example.com")
}

func TestListFileAndArgumentsPrintOneJSONObjectEach(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	list := "# comment\n\nblocked.example.com\n"
	if err := os.WriteFile(filepath.Join(dir, "sites.txt"), []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}

	run := runProgram(t, dir, []string{testKey}, "--json", "--liste", "sites.txt", "open.example.com")

	results := decodeResults(t, run.stdout)
	if len(results) != 2 {
		t.Fatalf("results = %+v, want 2", results)
	}
	if results[0].Domain != "blocked.example.com" || !results[0].EngelliMi {
		t.Errorf("first result = %+v, want blocked.example.com blocked", results[0])
	}
	if results[1].Domain != "open.example.com" || !results[1].Status || results[1].EngelliMi {
		t.Errorf("second result = %+v, want open.example.com accessible", results[1])
	}
}

// An option has the same effect after a domain as before it.
func TestOptionsMayFollowDomains(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sites.txt"), []byte("blocked.example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := runProgram(t, dir, []string{testKey}, "open.example.com", "--liste", "sites.txt", "other.example.com", "--json")
	want := "blocked.example.com ok, open.example.com ok, other.example.com ok"
	if got := outcomes(decodeResults(t, run.stdout)); got != want {
		t.Errorf("results = %q, want %q", got, want)
	}
}

// outcomes lists the results in order, each as "domain ok" or "domain failed".
func outcomes(results []QueryResult) string {
	var lines []string
	for _, result := range results {
		outcome := "ok"
		if !result.Status {
			outcome = "failed"
		}
		lines = append(lines, result.Domain+" "+outcome)
	}
	return strings.Join(lines, ", ")
}

// --json prints one object per domain in the order of the input, also for an invalid one.
func TestJSONReportsInvalidDomain(t *testing.T) {
	t.Parallel()
	run := runProgram(t, t.TempDir(), []string{testKey}, "--json", "bad_domain", "open.example.com")
	results := decodeResults(t, run.stdout)
	if got, want := outcomes(results), "bad_domain failed, open.example.com ok"; got != want {
		t.Fatalf("results = %q, want %q", got, want)
	}
	assertContains(t, "error", results[0].Error, "Geçersiz domain")
}

// The README promises 3 attempts. Only a CAPTCHA failure is worth a new attempt.
func TestRetryOnlyAfterCaptchaFailure(t *testing.T) {
	cases := []struct {
		name      string
		env       string
		wantError string
	}{
		{"third attempt succeeds", envCaptchaFailures + "=2", ""},
		{"three failures are final", envCaptchaFailures + "=3", "CAPTCHA kodu hatalı"},
		{"quota failure is final", envGeminiFailures + "=1", "Gemini API kota aşıldı"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			run := runProgram(t, t.TempDir(), []string{testKey, c.env}, "--json", "open.example.com")
			results := decodeResults(t, run.stdout)
			if len(results) != 1 {
				t.Fatalf("results = %+v, want 1", results)
			}
			if results[0].Error != c.wantError || results[0].Status != (c.wantError == "") {
				t.Errorf("result = %+v, want error %q", results[0], c.wantError)
			}
		})
	}
}

// The line about a new attempt names the reason and the number of that attempt.
func TestRetryLineShowsReasonAndNumber(t *testing.T) {
	run := runProgram(t, t.TempDir(), []string{testKey, envCaptchaFailures + "=2"}, "open.example.com")
	assertContains(t, "stdout", run.stdout,
		"CAPTCHA kodu hatalı, yeniden deneniyor (2/3)",
		"CAPTCHA kodu hatalı, yeniden deneniyor (3/3)")
}

// An exhausted quota or a rejected key fails every later request too. The run stops
// there and names each domain that it did not query.
func TestListStopsWhenGeminiRefuses(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		status    string
		wantError string
	}{
		{"quota", "429", "Gemini API kota aşıldı"},
		{"rejected key", "403", "Gemini API yetkilendirme hatası"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env := []string{testKey, envGeminiFailures + "=1", envGeminiStatus + "=" + c.status}
			run := runProgram(t, t.TempDir(), env, "--json", "a.example.com", "b.example.com", "bad_domain")
			results := decodeResults(t, run.stdout)
			if got, want := outcomes(results), "a.example.com failed, b.example.com failed, bad_domain failed"; got != want {
				t.Fatalf("results = %q, want %q", got, want)
			}
			if results[0].Error != c.wantError {
				t.Errorf("first error = %q, want %q", results[0].Error, c.wantError)
			}
			assertContains(t, "second error", results[1].Error, "sorgulanmadı", c.wantError)
			assertContains(t, "third error", results[2].Error, "Geçersiz domain")
		})
	}
}

// A script sees a complete failure in the exit code. One success is enough for code 0.
func TestExitCodeShowsCompleteFailure(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"broken.example.com"},
		{"--json", "broken.example.com", "bad_domain"},
	} {
		if run := runProgram(t, t.TempDir(), []string{testKey}, args...); run.code != 1 {
			t.Errorf("%v: exit code = %d, want 1", args, run.code)
		}
	}
	args := []string{"--json", "broken.example.com", "open.example.com"}
	if run := runProgram(t, t.TempDir(), []string{testKey}, args...); run.code != 0 {
		t.Errorf("%v: exit code = %d, want 0", args, run.code)
	}
}

// A downloaded list must not send commands to the terminal, such as OSC 52, which writes
// to the clipboard.
func TestSkippedDomainSendsNoControlSequence(t *testing.T) {
	dir := t.TempDir()
	list := "bad\x1b]52;c;QQ==\x07\nopen.example.com\n"
	if err := os.WriteFile(filepath.Join(dir, "sites.txt"), []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}
	run := runProgram(t, dir, []string{testKey}, "--liste", "sites.txt")
	assertContains(t, "stdout", run.stdout, `Geçersiz domain atlandı: "bad\x1b]52;c;QQ==\a"`)
	if strings.ContainsAny(run.stdout+run.stderr, "\x1b\x07") {
		t.Errorf("output = %q, want no control characters", run.stdout+run.stderr)
	}
}

// Windows editors can write a byte order mark at the start of a file. The first line
// counts like every other line.
func TestInputFilesMayStartWithByteOrderMark(t *testing.T) {
	t.Parallel()
	const bom = "\ufeff"
	files := map[string]string{
		".env":      bom + testKey + "\n",
		"sites.txt": bom + "blocked.example.com\nopen.example.com\n",
	}
	for name, content := range files {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			env, args := []string{testKey}, []string{"--json", "--liste", "sites.txt"}
			want := "blocked.example.com ok, open.example.com ok"
			if name == ".env" {
				env, args, want = nil, []string{"--json", "open.example.com"}, "open.example.com ok"
			}
			run := runProgram(t, dir, env, args...)
			if got := outcomes(decodeResults(t, run.stdout)); got != want {
				t.Errorf("results = %q, want %q", got, want)
			}
		})
	}
}

// The fake Gemini accepts only the model that GEMINI_MODEL names.
func TestModelComesFromEnvironment(t *testing.T) {
	run := runProgram(t, t.TempDir(), []string{testKey, "GEMINI_MODEL=model-a"}, "--json", "open.example.com")
	results := decodeResults(t, run.stdout)
	if got, want := outcomes(results), "open.example.com ok"; got != want {
		t.Errorf("results = %+v, want %q", results, want)
	}
}

// A shell keeps the carriage return of a file with Windows line ends in a variable.
func TestSpaceAroundEnvironmentValuesIsIgnored(t *testing.T) {
	env := []string{testKey + "\r", "GEMINI_MODEL= model-a\r", "USER_AGENT=agent\r"}
	run := runProgram(t, t.TempDir(), env, "--json", "open.example.com")
	results := decodeResults(t, run.stdout)
	if got, want := outcomes(results), "open.example.com ok"; got != want {
		t.Errorf("results = %+v, want %q", results, want)
	}
}

// The message about a missing key alone would hide that .env exists.
func TestUnreadableEnvFileIsReported(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(testKey+"\n"), 0o000); err != nil {
		t.Fatal(err)
	}
	run := runProgram(t, dir, nil, "open.example.com")
	assertContains(t, "stderr", run.stderr, ".env dosyası açılamadı", "permission denied")
}

// An environment variable cannot hold a NUL byte. The warning names the variable but never
// shows its value, because the value can be the key.
func TestUnusableEnvFileValueIsReported(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("GEMINI_API_KEY=secret\x00part\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := runProgram(t, dir, nil, "open.example.com")
	assertContains(t, "stderr", run.stderr, "Uyarı: .env", "GEMINI_API_KEY ayarlanamadı")
	if strings.Contains(run.stdout+run.stderr, "secret") {
		t.Errorf("output shows the value: %+v", run)
	}
}

func TestKeyComesFromEnvFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(testKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := runProgram(t, dir, nil, "--json", "open.example.com")
	if results := decodeResults(t, run.stdout); len(results) != 1 || !results[0].Status {
		t.Errorf("results = %+v, want one success", results)
	}
}
