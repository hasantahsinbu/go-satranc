# MiniPro — Hata Ayıklama ve Test Planı (Go Satranç Platformu)

Bu dosya OpenCode ajanının **kontrol listesi**dir. Ortam: **Android telefon → Termux → proot-distro Ubuntu**. `scripts/minipro_calistir.sh` her görev için
**yeni bir OpenCode oturumu** açar (bağlam sıfırdan başlar), sıradaki işaretsiz görevi verir ve ajan
görevi bitirince kutuyu `[x]` yapar. Döngü tüm kutular işaretlenene kadar devam eder.

---

## Proje: go-satranc (bilinen yapı — ilk oturumda doğrula)

```
go-satranc/
├── .github/            mevcut CI/iş akışları → genişlet, silme
├── cmd/                çalıştırılabilir programlar (yük testi aracı buraya: cmd/loadtest)
├── internal/           asıl paketler (kural motoru, oyun, sunucu vb.)
├── data/               uygulama verisi → testler buraya YAZMAZ
├── docs/minipro/       bu planın promptları ve raporlar/
├── scripts/            minipro_calistir.sh
├── web/                ön yüz (gerekmedikçe dokunma)
├── main.go             package main (kökte)
├── main_test.go, main_p10_test.go, main_uci_test.go   mevcut testler → silme
├── Makefile            mevcut → hedefleri koru, ekle
├── errors.md           bilinen hatalar günlüğü → HER OTURUMDA OKU
├── go.mod              BAĞIMLILIK YOK (yalnızca standart kütüphane)
└── go-satranc          derlenmiş ikili dosya → commit'lenmez
```

**Projeye özel kurallar:**
- **`errors.md`'yi her oturumun başında oku.** Görevinle ilgili kayıtlı hataları önceliklendir. Düzelttiğin veya yeni
  bulduğun hataları `errors.md`'nin mevcut biçimine uyarak ekle/güncelle; mevcut kayıtları silme, "çözüldü (MINIPRO-N)" diye işaretle.
- **Bağımlılıksız kal.** Önce standart kütüphane. Bağımlılık eklemek yalnızca gerçekten zorunluysa ve raporda gerekçeli
  olmalı (tek beklenen aday: şifre özütü için golang.org/x/crypto, bkz. MINIPRO-8). `go install` ile kurulan araçlar
  (govulncheck, staticcheck, gosec, benchstat) go.mod'a girmez, serbesttir.
- **Derleme çıktısı.** Kökte `go build` çalıştırıp ikili dosya üretme; doğrulama için `go build ./...` yeterli.
  İkili gerekiyorsa `-o /tmp/...` kullan. `*.test`, `*.prof`, `cover.out` gibi dosyaları commit'leme.
- **main.go kökte `package main`.** Test edilebilirlik için küçük fonksiyon çıkarımları serbest; mantığı toptan
  internal/'a taşımak büyük refaktördür, yapma (gerekiyorsa raporda öner).
- **SD kart.** Proje harici SD kartta (exFAT/FUSE) olabilir: sembolik bağ oluşturma, çalıştırma iznine (chmod +x) güvenme,
  yalnızca büyük/küçük harf farkı olan dosya adları kullanma (dosya sistemi harf duyarsız olabilir), betikleri `bash x.sh` ile çalıştır.

## Ajan çalışma protokolü (HER OTURUMDA HARFİYEN UYGULA)

1. **Görevini belirle.** Sana verilen numaradaki (MINIPRO-N) görevi yap. Başka görevlerin kodlarına ve kutularına dokunma.
2. **Prompt dosyasını oku.** `docs/minipro/minipro_N.txt` dosyasını baştan sona, atlamadan oku. Asıl talimatlar oradadır.
3. **Önceki bağlamı yükle.** Önceki oturumların hafızası yok; bağlam yalnızca `docs/minipro/raporlar/` altındaki
   raporlardan ve `errors.md`'den gelir. İkisini de oku.
4. **Keşfet, varsayma.** `go.mod`, dizin yapısı ve mevcut testleri incele. Başlangıç durumunu kaydet:
   `go build ./...` ve `go test ./... -count=1` sonuçlarının özetini rapora yaz.
