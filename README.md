# BTK Site Sorgulama Aracı v3.1.1

Bir web sitesinin Türkiye'de erişime engellenip engellenmediğini sorgulayan Go aracı. Bilgiyi Siber Güvenlik Başkanlığı'nın [Site Bilgileri ve Karar Sorgu Sayfası](https://internet.siberguvenlik.gov.tr/sitesorgu/)'ndan alır ve sayfadaki CAPTCHA'yı Google Gemini ile çözer.

Sorgu sayfası daha önce BTK'nın sitesindeydi. 3.0.9 ve daha eski sürümler eski adresi kullandığı için artık sorgu yapamaz.

**Özellikler:**

- Klavyeyle kullanılan terminal arayüzü (TUI) ve komut satırı (CLI) modu
- Tek site, birden fazla site veya dosyadan liste sorgulama
- Mahkeme kararlarının ve idari kararların tarihi, numarası ve kararı veren kurum
- JSON çıktısı
- TUI'da kayıtlı sorgu geçmişi ve geçmişteki siteyi yeniden sorgulama
- CAPTCHA hatasında otomatik yeniden deneme (toplam 3 deneme)

---

## Kurulum

Programı çalıştırmak için bir Gemini API anahtarı gerekir. Programı hazır dosya olarak indirebilir veya kaynak koddan derleyebilirsiniz.

### Hazır Dosyayı İndirme

[Releases](https://github.com/KilimcininKorOglu/btk-sorgu/releases/latest) sayfasından sisteminize uygun dosyayı indirin:

| Sistem  | İşlemci       | Dosya                         |
|---------|---------------|-------------------------------|
| Windows | x64           | `btk-sorgu-windows-amd64.exe` |
| Windows | ARM64         | `btk-sorgu-windows-arm64.exe` |
| Linux   | x64           | `btk-sorgu-linux-amd64`       |
| Linux   | ARM64         | `btk-sorgu-linux-arm64`       |
| macOS   | Intel         | `btk-sorgu-darwin-amd64`      |
| macOS   | Apple Silicon | `btk-sorgu-darwin-arm64`      |

Linux ve macOS'ta dosyaya çalıştırma izni verin:

```bash
chmod +x btk-sorgu-linux-amd64
```

`checksums.txt` dosyası, indirdiğiniz dosyayı doğrulamak için SHA-256 değerlerini içerir.

### Kaynak Koddan Derleme

Go 1.26.12 veya daha yeni bir sürüm ve GNU Make gerekir. Windows'ta komutları Git Bash içinde çalıştırın.

```bash
git clone https://github.com/KilimcininKorOglu/btk-sorgu.git
cd btk-sorgu
```

| Komut            | Derlediği sistem     | Çıktı                                                           |
|------------------|----------------------|-----------------------------------------------------------------|
| `make build`     | Kullandığınız sistem | `bin/btk-sorgu_<sistem>_<işlemci>`, Windows'ta `.exe` ile biter |
| `make build-all` | Tüm sistemler        | `dist/` klasöründe altı dosya                                   |

`make licenses` komutu, kütüphanelerin lisans metinlerini `dist/THIRD_PARTY_LICENSES.txt` dosyasında toplar.

Bu belgedeki örneklerde programın adı `btk-sorgu` olarak geçer. Kendi dosyanızın adını ve yolunu yazın, örneğin `./btk-sorgu-linux-amd64`.

---

## Ayarlar

### Gemini API Anahtarı Alma

1. [Google AI Studio](https://aistudio.google.com/app/apikey) adresini açın.
2. Google hesabınızla giriş yapın.
3. Yeni bir API anahtarı oluşturun ve kopyalayın.

### `.env` Dosyası

Programı çalıştırdığınız klasörde `.env` adlı bir dosya oluşturun. Kaynak kodu indirdiyseniz `.env.example` dosyasını `.env` adıyla kopyalayabilirsiniz.

```env
GEMINI_API_KEY=your_api_key_here
```

Program `.env` dosyasını kendi bulunduğu klasörde değil, çalıştırıldığı klasörde arar. Windows'ta exe dosyasına çift tıklarsanız bu iki klasör aynıdır.

### Sistem Ortam Değişkeni

Anahtarı `.env` yerine ortam değişkeni olarak da verebilirsiniz. Aynı değişken iki yerde de varsa sistemdeki değer geçerlidir.

```bash
# Linux ve macOS
export GEMINI_API_KEY=your_api_key_here
```

```powershell
# Windows PowerShell
$env:GEMINI_API_KEY="your_api_key_here"
```

```cmd
:: Windows CMD
set GEMINI_API_KEY=your_api_key_here
```

### Değişkenler

| Değişken         | Zorunlu | Varsayılan              | Açıklama                                |
|------------------|---------|-------------------------|-----------------------------------------|
| `GEMINI_API_KEY` | Evet    | -                       | Gemini API anahtarı                     |
| `GEMINI_MODEL`   | Hayır   | `gemini-3.5-flash-lite` | CAPTCHA'yı çözen Gemini modeli          |
| `USER_AGENT`     | Hayır   | Chrome 120              | Sorgu sayfasına gönderilen `User-Agent` |

Program `.env` dosyasından yalnızca bu üç değişkeni okur. Proxy kullanıyorsanız `HTTPS_PROXY` değişkenini sistem ortamında tanımlayın.

---

## Kullanım

### TUI Modu

Programı seçenek vermeden çalıştırın veya Windows'ta exe dosyasına çift tıklayın:

```bash
btk-sorgu
```

Site adını yazıp `Enter` tuşuna basın.

| Tuş      | Ekran         | İşlev                                          |
|----------|---------------|------------------------------------------------|
| `Enter`  | Giriş         | Yazılan siteyi sorgular                        |
| `Enter`  | Geçmiş        | Seçili siteyi yeniden sorgular                 |
| `Enter`  | Sonuç         | Yeni sorgu için giriş ekranını açar            |
| `Tab`    | Giriş, geçmiş | Giriş kutusu ile geçmiş tablosu arasında geçer |
| `↑` `↓`  | Geçmiş        | Tabloda gezinir                                |
| `Ctrl+D` | Giriş, geçmiş | Geçmişi siler                                  |
| `Esc`    | Geçmiş, sonuç | Giriş ekranına döner                           |
| `Q`      | Geçmiş, sonuç | Programdan çıkar                               |
| `Ctrl+C` | Tüm ekranlar  | Programdan çıkar                               |

Başarılı sorgular, programı çalıştırdığınız klasördeki `history.json` dosyasına kaydedilir. Program okuyamadığı bir geçmiş dosyasını silmez, ilk kayıtta `history.json.unreadable-<zaman>~` adıyla saklar.

### CLI Modu

```bash
# Tek site
btk-sorgu discord.com

# Birden fazla site
btk-sorgu discord.com twitter.com google.com

# Dosyadan liste
btk-sorgu --liste sites.txt

# JSON çıktısını dosyaya kaydetme
btk-sorgu --json discord.com > sonuc.json
```

| Seçenek           | Açıklama                     |
|-------------------|------------------------------|
| `--liste <dosya>` | Site listesini dosyadan okur |
| `--json`          | Sonuçları JSON olarak yazar  |
| `--tui`           | TUI modunu açar              |
| `--version`, `-v` | Sürümü gösterir              |
| `--help`, `-h`    | Yardımı gösterir             |

Seçenekleri site adlarından önce veya sonra yazabilirsiniz. `--liste` ile birlikte site adı da verebilirsiniz.

### Liste Dosyası

Her satıra bir site yazın. Program boş satırları ve `#` ile başlayan satırları atlar.

```text
# Sosyal medya
discord.com
twitter.com

google.com
```

### Çıkış Kodu

| Kod | Anlamı                                                                                 |
|-----|----------------------------------------------------------------------------------------|
| `0` | En az bir sorgu başarılı                                                               |
| `1` | Hiçbir sorgu başarılı değil, seçenekler yanlış, dosya okunamıyor veya API anahtarı yok |

---

## Örnek Çıktılar

### Engellenmiş Site

```text
════════════════════════════════════════════════════════════
Domain: discord.com
Sorgu Süresi: 2.04s
════════════════════════════════════════════════════════════
Durum: ENGELLİ
────────────────────────────────────────────────────────────
Karar Tarihi: 09/10/2024
Dosya Numarası: 2024/12907
Dosya Türü: D. İş
Mahkeme: Ankara 1. Sulh Ceza Hakimliği
────────────────────────────────────────────────────────────

Türkçe Açıklama:
   discord.com, 09/10/2024 tarihli ve 2024/12907 D. İş sayılı Ankara 1. Sulh Ceza Hakimliği kararıyla erişime engellenmiştir.

English Description:
   discord.com has been blocked by the decision dated 09/10/2024 and numbered 2024/12907 D. İş of Ankara 1. Sulh Ceza Hakimliği.
════════════════════════════════════════════════════════════
```

### Erişilebilir Site

```text
════════════════════════════════════════════════════════════
Domain: google.com
Sorgu Süresi: 1.86s
════════════════════════════════════════════════════════════
Durum: ERİŞİLEBİLİR
────────────────────────────────────────────────────────────
Bu site hakkında herhangi bir engel kararı bulunmamaktadır.
════════════════════════════════════════════════════════════
```

### JSON

Program her site için ayrı bir JSON nesnesi yazar. Birden fazla site sorgularsanız çıktı bir JSON dizisi değil, art arda gelen nesnelerdir. `jq` bu biçimi doğrudan okur.

```json
{
  "domain": "discord.com",
  "timestamp": "2026-12-28T17:50:55Z",
  "status": true,
  "queryDuration": 2394,
  "queryDurationFormatted": "2.39s",
  "engelliMi": true,
  "kararTarihi": "09/10/2024",
  "kararNumarasi": "2024/12907 D. İş",
  "dosyaNumarasi": "2024/12907",
  "dosyaTuru": "D. İş",
  "mahkeme": "Ankara 1. Sulh Ceza Hakimliği",
  "turkceAciklama": "discord.com, 09/10/2024 tarihli ve 2024/12907 D. İş sayılı Ankara 1. Sulh Ceza Hakimliği kararıyla erişime engellenmiştir.",
  "ingilizceAciklama": "discord.com has been blocked by the decision dated 09/10/2024 and numbered 2024/12907 D. İş of Ankara 1. Sulh Ceza Hakimliği."
}
```

`status`, sorgunun başarılı olup olmadığını gösterir. `engelliMi` değerini yalnızca `status` `true` ise kullanın. Başarısız sorguda nedeni `error` alanı açıklar:

```json
{
  "domain": "example.com",
  "timestamp": "2026-12-28T17:50:52Z",
  "status": false,
  "engelliMi": false,
  "error": "CAPTCHA kodu hatalı"
}
```

---

## Sorun Giderme

| Mesaj                                                                        | Çözüm                                                                                                           |
|------------------------------------------------------------------------------|-----------------------------------------------------------------------------------------------------------------|
| `GEMINI_API_KEY ayarlanmamış`                                                | `.env` dosyasını programı çalıştırdığınız klasörde oluşturun veya ortam değişkenini tanımlayın.                 |
| `Gemini API anahtarı geçersiz`, `Gemini API yetkilendirme hatası`            | `GEMINI_API_KEY` değerini kontrol edin. Listenin kalanı sorgulanmaz.                                            |
| `Gemini API kota aşıldı`                                                     | Gemini kullanım sınırınız doldu, daha sonra yeniden deneyin. Listenin kalanı `sorgulanmadı` olarak görünür.     |
| `CAPTCHA kodu hatalı`, `geçersiz CAPTCHA çıktısı`, `CAPTCHA indirilemedi`    | Program 3 kez denedi ve başarılı olamadı. Sorguyu yeniden başlatın.                                             |
| `sorgu sayfasının istek sınırı aşıldı`                                       | Kısa sürede çok fazla sorgu yapıldı. Bir süre bekleyin.                                                         |
| `session başlatılamadı`                                                      | İnternet bağlantınızı kontrol edin. Sorgu sayfası geçici olarak kapalı da olabilir.                             |
| `no such host`                                                               | Program eski sorgu adresini kullanıyor olabilir. Son sürümü indirin.                                            |
| `context deadline exceeded`                                                  | 30 saniye içinde yanıt gelmedi. Sorguyu yeniden başlatın.                                                       |
| `sorgu sayfasının yanıtı tanınamadı`, `sorgu sayfasının yanıtı anlaşılamadı` | Sorgu sayfası değişmiş veya geçici bir mesaj göstermiş olabilir. Program bu durumda siteyi erişilebilir saymaz. |

---

## Nasıl Çalışır?

1. Program sorgu sayfasını açar ve session cookie'lerini alır.
2. Bu session'a ait CAPTCHA resmini indirir.
3. Resmi Gemini API'ye gönderir ve kodu alır.
4. Site adını ve kodu sorgu formuyla gönderir.
5. Yanıttaki karar metnini okur ve tarih, numara, mahkeme gibi bilgileri ayırır.

Sorguladığınız site adı yalnızca sorgu sayfasına gönderilir. Gemini API'ye yalnızca CAPTCHA resmi ve kısa bir komut gider.

Her deneme bir Gemini API isteği kullanır. Ücretsiz kullanımın sınırları modele göre değişir: [Gemini API rate limits](https://ai.google.dev/gemini-api/docs/rate-limits).

---

## Geliştirme

| Komut            | İşlev                                                      |
|------------------|------------------------------------------------------------|
| `make run`       | Derler ve TUI modunu açar                                  |
| `make test`      | Testleri çalıştırır, testler ağ bağlantısı kullanmaz       |
| `make test-race` | Testleri race detector ile çalıştırır                      |
| `make lint`      | Kodu biçimlendirir ve denetler, `golangci-lint` v2 gerekir |
| `make clean`     | Derleme çıktılarını siler                                  |

| Dosya                | İçerik                                                  |
|----------------------|---------------------------------------------------------|
| `main.go`            | Ayarlar, sorgu, CAPTCHA çözümü, sayfa okuma ve CLI modu |
| `tui.go`             | TUI modu ve sorgu geçmişi                               |
| `*_test.go`          | Testler                                                 |
| `Makefile`           | Derleme, test ve denetim komutları                      |
| `.env.example`       | Örnek ayar dosyası                                      |
| `.github/workflows/` | Release ve temizlik için GitHub Actions dosyaları       |
| `CHANGELOG.md`       | Sürümlerdeki değişiklikler                              |

TUI, [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Bubbles](https://github.com/charmbracelet/bubbles) ve [Lip Gloss](https://github.com/charmbracelet/lipgloss) kütüphanelerini kullanır.

---

## Yasal Uyarı

Bu araç yalnızca **eğitim ve bilgilendirme** amaçlıdır. Sorgu sayfasının kullanım koşullarına uyun ve aşırı sorgulama yapmayın.

## Lisans

Bu proje [MIT lisansı](LICENSE) ile yayımlanır. Programın içindeki kütüphanelerin lisans metinleri, 3.1.1'den sonraki sürümlerde release dosyaları arasındaki `THIRD_PARTY_LICENSES.txt` dosyasındadır.
