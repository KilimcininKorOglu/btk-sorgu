package main

import (
	"net/http"
	"strings"
	"testing"
)

// The last label is a word or the ASCII form of an internationalized one (RFC 5890). A
// label has at most 63 characters (RFC 1035).
func TestIsValidDomain(t *testing.T) {
	cases := map[string]bool{
		"example.com":                            true,
		"a-b.example.com":                        true,
		"xn--e1afmkfd.xn--p1ai":                  true,
		"example.XN--P1AI":                       true,
		"example.xn--" + strings.Repeat("a", 59): true,
		"example.xn--" + strings.Repeat("a", 60): false,
		"example.xn--":                           false,
		"example.xn--p1ai-":                      false,
		"example.p1ai":                           false,
		"192.0.2.1":                              false,
		"example":                                false,
		"-a.example.com":                         false,
		"a b.example.com":                        false,
		"":                                       false,
	}
	for domain, want := range cases {
		if got := isValidDomain(domain); got != want {
			t.Errorf("isValidDomain(%q) = %v, want %v", domain, got, want)
		}
	}
}

func TestParseHTMLReadsDecisions(t *testing.T) {
	adminText := "blocked.example.com, 01/02/2025 tarihli ve 490.05.01.2025.-772086 sayılı " +
		"Bilgi Teknolojileri ve İletişim Kurumu kararıyla erişime engellenmiştir."
	unknownText := "blocked.example.com erişime engellenmiştir."
	cases := []struct {
		name string
		text string
		want QueryResult
	}{
		{"court decision", blockedText, QueryResult{
			Status: true, EngelliMi: true, TurkceAciklama: blockedText,
			KararTarihi: "09/10/2024", KararNumarasi: "2024/12907 D. İş",
			DosyaNumarasi: "2024/12907", DosyaTuru: "D. İş", Mahkeme: "Ankara 1. Sulh Ceza Hakimliği",
		}},
		{"administrative decision", adminText, QueryResult{
			Status: true, EngelliMi: true, TurkceAciklama: adminText,
			KararTarihi: "01/02/2025", KararNumarasi: "490.05.01.2025.-772086",
			DosyaNumarasi: "490.05.01.2025.-772086", DosyaTuru: "İdari Karar",
			Mahkeme: "Bilgi Teknolojileri ve İletişim Kurumu",
		}},
		{"blocked without details", unknownText, QueryResult{
			Status: true, EngelliMi: true, TurkceAciklama: unknownText,
		}},
		{"accessible", accessibleText, QueryResult{
			Status: true, TurkceAciklama: "Bu site hakkında herhangi bir engel kararı bulunmamaktadır.",
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parseHTML(btkPage(c.text)); got != c.want {
				t.Errorf("result = %+v, want %+v", got, c.want)
			}
		})
	}
}

// The text equals what a browser shows, so markup in the page loses no decision details.
func TestParseHTMLReadsTextLikeBrowser(t *testing.T) {
	cases := map[string]string{
		"Bilgi &amp; Kurum":                         "Bilgi & Kurum",
		"Ankara 1. Sulh<br/>Ceza Hakimli&#287;i":    "Ankara 1. Sulh Ceza Hakimliği",
		"Ankara 1. Sulh\r\n\t Ceza Hakimliği":       "Ankara 1. Sulh Ceza Hakimliği",
		"<b>Anka</b>ra 1. Sulh&nbsp;Ceza Hakimliği": "Ankara 1. Sulh Ceza Hakimliği",
		"Ankara &#27;]52;c;QQ==&#7; Mahkemesi":      "Ankara ]52;c;QQ== Mahkemesi",
	}
	for source, want := range cases {
		got := parseHTML(btkPage("x.example.com, 09/10/2024 tarihli ve 2024/12907 D. &#304;ş sayılı " +
			source + "<br>kararıyla erişime engellenmi&#351;tir."))
		if !got.EngelliMi || got.KararTarihi != "09/10/2024" || got.Mahkeme != want {
			t.Errorf("%q: result = %+v, want court %q", source, got, want)
		}
	}
}