5. **Çalış.** Önce hatayı yeniden üreten başarısız testi yaz, sonra düzelt (regresyon testi şart).
6. **Doğrula.** Bitirmeden önce şunların hepsi geçmeli:
   - `go build ./...`
   - `go vet ./...`
   - `go test -short -count=1 ./...`
   - `MINIPRO_RACE=1` ise `go test -race -short ./...` (0 ise aşağıdaki yarış kuralı)
   - varsa `golangci-lint run` (yoksa `go vet` yeterli; tam lint CI'da)
7. **Rapor yaz.** `docs/minipro/raporlar/minipro_N_rapor.md` (şablon aşağıda).
8. **EN SON işaretle.** Bu dosyada yalnızca kendi `**MINIPRO-N**` satırındaki `- [ ]` kutusunu `- [x]` yap ve
   hemen altındaki `Not:` satırına tek cümlelik özet yaz. Başka satırı değiştirme. Doğrulama geçmediyse İŞARETLEME.
9. **Soru sorma.** Kullanıcı yok; belirsizlikte makul varsayım yap ve raporda "Varsayımlar" bölümüne yaz.

## Ortam: proot Ubuntu (Termux) (ÖNEMLİ)

Proje bir Android telefonda, Termux içindeki **proot-distro Ubuntu**'da geliştiriliyor (GOOS=linux, GOARCH=arm64).
Aşağıdakiler her görevde geçerlidir:

- **Paketler `apt` ile.** Root'sun, `sudo` gerekmez: `apt install -y <paket>` (ör. `build-essential`, `stockfish`,
  `postgresql`, `sqlite3`). Go araçları `go install ...@latest` ile. Kurulamayan aracı raporda belirt ve devam et.
