# MINIPRO-8 Raporu — Güvenlik, yetkilendirme ve adil oyun
DURUM: TAMAMLANDI

## Başlangıç durumu
- Ortam: `MINIPRO_ORTAM=proot-ubuntu`, `MINIPRO_RACE=0`, `GOFLAGS=-p=2`, go1.26.8 linux/arm64, `go.mod` bağımlılıksız (`go 1.22`). Başlangıç: `go build ./...` ✅, `go test -short -count=1 ./...` tüm paketlerde ✅ (server 52.6s). `MINIPRO_RACE=0` olduğu için -race yerine invariant'lı stres (`-count=50 -cpu=1,2,4,8` hızlı altküme + `-count=10` tam MINIPRO-8) yapıldı; **race doğrulaması CI'a devredildi** (errors.md #5, MINIPRO-10).
- Keşif özeti: parola saklama = el yapımı **PBKDF2-HMAC-SHA256** (kullanıcı başına 16 bayt tuz, `subtle.ConstantTimeCompare`); oturum = **opak 192-bit token** (24 saat TTL, epoch ile toplu iptal) — **JWT yok**; HTTP tarafı = SSE + HTTP POST, **WebSocket yok**; Ably token isteği HMAC imzalı ve oda/rol kapsamlı (SEC-03 düzeltmesi sağlam); LAN beacon'ları secret varsa HMAC'li, cluster worker'ları challenge-response HMAC'li; **şifre sıfırlama akışı yok**; SQL yok (MINIPRO-7) → enjeksiyon maddesi dosya deposuna karşılıklarıyla denetlendi. Tarama envanteri ek bölümde.

## Yapılanlar
- **Otomatik taramalar:** `govulncheck` ve `gosec` kurulup koşuldu, bulgular önem sırasına dizildi (ek bölüm tablosu); yanlış pozitifler gerekçeli `#nosec` ile işaretlendi. Sır taraması: izlenen dosyalarda gerçek sır **yok** (`.env`/`.pem`/`.key` commit'lenmemiş; tüm yürütme zamanlı sırlar ortam değişkeninden: `ABLY_API_KEY`, `GO_SATRANC_LAN_SECRET`, `GO_SATRANC_CLUSTER_TOKEN`, `GO_SATRANC_TB5_TOKEN`, OAuth client secret'ları). Mevcut `TestReleaseHygieneNoHardcodedSecrets` kapısı aynen korundu.
- **Parolalar:** PBKDF2 döngüsü `hmac.Reset()` ile hızlandırıldı (çıktı bit-identik, RFC 7677 vektörleriyle sabitlendi), tur sayısı OWASP 2023'ün önerdiği **600.000**'e çıkarıldı (eski hash'ler kendi tur sayısıyla doğrulanmaya devam eder).
- **Login zamanlama eşitlemesi:** bilinmeyen kullanıcı ve kullanılamaz (OAuth marker'lı) hash için dummy hash'e karşı tam bir doğrulama yakılıyor; hata metni zaten generikti.
- **Çerez sertleştirme:** dört çerez sitesinde de `Secure`, sahte `X-Forwarded-Proto` yerine `requestIsHTTPS` (TLS veya güvenilir proxy) üzerinden; silme (logout) çerezi de artık `Secure` bayrağını aynalıyor. `SecurityHeaders`'a mutating isteklerde aynı-origin kontrolü eklendi (CSRF savunma derinliği; CORS başlığı hâlâ hiçbir yerde yok, SameSite=Lax korunuyor).
- **Kullanıcı adı kuralları:** ASCII-only desen (Unicode benzer harf zaten eleniyor) + kesin eşleşmeli ayrılmış adlar (`admin`, `system`, `root`, `support`, `staff`, `moderator`, `mod`, `official`, `helpdesk`, `owner`, `guest`, …) kayıtta reddediliyor; OAuth türetimi ayrılmış adları provider sonekiyle değiştiriyor.
- **IDOR negatif testleri:** tek oyunculu oyun işlemleri (hamle/durum/PGN/terk/beraberlik/abort/rematch/claim/fairplay/telemetri), oda işlemleri (public seat-id ile resign/acceptDraw, özel oda durumu), fairplay telemetri yazısı ve arena fairplay raporu için saldırgan matrisi yazıldı; iki gerçek açık kapatıldı (bkz. bulgular).
- **Oturum token'ları diskte hash'li:** kalıcı katman artık ham token yerine SHA-256 anahtarı saklıyor; ham token yalnız bellek + HttpOnly cookie'de.
- **`crypto/rand` fail-open yedekleri kapatıldı:** 7 helper'daki zamana dayalı yedekler (ve bilinen sabit challenge anahtarı) fail-closed panic'e çevrildi; Go 1.26 `rand.Read`'in unrecoverable throw davranışını aşmak için `io.ReadFull(rand.Reader, …)` kullanılıyor.
- **Oda tavanı:** `POST /api/room/create`, 2048 canlı odada 429 dönüyor (manager API'sine dokunulmadı).
- **Küçük sertleştirmeler:** TB5 operator token'ı constant-time karşılaştırılıyor; tablebase cache dizin/dosya izinleri 0750/0600.
- `errors.md`'ye #32–#40 ve MINIPRO-8 ek bölümü eklendi.

## Bulunan hatalar
1. **Login zamanlama ile kullanıcı numaralandırma (Orta)** → belirti: bilinmeyen kullanıcıda doğrulama hiç koşmuyordu (`!found || !verifyPassword` short-circuit); kırmızı koşuda bilinmeyen kullanıcı medyanı **2.8µs**, yanlış parola **271ms** idi. OAuth-only hesaplar da marker hash yüzünden hızlı dönüyordu → kök neden: yokluk yolunda dummy iş yoktu → düzeltme: startup'ta üretilen dummy hash'e karşı tam doğrulama → test: `TestMinipro8LoginTimingEqualized`. Ayrıca kayıt yanıtı 409 ile varlığı bilerek bildiriyor (benzersiz kullanıcı adı kamusal bir olgu; kabul edildi, bkz. Varsayımlar).
2. **PBKDF2 tur sayısı ve yavaş döngü (Orta)** → belirti: 120k tur (OWASP 2023: 600k) ve iterasyon başına `hmac.New` (≈202ms telefonda); KDF'in standartla birebirliği testsizdi → düzeltme: `Reset()` optimizasyonu + 600k tur (yalnız yeni hash'ler) + RFC 7677 vektörleri → test: `TestMinipro8PBKDF2Vectors`. El yapımı PBKDF2 korundu: stdlib `crypto/pbkdf2` Go ≥1.24 isterken `go.mod` 1.22'de; `x/crypto` bağımlılığı eklenmedi (gerekçe Varsayımlar'da).
3. **Cookie `Secure` güvenilmeyen başlığa bakıyordu (Orta)** → belirti: düz HTTP'den sahte `X-Forwarded-Proto: https` ile `Secure` cookie üretilebiliyordu (HSTS yolu doğru `requestIsHTTPS` kullanırken oturum/misafir/OAuth çerezleri ham başlığa bakıyordu); logout silme çerezinde `Secure` hiç yoktu → düzeltme: dört site de `requestIsHTTPS`; silme çerezi request alıp aynalıyor → test: `TestMinipro8CookieSecureTrustedProxyOnly`.
4. **FairPlay telemetri yazımı public odada yetkisizdi + arena raporu tamamen açıktı (Orta)** → belirti: `authorizeFairPlay` `ok || public` döndüğü ve telemetri POST'u da aynı kapıyı kullandığı için herkes public oda oyununa sekme/blur sayaçları yazabiliyordu (kanıt verisini kirletme); `/api/arena/{id}/fairplay` hiç yetki denetimi yapmıyordu (kırmızı koşu: anonim 200) → düzeltme: telemetri yazımı koltuk ispatı ister (`authorizeFairPlayTelemetry`), public okuma aynı kaldı; arena raporu `authorizeHostLocked` ile host'a (oturum kimliği veya host key) kapatıldı → testler: `TestMinipro8FairPlayTelemetryRequiresSeat`, `TestMinipro8ArenaFairPlayHostOnly`.
5. **`crypto/rand` hatasında tahmin edilebilir kimlik bilgisine düşme (Düşük; challenge anahtarı alt durumu Orta)** → belirti: `randomToken` (battle id/host token/OAuth state), `rushID`, oyun ID üretimi, LAN node ID'leri, `realtime.Secret()` (koltuk reclaim token'ı) ve `realtime.RoomID()` hatada `time.Now()` değerine düşüyordu; challenge HMAC anahtarı ise **bilinen sabit string**'e. Linux'ta getrandom hatası pratikte ulaşılamaz ama desen fail-open → düzeltme: hepsi fail-closed panic; Go 1.26'da `rand.Read` hatayı döndürmek yerine runtime throw yaptığı için `io.ReadFull(rand.Reader)` kullanıldı (kırmızı koşuda test binary'si fatal verdi, düzeltme distribüsyonunda panic yakalanıyor) → test: `TestMinipro8RandFailureFailsClosed`.
6. **Ayrılmış kullanıcı adları kaydedilebiliyordu (Düşük)** → belirti: `admin`/`system`/`root`/`support`/`staff`/`moderator`/`official`/`guest`… on üçü de kayda açıktı (kırmızı koşu: 13/13 kayıt başarılı); OAuth profili "admin" olan da aynı tuzağa düşüyordu → düzeltme: kesin eşleşme kümesi kayıtta generik hata ile reddediliyor, OAuth türetimi sonekliyor → testler: `TestMinipro8ReservedUsernamesRejected`, `TestMinipro8UsernameRules`.
7. **Oda sayısı sınırsızdı (Düşük)** → belirti: normal kademe 600/dk/IP ile boş odalar 10 dk TTL'de yaşarken tek IP ~6000 canlı oyun nesnesini bellekte tutabiliyordu → düzeltme: handler katmanında 2048 canlı oda tavanı (429 + Retry-After) → test: `TestMinipro8RoomCreateCap`.
8. **Oturum token'ları kalıcı dosyada açıktı (Düşük)** → belirti: `session.put` satırları ve `snapshot.json` ham 192-bit token'ları anahtar/değer olarak taşıyordu; veri dizini kopyası = canlı oturumlar → düzeltme: depolama anahtarı SHA-256(token); ham token yalnız bellekte/cookie'de; yükseltmede eski oturumlar geçersiz (24s TTL, fail-closed göç) → test: `TestMinipro8SessionTokenHashedAtRest`.
9. **Ortam toolchain'i govulncheck'te 16 stdlib açığı veriyordu (Orta, ortam)** → belirti: kurulu go1.26.8'de net/http, mime/multipart, crypto/x509, crypto/tls açıkları (fix: go1.26.9–12) çağrılan koda ulaşıyor; modül bağımlılığı yok, bump'lanacak bir şey repoda yok → düzeltme: `GOTOOLCHAIN=go1.26.12` ile **0 etkilenen açık** doğrulandı; `go.mod`'a toolchain satırı bilerek eklenmedi → operatör/CI eylemi ek bölümde → test: tarama komutu (ek bölüm).