// An unknown page must be a failure, because "accessible" would be a false answer.
func TestParseHTMLRejectsUnknownPage(t *testing.T) {
	got := parseHTML("<html>maintenance</html>")
	if got.Status || got.Error == "" {
		t.Errorf("result = %+v, want a failure with an error", got)
	}
}

// A text that is neither a block nor a known no-block message is a failure that shows the
// text of BTK, because "accessible" could be a false answer.
func TestParseHTMLRejectsUnknownText(t *testing.T) {
	cases := map[string]string{
		"yazi2_2": "Sorgu şu anda yapılamıyor, lütfen daha sonra tekrar deneyiniz.",
		"yazi3_1": "x.example.com has been blocked by the decision",
	}
	for class, text := range cases {
		got := parseHTML(`<span class="` + class + `">` + text + `</span>`)
		if got.Status {
			t.Errorf("%s: result = %+v, want a failure", class, got)
		}
		assertContains(t, "error", got.Error, text)
	}
}

func TestParseHTMLKnowsNoBlockMessages(t *testing.T) {
	for _, text := range []string{
		"x.example.com hakkında herhangi bir idari karar bulunmamaktadır.",
		"x.example.com hakkında Herhangi bir yargı kararı bulunmamaktadır.",
		"x.example.com için engelleme kararı bulunmamaktadır.",
	} {
		if got := parseHTML(btkPage(text)); !got.Status || got.EngelliMi {
			t.Errorf("%q: result = %+v, want accessible", text, got)
		}
	}
}

type fixedResponse struct {
	code int
	body string
}

func (f fixedResponse) RoundTrip(*http.Request) (*http.Response, error) {
	return fakeResponse(f.code, f.body), nil
}

func TestSolveCaptchaChecksGeminiAnswer(t *testing.T) {
	previous := client
	t.Cleanup(func() { client = previous })
	cases := []struct {
		name      string
		code      int
		body      string
		want      string
		wantError string
	}{
		{"code with noise", 200, geminiAnswer(" aB-c 12\n", "STOP"), "aBc12", ""},
		{"six characters", 200, geminiAnswer("abc123", "STOP"), "abc123", ""},
		{"too short", 200, geminiAnswer("ab12", "STOP"), "", "geçersiz CAPTCHA çıktısı"},
		{"too long", 200, geminiAnswer("abc1234", "STOP"), "", "geçersiz CAPTCHA çıktısı"},
		{"cut answer", 200, geminiAnswer("abc12", "MAX_TOKENS"), "", "MAX_TOKENS"},
		{"safety filter", 200, `{"promptFeedback":{"blockReason":"SAFETY"}}`, "", "SAFETY"},
		{"no candidate", 200, `{}`, "", "boş yanıt"},
		{"no text", 200, `{"candidates":[{"finishReason":"STOP"}]}`, "", "metin yanıtı vermedi"},
		{"not JSON", 200, `<html>`, "", "invalid character"},
		{"quota", 429, "", "", "kota aşıldı"},
		{"wrong key", 401, "", "", "yetkilendirme hatası"},
		{"forbidden key", 403, "", "", "yetkilendirme hatası"},
		{"invalid key", 400, `{"error":{"code":400,"details":[{"reason":"API_KEY_INVALID"}]}}`, "", "Gemini API anahtarı geçersiz"},
		{"other bad request", 400, `{"error":{"code":400}}`, "", "HTTP 400"},
		{"server error", 500, "", "", "HTTP 500"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client = &http.Client{Transport: fixedResponse{c.code, c.body}}
			got, err := solveCaptchaWithGemini([]byte("image"), "test-key")
			if got != c.want {
				t.Errorf("code = %q, want %q", got, c.want)
			}
			assertError(t, err, c.wantError)
		})
	}
}

// assertError checks that err contains want, or that err is nil when want is empty.
func assertError(t *testing.T, err error, want string) {
	t.Helper()
	if want == "" {
		if err != nil {
			t.Errorf("error = %v, want none", err)
		}
		return
	}
	if err == nil {
		t.Errorf("error = nil, want one with %q", want)
		return
	}
	assertContains(t, "error", err.Error(), want)
}