- **systemd yok.** `systemctl` çalışmaz; servisleri `service <ad> start` veya doğrudan komutla başlat.
- **Docker yok.** testcontainers, dockertest, docker-compose önerme ve kullanma.
- **Yarış dedektörü.** Betik `MINIPRO_RACE` ortam değişkenini ayarlar (`echo $MINIPRO_RACE`); -race ile küçük bir programı
  derleyip ÇALIŞTIRARAK test eder (proot/Android çekirdeğinde TSAN bazen "unsupported VMA range" verir).
  `1` ise `-race` kullan. `0` ise: -race komutlarını atla, yerine kanıtlı statik inceleme + invariant kontrollü stres testleri
  (`-count=50 -cpu=1,2,4,8`) yap ve race doğrulamasını raporda **"CI'a devredildi"** diye işaretle (MINIPRO-10 CI'a ekler).
  Bir -race komutu çalışırken "unsupported VMA range" veya benzeri TSAN hatası alırsan da `0` gibi davran.
- **proot yavaştır.** Sistem çağrıları ptrace üzerinden geçer; derleme, dosya ve ağ işlemleri normal Linux'tan yavaştır.
  Zaman aşımlarını buna göre cömert tut, ama zamanlamaya dayalı (time.Sleep) test yazma.
- **Sınırlı CPU/RAM ve ısınma.** Betik `GOFLAGS=-p=2` ayarlar, değiştirme. Tek komut ~10 dakikayı aşmasın; aşıyorsa
  kapsamı küçült veya `heavy` build tag'ine taşı. Fuzz'da `-parallel=2` kullan.
- **Ağ.** Testlerde yalnızca `127.0.0.1` ve rastgele port (`:0`); 1024 altı port kullanma (proot'taki root gerçek root değil).
- **Dosya yeri.** Proje SD kartta olabilir (yavaş). Geçici/ağır dosyaları her zaman `t.TempDir()` veya `/tmp` altında üret.

## Genel kurallar

- Testi geçirmek için testi silmek, beklenen değeri değiştirmek, `t.Skip` eklemek veya assert'i zayıflatmak **YASAKTIR**.
  Tek istisna: harici ortam eksikliği (Docker, DB, stockfish yok) için açık mesajlı atlama.
- İlgili özellik projede yoksa (ör. eşleştirme), büyük yeni özellik yazma; raporda **"MEVCUT DEĞİL"** olarak belirt ve
  önerini yaz. Küçük test edilebilirlik refaktörleri (arayüz çıkarma, saat enjeksiyonu) serbesttir.
- Public API'yi ve dosya düzenini zorunlu olmadıkça değiştirme; değiştirirsen gerekçesini raporla.
- Yeni bağımlılık eklemeden önce standart kütüphaneyi tercih et; eklenen her modülü raporda listele.
- Testler deterministik olsun: sabit seed, sahte saat (Clock arayüzü), `time.Sleep` ile zamanlama tahmini yok.
- Tablo güdümlü testler ve `t.Run` alt testleri kullan; uygun yerde `t.Parallel()`.
- Ağır testleri `testing.Short()` ile koru; entegrasyon/e2e testlerini build tag (`integration`, `e2e`) ile ayır.
- Sır (şifre, token, API anahtarı) loglara, rapora veya koda yazılmaz.
- Her değişiklik küçük ve gerekçeli olsun; gereksiz biçimlendirme/yeniden adlandırma yapma.

## Rapor şablonu (`docs/minipro/raporlar/minipro_N_rapor.md`)

```
# MINIPRO-N Raporu — <başlık>
DURUM: TAMAMLANDI | KISMEN
## Başlangıç durumu        (build/test özeti)
## Yapılanlar              (madde madde)
## Bulunan hatalar         (belirti → kök neden → düzeltme → test adı)
## Eklenen/değişen testler (dosya: test adları)
## Değişen dosyalar
## Doğrulama çıktısı        (komut → sonuç)
## Varsayımlar
## MEVCUT DEĞİL / ertelenenler
## Sonraki görevler için notlar
## (Prompt dosyasındaki "RAPOR EK BÖLÜMÜ")
```

---

## Görevler

- [x] **MINIPRO-1** — Hamle üretimi, kural motoru ve perft doğrulaması
  - **Oku:** `docs/minipro/minipro_1.txt`
  - **Yap:** Perft/divide altyapısını kur, 6 referans pozisyonu birebir doğrula; rok, en passant, terfi, pat, tekrar,
    yetersiz materyal kurallarını alt testlerle kanıtla; make/unmake ve Zobrist invariantlarını test et.
  - **Ek doğrulama:** `go test ./... -run Perft -count=1` (ağır, -short olmadan)
  - **Çıktı:** `docs/minipro/raporlar/minipro_1_rapor.md`
  - Not: 6 pozisyon + ayna perft tablosu ve divide birebir doğrulandı, özel kurallar ile make/unmake/Zobrist invariantları alt testlerle kanıtlandı; motorda hata bulunmadı.

- [x] **MINIPRO-2** — Notasyon: FEN, SAN, UCI, PGN ayrıştırma ve üretimi
  - **Oku:** `docs/minipro/minipro_2.txt`
  - **Yap:** Gidiş-dönüş ve geçersiz girdi testleri; SAN belirsizlik giderme; PGN yorum/varyasyon/NAG desteği;
    4 fuzz hedefi, her biri en az 60 sn; çökme girdilerini `testdata/fuzz` korpusuna ekle.
  - **Ek doğrulama:** `go test -run=^$ -fuzz=<Hedef> -fuzztime=60s ./<paket>`
  - **Çıktı:** `docs/minipro/raporlar/minipro_2_rapor.md`
  - Not: FEN rok/EP tutarlılığı FromFEN'e taşındı, SAN/UCI tek çözümleyiciyle kanıtlandı, PGN çok-oyun/BOM/sınırlarla sertleştirildi ve retainPGNAnnotations sonsuz döngüsü giderildi; 4 fuzz hedefi 60'ar saniye çökmesiz koştu.

- [x] **MINIPRO-3** — Oyun yaşam döngüsü, sonuçlar ve satranç saati
  - **Oku:** `docs/minipro/minipro_3.txt`
  - **Yap:** Clock arayüzü ile saati test edilebilir yap; durum makinesi ve tüm sonuç nedenlerini, beraberlik
    teklifi/abort/takeback akışlarını, artış/gecikme ve sunucu tarafı süre bitimini sahte saatle test et.
  - **Ek doğrulama:** `go test -count=20 ./<oyun ve saat paketleri>` (`MINIPRO_RACE=1` ise `-race` ekle)
  - **Çıktı:** `docs/minipro/raporlar/minipro_3_rapor.md`
  - Not: ClockSource enjeksiyonu ve 20 sahte-saat testiyle yaşam döngüsü/sonuçlar/saat deterministik kanıtlandı; bayraklı hamlenin başarı dönmesi, takeback moveTimes/talep geri sarması, teklif korumaları ve saat taşma wrap'i düzeltildi.

- [x] **MINIPRO-4** — Eşzamanlılık: yarışlar, kilitlenmeler, goroutine sızıntıları
  - **Oku:** `docs/minipro/minipro_4.txt`
  - **Yap:** Paylaşılan durum envanteri; statik inceleme; -race + stres testleri; sızıntı testleri;
    graceful shutdown entegrasyon testi.
  - **Ek doğrulama:** `MINIPRO_RACE=1` → `go test -race -count=3 ./...`; `0` → invariant'lı stres testleri `-count=50 -cpu=1,2,4,8`
  - **Çıktı:** `docs/minipro/raporlar/minipro_4_rapor.md`
  - Not: Paylaşılan durum envanteri ve kilit-sırası denetimiyle arena snapshot çökmesi, TT resize yarışı, cluster pending ve Ably goroutine sızıntıları, kilitsiz review/simul/authorize okumaları düzeltildi; SSE shutdown drenajı ve 17 invariant'lı stres/sızıntı testi kanıtlandı (race CI'a devredildi).

- [x] **MINIPRO-5** — Gerçek zamanlı çok oyunculu: WebSocket protokolü ve dayanıklılık
  - **Oku:** `docs/minipro/minipro_5.txt`
  - **Yap:** Protokolü belgele; sunucu otoritesi, ply ile idempotentlik, yeniden bağlanma/eşitleme, heartbeat,
    geri baskı ve sınırlar; httptest ile a–e entegrasyon senaryoları.
  - **Ek doğrulama:** `go test -count=10 ./<ws/hub paketleri>` (`MINIPRO_RACE=1` ise `-race` ekle)
  - **Çıktı:** `docs/minipro/raporlar/minipro_5_rapor.md`
  - Not: WebSocket olmadığı (SSE+HTTP+Ably aynası) kanıtlanıp protokol belgelendi; ply/idempotency kapısı, yavaş-abonede bağlantı kesme ve atomik subscribe+replay eklendi, a–e entegrasyon senaryoları ile sunucu-otoritesi/heartbeat/reconnect/gap testleri -count=10 ve -count=50 stresle yeşil geçti (race CI'a devredildi).

- [x] **MINIPRO-6** — Derecelendirme (Elo/Glicko-2) ve eşleştirme
  - **Oku:** `docs/minipro/minipro_6.txt`
  - **Yap:** Glickman referans örneği/Elo formül testleri, özellik testleri; atomik ve idempotent derece güncellemesi;
    eşleştirmede çift eşleşme, iptal yarışı, renk dengesi ve açlık testleri.
  - **Çıktı:** `docs/minipro/raporlar/minipro_6_rapor.md`
  - Not: Glickman referansı ve monotonluk/sıfır-toplam özellikleri kanıtlandı; `RecordRoomResult` oyun-bazlı defter ve rollback ile çift-atomik/idempotent yapıldı, Glicko girdileri finite-sonuç garantisiyle sağlamlaştırıldı, kuyruk aralığı tavanı kaldırıldı ve üçüncü-kişi poll drenajı ile analytics kırpması giderildi (race CI'a devredildi).

- [x] **MINIPRO-7** — Veritabanı, kalıcılık ve veri bütünlüğü
  - **Oku:** `docs/minipro/minipro_7.txt`
  - **Yap:** Migration up/down/up; kısıt ve indeks denetimi (EXPLAIN); Rows/Tx/context incelemesi; N+1 düzeltmeleri;
    oyun kaydı gidiş-dönüş + yeniden oynatma; kayıp güncelleme testi; gerçek DB entegrasyon testleri.
  - **Ek doğrulama:** `MINIPRO_TEST_DB_URL=... go test -tags=integration ./...` (proot Ubuntu'da yerel PostgreSQL veya SQLite)
  - **Çıktı:** `docs/minipro/raporlar/minipro_7_rapor.md`
  - Not: SQL olmadığı (dosya-tabanlı FileStore) kanıtlandı; kullanıcı adı benzersizliği storage kısıtı yapıldı, RMW kayıp güncellemeleri ve sürüm TOCTOU'su `writeMu` ile kapatıldı, SM-2 interval taşması tavanlandı, snapshot'a v1 sürümü eklendi, derece çifti tek satırlık `rating.batch` ile çökme-atomik yapıldı; oyun kaydı gidiş-dönüş/PGN replay/çökme kurtarma ve integration etiketli gerçek-dosya testi yeşil (race CI'a devredildi).

- [x] **MINIPRO-8** — Güvenlik, yetkilendirme ve adil oyun
  - **Oku:** `docs/minipro/minipro_8.txt`
  - **Yap:** govulncheck/gosec/sır taraması; kimlik doğrulama ve oturum denetimi; IDOR negatif testleri; sunucu zaman
    aşımları, gövde sınırları, CORS/CSRF/Origin, güvenlik başlıkları; hız sınırlama; oyun bütünlüğü kontrolleri.
  - **Ek doğrulama:** `govulncheck ./...`
  - **Çıktı:** `docs/minipro/raporlar/minipro_8_rapor.md`
  - Not: govulncheck yamalı toolchain'de temiz ve gosec gerçek bulguları kapatıldı; login zamanlama eşitlemesi, 600k PBKDF2, trusted-proxy Secure cookie + Origin guard, oturumların hash'li saklanması, rand fail-closed yedekleri, ayrılmış kullanıcı adları ve oda tavanı eklendi; fairplay telemetri/arena IDOR açıkları ile tek-oyun/oda negatif test matrisi yeşil (race CI'a devredildi).

- [x] **MINIPRO-9** — Performans, profilleme ve yük testi
  - **Oku:** `docs/minipro/minipro_9.txt`
  - **Yap:** Önce baseline benchmark (`bench_once.txt`); pprof ve kaçış analizi; yalnızca ölçülebilir optimizasyonlar;
    `bench_sonra.txt`; `cmd/loadtest` yük aracı ve telefona uygun 50→500 kademeli test.
  - **Ek doğrulama:** Optimizasyon sonrası perft testleri tekrar yeşil.
  - **Çıktı:** `docs/minipro/raporlar/minipro_9_rapor.md`
  - Not: Baseline/after bench dosyaları ve profil/kaçış analiziyle PGN parse %83, FEN parse tahsisleri 17→1, hub replay reallocasyonu giderildi; cmd/loadtest ile 50→500 kademeli yük koşusunda throughput ~330 hamle/sn'de plato yaparken hata %0 ve goroutine/FD sızıntısızlığı kanıtlandı, 250 oyuncu p99<150ms hedefi bu telefonda sağlanamadı (435ms, race CI'a devredildi).

- [x] **MINIPRO-10** — Motor entegrasyonu, uçtan uca testler, CI ve final regresyon
  - **Oku:** `docs/minipro/minipro_10.txt` ve `docs/minipro/raporlar/` altındaki TÜM raporlar
  - **Yap:** UCI motor sağlamlaştırma (sahte motorla test); e2e senaryosu (kayıt → eşleşme → oyun → derece → PGN);
    kapsama hedefleri; Makefile, `.golangci.yml`, CI iş akışı (telefonda yapılamayan race/ağır testler dahil); tam final regresyon.
  - **Çıktı:** `docs/minipro/raporlar/minipro_10_rapor.md` **ve** `docs/minipro/raporlar/FINAL_RAPOR.md`
  - Not: UCI sahte-GUI + gerçek ikili süreç testleri, kayıt→eşleşme→Çoban Matı→derece→PGN e2e akışı (3 varyant) ve tam final regresyon yeşil geçti; Makefile/.golangci.yml/CI (race, heavy, e2e, lint, govulncheck, gece fuzz+load) kuruldu, kapsama %76.2'ye tabanlandı ve golangci 94 bulgudan 0'a indirildi (race CI'a devredildi).