## Eklenen/değişen testler
- `internal/server/minipro8_security_test.go` (yeni): `TestMinipro8PBKDF2Vectors`, `TestMinipro8LoginTimingEqualized`, `TestMinipro8ReservedUsernamesRejected`, `TestMinipro8UsernameRules`, `TestMinipro8CookieSecureTrustedProxyOnly`, `TestMinipro8OriginGuard`, `TestMinipro8SinglePlayerGameIDOR`, `TestMinipro8RoomIDORNegatives`, `TestMinipro8FairPlayTelemetryRequiresSeat`, `TestMinipro8ArenaFairPlayHostOnly`, `TestMinipro8AuthRateLimit`, `TestMinipro8RoomCreateCap`, `TestMinipro8RandFailureFailsClosed`, `TestMinipro8SessionTokenHashedAtRest`.
- (Mevcut testlerde değişiklik yok; zayıflatma yok. `TestMinipro8LoginTimingEqualized` telefondaki termal varyansa dayanıklı eşiklerle yazıldı: mutlak 50ms taban + yanlış-parola medyanının 1/4'ü.)

## Değişen dosyalar
- `internal/server/accounts.go` (PBKDF2 optimizasyonu + 600k tur, dummy-hash login, ayrılmış adlar, cookie Secure + silme çerezi imzası, logout Revoke ham token ile)
- `internal/server/security.go` (Origin guard), `internal/server/handlers.go` (misafir çerezi Secure), `internal/server/oauth.go` (Secure merkezileştirme, ayrılmış OAuth adı, G101/G124 nosec gerekçeleri)
- `internal/server/session.go` (token hash-at-rest), `internal/server/fairplay_handlers.go` (telemetri seat kapısı, arena raporu host kapısı), `internal/server/room_handlers.go` (oda tavanı)
- `internal/server/battle.go`, `rush.go`, `manager.go`, `challenge.go` (rand fail-closed + ReadFull), `internal/realtime/realtime.go` (Secret/RoomID/randomHex), `internal/lan/lan.go` (randomHex)
- `internal/server/tablebase_tb5_handlers.go` (constant-time token), `internal/ai/tablebase.go` (0750/0600), `internal/ai/polyglot.go` + `internal/server/sse.go` + `internal/server/web.go` + `main.go` (FP gerekçeli nosec), `internal/server/game.go`/`variant_handlers.go`/`tv.go` (G115 nosec gerekçeleri)
- `errors.md` (#32–#40 + MINIPRO-8 ek bölümü), bu rapor, `MINIPRO_GOREVLER.md` (yalnızca MINIPRO-8 kutusu + Not, en son adımda)

## Doğrulama çıktısı
- Kırmızı koşular (düzeltmelerden önce, izole worktree'de HEAD + bu test dosyasının derlenebilir altkümesi): PBKDF2 formatı `120000` (want `600000`); `timingghost` medyanı **2.8µs** vs yanlış parola **271ms**; 13 ayrılmış adın tamamı kaydedildi; sahte XFP ile `Secure` cookie üretildi; cross-origin POST 200 (guard yok); anonim telemetri 200; anonim arena fairplay 200. Sonra hepsi yeşil.
- `go build ./...` ✅; `go vet ./...` ✅; `gofmt -l .` temiz.
- `go test -short -count=1 ./...` ✅ tüm paketler (server ≈68s; 600k tur, çok sayıda kayıt yapan mevcut testleri yavaşlattı ama bütçe içinde).
- Kabul: `go test ./internal/server/ -run TestMinipro8 -count=10` ✅ (iki kez); `go test ./internal/server/ -run 'TestMinipro8(LoginTiming|PBKDF2|Reserved|Username)' -count=10` ✅.
- Race yerine stres (`MINIPRO_RACE=0`): HTTP/mantık altkümesi `TestMinipro8(Cookie|Origin|SinglePlayer|RoomIDOR|FairPlay|Arena|AuthRateLimit|RoomCreateCap|SessionToken|RandFailure) -count=50 -cpu=1,2,4,8` ✅. **Race doğrulaması CI'a devredildi** (MINIPRO-10).
- `govulncheck ./...` (go1.26.8): ⚠️ 16 stdlib açığı (#39). `GOTOOLCHAIN=go1.26.12 govulncheck ./...`: ✅ exit 0, "affected by 0 vulnerabilities" (çağrılmayan 1 modül girdisi hariç).
- `gosec ./...`: 155 → **133** bulgu; sunucu paketinde G124/G115 sıfır. Kalanların tamamı triyajlı FP/düşük (ek bölüm): G115×82 motor içi sınırlı dönüşümler, G404×14 kimlik-dışı rastgelelik, G304×19 iç yollar, G104×12/G706×3/G602×1/G306×1/G117×1 düşük.

## Varsayımlar
- **PBKDF2 kararı:** el yapımı uygulama korundu ve vektörlerle sabitlendi. `crypto/pbkdf2` (stdlib, Go ≥1.24) `go.mod`'daki `go 1.22` direktifiyle derlenemez; `x/crypto` eklemek de gerekçesiz olurdu (prompt'taki tek istisna argon2id/bcrypt içindi, burada gerek yok). 600k tur = OWASP 2023 önerisi; eski hash'ler saklı tur sayısıyla doğrulanır. İleride argon2id'e geçiş istenirse tek yer `hashPassword`/`verifyPassword` çifti.
- **Login zamanlaması:** dummy hash süreç açılışında bir kez üretilir. `Register` zaten varlığı 409 ile bildiriyor (kullanıcı adı benzersizliği kamusal olgu), o yüzden numaralandırma yüzeyi yalnız login zamanlamasıydı; o da eşitlendi. Kayıp parola akışı yok (aşağıda).
- **Origin guard:** `Origin` başlığı yoksa istek geçer (tarayıcı dışı istemciler); varsa Host ile birebir eşleşmek zorunda. Prod proxy Host'u koruyorsa sorunsuz. Aynı-origin olmayan mobil/`file://` istemci bu oturumda yok; gelirse endpoint bazlı istisna gerekir.
- **Oturum hash göçü:** yükseltmede mevcut oturumlar düşer (kullanıcılar yeniden giriş yapar). 24 saatlik TTL zaten bunu sınırlıyor; alternatif dual-lookup kabul edilmedi (fail-closed).
- **Oda tavanı 2048** handler katmanında; manager'ı doğrudan kullanan kod (testler, arena cebir odaları) tavana tabi değil — bilinçli sınır: HTTP kenarında bellek koruması.
- **FairPlay okuma politikası korundu:** public oda raporu herkese açık (spectator verisi); yalnız yazma ve arena raporu kapatıldı.
- **JSON politika:** bilinmeyen alanlar yoksayılır (MINIPRO-5'in sahte `fen/result/clocks` alanları testi bunu sabitliyor; reddetme istemciyi kırardı). Gövde 1MiB + trailing JSON reddi + query sınırları mevcut denetimler.
- **`WriteTimeout=0` istisnası korundu** (SSE için; mevcut test bunu sabitliyor). Per-write 30s deadline `sseWrite`'da zaten vardı ve yeterli sayıldı.

## MEVCUT DEĞİL / ertelenenler
- **WebSocket MEVCUT DEĞİL** (SSE+HTTP+Ably aynası; MINIPRO-5'te kanıtlı): RFC 6455 / WS Origin / token-in-URL maddeleri SSE+HTTP muadilleriyle denetlendi. Not: `/api/ably-token` bazı akışlarda `clientId=<seatToken>` query parametresi taşır (web istemcisi böyle çağırıyor); token URL'de olduğundan ara sunucu loglarına girebilir — cookie/header'a taşıma önerisi olarak bırakıldı (kapsamlı istemci değişir). Oturum token'ı cookie'de ve JSON gövdede dönmüyor (mevcut tasarım, sağlam).
- **JWT MEVCUT DEĞİL:** oturumlar opak sunucu token'ı; JWT alg/exp/rotasyon maddeleri uygulanamaz. Ably token-request imzası ise gerçek HMAC (alg karışıklığı yok, imza anahtarı yalnız sunucu env'sinde) ve oda/rol kapsamlı; mevcut `TestAblyTokenCapabilitiesAreScoped`/`TestAblyTokenEndpointRejectsQueryKey` kanıtları korundu.
- **Şifre sıfırlama MEVCUT DEĞİL:** sıfırlama uçları/enumerasyon yüzeyi yok; eklenmesi ayrı ürün işi (token tek kullanımlık + süreli + aynı zamanlama disiplini gerekir).
- **SQL MEVCUT DEĞİL** (MINIPRO-7): enjeksiyon yüzeyi yok; FileStore JSON log/snapshot. Yedek arşivi sahiplik filtreli ve sır redaksiyonlu (mevcut testler).
- **Rol sistemi / admin paneli MEVCUT DEĞİL:** `admin` kullanıcı adı engellendi ama platformda yönetici rolü de yok. Yönetimi andıran tek uç TB5 generate (loopback + env token, constant-time'a çevrildi). Cluster status ucu kimliksiz ama redaksiyonlu projeksiyon dönüyor (sayılar + listen adresi) — Düşük, ertelendi (loopback/token kapısı önerisi).
- **Hesap bazlı login kısma MEVCUT DEĞİL:** yalnız IP başına strict kademe (30/dk, auth uçları ortak kova) + per-credential kova var. Hesap başına küresel kilit, kurban hesabı kilitleme (DoS) açacığı için bu görevde eklenmedi; kademeli gecikme prod önerisi olarak bırakıldı.
- **Anti-cheat tespiti kapsam dışı** (prompt gereği): gereken veri kancaları mevcut — `moveTimes` kayıtlara yazılıyor, telemetri (tab blur/hidden) sunucuda toplanıyor (bu görevde yalnızca yazma yetkisi sıkılaştırıldı), derece geçmişi olayları tutuluyor. Aynı-IP/sockpuppet eşleştirme tespiti için IP kaydı eşleştirme kuyruğunda **tutuluyor değil** — öneri: `join` anında IP'yi oyun kaydına işlemek (karar MINIPRO-6/ürün politikası; aynı NAT'taki meşru oyuncuları cezalandırma riski var).
- **Hata mesajları:** 500 gövdelerinde yer yer `err.Error()` dönüyor; bunlar alan/storage doğrulama metinleri — SQL/stack trace yok, dosya yolu sızıntısı gözlenmedi. Kapsamlı jenerik-500 temizliği ertelendi (Düşük).

## Sonraki görevler için notlar
- MINIPRO-9 (performans): baseline'a 600k PBKDF2 maliyeti girer (telefonda login/kayıt ≈130–560ms ölçülmeli; oturum hash lookup ihmal edilebilir). `TestMinipro8LoginTimingEqualized`'in mutlak tabanı (50ms) CI donanımında da güvenli; ama medyan ölçümü `-short` altında CPU gürültüsüne dayanıklı yazıldı.
- MINIPRO-10 (CI): `setup-go` ≥1.26.12 olmalı (govulncheck yeşili için); `govulncheck ./...` ve `gosec ./...` adımları CI'a eklenmeli (kalan 133 bulgu FP triyajlı — kapı "yeni bulgu" denetimi olarak kurulmalı, sıfır sayılmaz). `TestMinipro8RandFailureFailsClosed` global `crypto/rand.Reader` değiştirir; race koşusunda da sequential kalmalı (`t.Parallel` ekleme). Race altında özellikle `TestMinipro8LoginTimingEqualized` yeniden koşulmalı.

## (Prompt dosyasındaki "RAPOR EK BÖLÜMÜ")

### Bulgu tablosu

| ID | Önem | Konum | Açıklama | Durum |
|---|---|---|---|---|
| M8-01 | Orta | `accounts.go` `Login` | Bilinmeyen/OAuth-only kullanıcıda doğrulama atlanıyordu → zamanlamayla numaralandırma (2.8µs vs 271ms) | düzeltildi |
| M8-02 | Orta | `accounts.go` `pbkdf2Key`/`hashPassword` | 120k tur + iterasyon başına `hmac.New`; vektör kanıtı yok | düzeltildi (600k + Reset + RFC 7677) |
| M8-03 | Orta | `accounts.go`, `handlers.go`, `oauth.go` cookie'leri | `Secure`, güvenilmeyen `X-Forwarded-Proto`'dan; silme çerezinde `Secure` yok | düzeltildi (`requestIsHTTPS`) |
| M8-04 | Orta | `fairplay_handlers.go` telemetri POST | Public odada koltuksuz telemetri yazımı (kanıt kirletme) | düzeltildi (seat şart) |
| M8-05 | Düşük | `fairplay_handlers.go` arena raporu | Arena fairplay raporu kimliksiz okunabiliyordu | düzeltildi (host kapısı) |
| M8-06 | Düşük (challenge anahtarı: Orta) | `battle.go`, `rush.go`, `manager.go`, `realtime.go`, `lan.go`, `challenge.go` | `crypto/rand` hatasında zamana dayalı/bilinen sabit kimlik malzemesi | düzeltildi (fail-closed panic + ReadFull) |
| M8-07 | Düşük | `accounts.go` `Register`, `oauth.go` `sanitizeOAuthUsername` | `admin`/`system`/… kayıtları açıktı | düzeltildi (ayrılmış küme) |
| M8-08 | Düşük | `room_handlers.go` create | Canlı oda sayısı sınırsız (bellek) | düzeltildi (2048 tavan, 429) |
| M8-09 | Orta (ortam) | toolchain go1.26.8 | 16 stdlib açığı govulncheck'te erişilebilir | ertelendi/operatör: go1.26.12 ile 0 doğrulandı, toolchain satırı eklenmedi |
| M8-10 | Düşük | `session.go` kalıcılık | Ham oturum token'ları log/snapshot'ta | düzeltildi (SHA-256 anahtar) |
| M8-11 | Düşük (sertleştirme) | `security.go` `SecurityHeaders` | Cookie'li mutating isteklerde Origin denetimi yoktu (SameSite=Lax tek savunmaydı) | düzeltildi (Origin guard; CORS hâlâ yok) |
| M8-12 | Düşük (FP) | gosec G115×82 (`internal/ai`, `tb5`, `chess`) | Sınırlı aralık dönüşümleri (kare 0–7, tahta ≤10, derinlik tavanları); sunucu tarafı 5 nokta ayrıca kapatıldı/yorlandı | kabul edildi-FP (kategori gerekçesi bu tablo; MINIPRO-1/2 invariant+fuzz kanıtı) |
| M8-13 | Düşük (FP) | gosec G404×14 | `math/rand`: Zobrist determinizmi, kitap/hamle seçimi, puzzle seçimi — kimlik malzemesi değil (tümü crypto/rand, M8-06 sonrası fail-closed) | kabul edildi-FP |
| M8-14 | Düşük (FP) | gosec G304×19, G104×12, G706×3, G602×1, G306×1, G117×1 | İç yollar (DataDir/türetilmiş adlar), Close/Remove hata yoksayımı, operatör logları, korumalı dizi erişimi, bookgen çıktısı 0644, arena `Password` alanı (PBKDF2 hash'i taşıyor) | kabul edildi-FP |
| M8-15 | Düşük | `cluster_status.go`, login kısması, aynı-IP eşleştirme, 500 `err.Error()` | Redaksiyonlu ama kimliksiz cluster durumu; hesap bazlı kısma yok (IP strict var); IP kaydı yok; iç hata metinleri dar kapsamlı | ertelendi (öneriler yukarıda) |

Tarama özeti: gosec 155→133 (G124×5, G101×4, G703×2, G705×2, G301/G302 kapatıldı; G115 sunucu noktaları kapatıldı); govulncheck çağrılan kodda 0 (go1.26.12 altında). Sır taraması temiz; **rotasyon gerektiren sızmış sır bulunmadı** (testlerdeki `app.key:secret` vb. değerler dummy).

### Elle yapılması gerekenler
- **Go toolchain'i ≥ go1.26.12'ye yükseltin** (geliştirme + prod + CI): go1.26.8 altında govulncheck 16 erişilebilir stdlib açığı veriyor; 1.26.12 ile 0. Bu oturumda `GOTOOLCHAIN=go1.26.12` ile doğrulandı ama kalıcı kurulum operatör işi.
- **Prod'da HTTPS zorunlu** ve reverse proxy varsa `GO_SATRANC_TRUSTED_PROXIES` (CIDR listesi) / `TRUST_PROXY` ayarlayın; yoksa cookie `Secure` bayrağı ve HSTS devreye girmez, XFF rate-limit'i de ham IP'ye düşer. (Kod, güvenilir sayılmayan proxy başlıklarını bilerek yoksayıyor.)
- **Yükseltme sonrası kullanıcılar yeniden giriş yapacak**: oturum token'ları artık hash anahtarıyla saklanıyor; eski ham kayıtlar bulunamayacak (24s TTL'li oturumlar için tek seferlik, fail-closed).
- Sırlar zaten env'de (`ABLY_API_KEY`, `GO_SATRANC_LAN_SECRET`, `GO_SATRANC_CLUSTER_TOKEN`, `GO_SATRANC_TB5_TOKEN`, OAuth secret'ları); repoda sızmış gerçek sır yok — yine de bu değerler hiç log'a basılmıyor mu prod kurulumunda gözden geçirin.
- Arena `Password` alanı yeni kayıtlarda PBKDF2 hash'i; eski plaintext snapshot'lı turnuvalar ilk doğrulamada kabul edilip sonrasında hash'e çevrilmiyor (legacy yol) — eski veriyi arındırma istenirse tek seferlik göç önerilir (Düşük).
