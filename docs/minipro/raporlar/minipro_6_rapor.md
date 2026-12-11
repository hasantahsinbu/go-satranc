# MINIPRO-6 Raporu — Derecelendirme (Elo/Glicko-2) ve eşleştirme
DURUM: TAMAMLANDI

## Başlangıç durumu
- Ortam: `MINIPRO_ORTAM=proot-ubuntu`, `MINIPRO_RACE=0`, `GOFLAGS=-p=2`, go1.26.8 linux/arm64, `go.mod` bağımlılıksız. Başlangıç: `go build ./...` ✅, `go vet ./...` ✅, `go test -short ./internal/rating/ ./internal/matchmaking/` ✅. `MINIPRO_RACE=0` olduğundan -race koşulmadı; invariant'lı stres (`-count=50 -cpu=1,2,4,8`) yapıldı, **race doğrulaması CI'a devredildi** (errors.md #5, MINIPRO-10).
- Keşif özeti: Sistem **Glicko-2** (`internal/rating/glicko2.go`, τ=0.5, ölçek 173.7178, başlangıç 1500/RD350/σ0.06). Derece **variant başına** ayrı havuzda tutuluyor (7 rated variant); **zaman kontrolü başına ayrı derece YOK** — bullet/blitz/rapid aynı variant havuzunu paylaşıyor, TC yalnızca eşleştirme kuyruğunda havuz ayırıyor (ek bölüm). Sunucu tarafı `RatingService` (`internal/server/ratings.go`) kalıcılığı `storage.RatingRepository` (FileStore) üzerinden yapıyor; oda sonucu `RecordRoomResult` ile iki oyuncuya birden yazılıyor. `rating.Service` ölü kod (çağıranı yok). Eşleştirme: `internal/matchmaking/queue.go` (kuyruk) + `internal/server/matchmaking.go` (HTTP servisi, 15 dk kuyruk TTL, 2 dk delivery TTL). Mevcut testler yön/monotonluk ve kuyruk temellerini kapsıyordu ama Glickman referansı, idempotentlik/atomiklik, üçüncü-kiş i poll drenajı, aralık tavanı açlığı ve renk konuları kanıtsızdı.

## Yapılanlar
- **Matematiksel doğruluk kanıtlandı:** Glickman referans örneği (1464.05/151.52/0.059996, beklenen 1464.06/151.52/0.05999 — toleranslar içinde), volatilite yakınsaması aşırı durumlarda zaman-aşımlı koşuyla, monotonluk özellikleri deterministik ızgarayla (kazanan asla kaybetmez/kaybeden asla kazanmaz, güçlü beraberliği kazandırır, güçlü rakibi yenmek daha değerli), sıfır-toplam yapısı (simetrikte tam sıfır-toplam; asimetrik RD'de Glicko doğası gereği değil), ilk oyun ve idle RD artışı test edildi.
- **Glicko-2 sağlamlaştırıldı:** bozuk girdiler alan-bazlı onarılıyor (NaN/Inf/negatif RD·σ → provisional alan, geçerli alanlar korunuyor), skor [0,1]'e clamp'leniyor (NaN→beraberlik), çıktı son-koşulu finite+pozitif RD/σ garantiliyor, Illinois iterasyonuna bölme-sıfır koruması + 1000 iterasyon tavanı eklendi. Normal yol sonuçları değişmedi.
- **Derece güncellemesi atomik + idempotent yapıldı:** `RecordRoomResult` artık iki oyuncunun güncellemesini tek `s.mu` kritik bölümünde, tek anlık görüntüden hesaplayıp yazıyor; ikinci yazım başarısız olursa ilki geri alınıyor (rollback) ve oyun "uygulandı" işaretlenmiyor → retry temiz uygulanıyor. Oyun-bazlı (oda+bitiş damgası+sonuç+oyuncular) sınırlandırılmış FIFO defter (8192 giriş) tekrar gönderimleri no-op yapıyor; rematch oyunu yeni bitiş damgasıyla yeniden dereceleniyor. Aynı kullanıcının iki koltukta olduğu (self-pairing) oyunlar atlanıyor.
- **Eşleştirmede üçüncü-kişi drenajı kapatıldı:** `poll` artık global `Find` yerine yeni `Queue.FindFor(now, id)` kullanıyor — yalnızca çağıranı içeren eşleşme tüketilebiliyor. Süresi dolmuş delivery, `join`'de iki tarafı birden silinerek yeniden kuyruğa girişe izin veriyor (eski davranış: bir poll temizleyene dek sonsuz "match already found").
- **Açlık düzeltildi:** `RangeFor` 1500 tavanı kaldırıldı; aralık beklemeyle sınırsız büyüyor (pratik sınır servis TTL'i). 1600 puanlık fark artık ~150 sn'de eşleşiyor (eskiden asla).
- **Yuvarlama tutarlılığı:** `/api/analytics` artık `math.Round` kullanıyor (eskiden int() kırpma; 1500.6 → 1500 vs DTO 1501 uyumsuzluğu giderildi). Kuyruğa oyuncunun kayıtlı RD'si de dolduruluyor (eskiden hiç doldurulmuyordu).
- `errors.md`'ye #22–#26 ve MINIPRO-6 ek bölümü eklendi.

## Bulunan hatalar
1. **Derece güncellemesi idempotent ve çift-atomik değildi** → belirti: aynı oyun sonucu 34 kez gönderilince ev sahibinin derecesi tek-uygulama değeri 1662.31 yerine 2172.63 oldu (bileşik uygulama); ikinci yazımı başarısız eden sahte depoda ev sahibi yeni, misafir eski derecede kaldı (yarım çift); aynı kullanıcı iki koltukta olunca oyun iki kez yazıldı → kök neden: `Record` iki ayrı kilit/commit ile çağrılıyordu, hata yoksayılıyordu, uygulandı-defteri ve self-pair koruması yoktu (oda katmanındaki `finalizeGame` tekilliği bunu normal akışta maskeliyordu) → düzeltme: tek kritik bölüm + rollback + bounded defter + `hostID != guestID` koruması → testler: `TestMinipro6RecordRoomResultIdempotentConcurrent` (32 goroutine + tekrarlar, history event sayısı tam 2), `TestMinipro6RecordRoomResultAtomicOnStoreFailure` (fail-2. yazım → rollback → retry tek uygulama), `TestMinipro6RecordRoomResultNextGameAppliesAgain`, `TestMinipro6RecordRoomResultSkipsUnratedAbortSelfAndGuest` (kırmızı→yeşil). **Şiddet: orta.**
2. **Glicko-2 `Update` NaN/Inf üretiyordu** → belirti: NaN derece/RD/σ veya rakip → NaN sonuç; σ=0 sonsuza dek 0 kaldı; skor 2/-1 sessizce kabul edildi; Illinois döngüsünde `fB-fA` sıfır koruması ve iterasyon tavanı yoktu (BE-21 şüphesi doğrulandı) → düzeltme: `sanitizeRating`/`sanitizeScore`, finite son-koşul, iterasyon korumaları → testler: `TestMinipro6UpdateNeverReturnsNonFinite` (17 bozuk girdi + clamp eşitlikleri), `TestMinipro6VolatilityConvergesExtreme`. **Şiddet: düşük (gizli; bozuk kalıcı kayıtta patlar).**
3. **Kuyruk aralığı 1500'e tavanlanmıştı → aşırı fark açlığı** → belirti: 1600 puan fark hiçbir bekleme süresinde eşleşemeyip TTL'de sessizce siliniyordu; kod yorumu "uzun bekleme sonunda herkesi bulur" iddiasıyla çelişiyordu → düzeltme: tavan kaldırıldı → test: `TestMinipro6RangeGrowsBeyondCapNoStarvation` (140 sn'de hayır, 150 sn'de evet). **Şiddet: düşük.**
4. **Üçüncü kişi poll'u başkalarının eşleşmesini drenaj edebiliyordu** → belirti: kuyrukta olmayan bir kimlik `poll` yapınca iki yabancının eşleşmesi delivery'ye alınıp kuyruk boşaldı (len 2→0), çağırana `nil` döndü; delivery süresi dolunca `join` temizlik yapan bir poll olana dek reddediliyordu → kök neden: servis `poll`'da global `Find` kullanıyordu; `join` delivery süresini denetlemiyordu → düzeltme: `FindFor` + join'de expiry temizliği → testler: `TestMinipro6MatchmakingThirdPartyPollCannotDrainQueue`, `TestMinipro6MatchmakingJoinAfterDeliveryExpiry`, `TestMinipro6FindForRestrictsToCaller`. **Şiddet: orta.**
5. **Analytics kırpıyor, ratings DTO yuvarlıyordu** → 1500.6/123.6 analytics'te 1500/123, `/api/ratings/me`'de 1501/124 görünüyordu → düzeltme: analytics `math.Round` → test: `TestMinipro6AnalyticsRoundingMatchesRatingsDTO`. **Şiddet: düşük.**

## Eklenen/değişen testler
- `internal/rating/minipro6_glicko_test.go` (yeni): `TestMinipro6GlickmanReferenceExample`, `TestMinipro6VolatilityConvergesExtreme`, `TestMinipro6UpdateNeverReturnsNonFinite`, `TestMinipro6RatingPropertiesGrid`, `TestMinipro6ZeroSumSymmetry`, `TestMinipro6FirstGameAndIdle`.
- `internal/matchmaking/minipro6_queue_test.go` (yeni): `TestMinipro6RangeGrowsBeyondCapNoStarvation`, `TestMinipro6FindForRestrictsToCaller`, `TestMinipro6CancelVsMatchRace` (200 oyuncu; cancel/match yarışı muhasebe invariantı: matched+removed+queued=200, kimse iki kez eşleşmez, iptal edilen eşleşmez), `TestMinipro6SimulationFairness` (10.000 eşleşme simülasyonu; havuz/kendine-eşleşme/aralık/kesin-tek-eşleşme invariantları + A-sıralama istatistiği).
- `internal/server/minipro6_rating_matchmaking_test.go` (yeni): yukarıda listelenen 7 test (idempotentlik, rematch-üretimi, atlamalar tablosu, flaky-repo atomiklik, üçüncü-kişi poll, delivery-expiry join, analytics yuvarlama).

## Değişen dosyalar
- `internal/rating/glicko2.go` (sanitizasyon, skor clamp, finite son-koşul, Illinois korumaları)
- `internal/server/ratings.go` (`RecordRoomResult` çift-atomik + defter + self-pair koruması; analytics yuvarlama)
- `internal/matchmaking/queue.go` (`RangeFor` tavanı kaldırıldı, `FindFor` + ortak `find`)
- `internal/server/matchmaking.go` (`poll`→`FindFor`, join expiry temizliği, kuyruğa RD doldurma, identity tam `rating.Rating` döndürüyor)
- Testler: yukarıdaki 3 yeni dosya
- `errors.md` (#22–#26 + MINIPRO-6 ek bölümü), `docs/minipro/raporlar/minipro_6_rapor.md` (bu rapor), `MINIPRO_GOREVLER.md` (yalnızca MINIPRO-6 kutusu + Not, en son adımda)

## Doğrulama çıktısı
- Kırmızı koşular (düzeltmelerden önce): idempotentlik testi host=2172.63 (istek 1662.31); self-pair yazımı 1497.45; flaky-repo yarım-çift; ghost poll kuyruğu boşalttı; expiry join reddi; analytics 1500/123 ≠ DTO 1501/124; NaN girdilerinde 8 alt test FAIL; aralık tavanı testi FAIL. Sonra hepsi yeşil.
- `go build ./...` ✅; `go vet ./...` ✅; `gofmt -l internal/rating internal/matchmaking internal/server` temiz. (golangci-lint kurulu değil; tam lint CI'da, MINIPRO-10.)
- Kabul: `go test ./internal/server/ ./internal/matchmaking/ ./internal/rating/ -run TestMinipro6 -count=1` ✅; ilişkili mevcut testler (`Rating|Matchmaking|Progress|...`) ✅; `TestMinipro4MatchmakingServiceConcurrentPollLeave` yeni `FindFor` semantiğiyle ✅.
- `go test -short -count=1 ./...` ✅ tüm paketler (server 62.5s final koşu).
- Race yerine stres (`MINIPRO_RACE=0`): rating+matchmaking `TestMinipro6 -count=50 -cpu=1,2,4,8` ✅ (66.4s); server `TestMinipro6(RecordRoomResult|Matchmaking) -count=50 -cpu=1,2,4,8` ✅ (51.4s); tüm `TestMinipro6 -count=10` ✅. **Race doğrulaması CI'a devredildi** (MINIPRO-10, GitHub Actions -race işi).

## Varsayımlar
- **İdempotentlik anahtarı:** defter anahtarı = oda kimliği + `FinishedAt` damgası + sonuç (kazanan/neden) + iki oyuncu + variant. `finalizeGame` bitiş damgasını her bitmiş oyunda basıp rematch'te sıfırladığı için aynı oda kimliğindeki sonraki oyun yeni anahtar üretir (testle kanıtlı). Doğrudan (geçersiz damga=0) çağrılarda anahtar kararlıdır, tekrarlar no-op olur.
- **Atomiklik kapsamı:** süreç-içi atomiklik (`s.mu` altında çift yazım) + hata durumunda telafi edici rollback; defter yalnızca iki yazım da başarılıysa işaretleniyor. Çökme-arası (crash) atomiklik için storage katmanında çok-kayıt tek-commit API'si gerekir — mevcut yok; MINIPRO-7'ye öneri olarak kayıtlı.
- **Defter süreç-içi ve sınırlı (8192 FIFO):** odalar zaten süreç-içi nesneler; yeniden gönderim penceresi anlıktır (retry/eşzamanlı bitiş), eski girdilerin atılması pratik riski artırmaz. Kalıcı defter (rating.history event'lerinden türetme veya storage tx) MINIPRO-7 işi.
- **Sanitizasyon politikası:** bozuk alan provisional varsayılana döner (derece 1500, RD 350, σ 0.06); NaN skor beraberlik sayılır. Hiçbir meşru Glicko durumunda RD≤0 veya σ≤0 oluşamayacağı için normal yol etkilenmez (Glickman değeri birebir aynı).
- **`FindFor` semantiği:** `poll`, yalnızca çağıranı içeren eşleşmeyi tüketir; karşı taraf delivery kopyasını kendi poll'unda alır (mevcut davranış korundu). Kuyrukta olmayan kimliğin poll'u artık hiçbir şeyi tüketmez.
- **Aralık tavansız:** teorik sonsuz büyüme pratikte servis kuyruk TTL'i (15 dk → aralık 9100) ile sınırlı; gerçekçi derece farklarının tamamı bundan küçük.

## MEVCUT DEĞİL / ertelenenler
- **Zaman kontrolü başına derece MEVCUT DEĞİL:** bullet/blitz/rapid aynı variant havuzunu paylaşır; havuzlar yalnızca variant'a göre ayrılır. Ayrı TC havuzları istenirse `RatingService` anahtarına TC eklemek + migration + UI işi gerekir (büyük özellik; bu görevde kurulmadı, öneri olarak kayıtlı).
- **Renk ataması MEVCUT DEĞİL:** `matchmaking.Queue`'nun `Match`'inde ve `MatchDetails` DTO'sunda renk alanı yok; web istemcisi matchmaking API'sini hiç kullanmıyor (grep sıfır sonuç). Renk, oda kurulumunda host'un seçimine kalıyor; rematch renkleri takas ediyor (çift oyunlu seride dengeli). Simülasyon istatistiği ek bölümde: kuyruk her zaman **önce kuyruğa gireni A** döndürüyor; A→beyaz eşlemesi yapılsaydı beyaz oranı %100 olurdu. Öneri: servis katmanında oyuncu başına son-renk sayacı ile dengeli atama (ayrı ürün işi).
- **Elo sistemi MEVCUT DEĞİL** (Glicko-2 kullanılıyor; K-faktörü politikası yok, RD/σ onun yerini tutuyor).
- **Terk hükmen yenilgisi MEVCUT DEĞİL** (MINIPRO-3/5 kararı korundu): kopan koltuk saati duraklatır, oyun bitmez, dolayısıyla derece güncellemesi de tetiklenmez. Derece etkisi ürün kararıyla (abandon süresi) tanımlanmalı.
- `rating.Service` (kısa ömürlü paket-içi servis) ölü kod olarak duruyor; üretim yolu `server.RatingService`. Silme bu görevin kapsamı dışında (MINIPRO-10 temizlik taramasında ele alınabilir).
- Tekil `RatingService.Record` (oyun-kimliği taşımayan tekil güncelleme) bilinçli olarak değiştirilmedi; idempotentlik sorumluluğu çağıranıdır (kullanımı testler + tekil kayıt senaryoları).

## Sonraki görevler için notlar
- MINIPRO-7 (DB/kalıcılık): çift yazımın gerçek tek-commit transaction olması ve defterin kalıcılaştırılması orada ele alınmalı; `RatingService.RecordRoomResult` artık hata durumunda "uygulanmadı" semantiğine sahip (retry güvenli), storage tx gelince rollback yolu tx'e çevrilebilir. Dosya deposunun per-write commit log'u bu çift için yeterli dayanıklılığı vermiyor.
- MINIPRO-8 (güvenlik): matchmaking kimliği oturumdan bağlanıyor (bu görevde yalnızca poll tüketim kapsamı daraltıldı); RD doldurma artık gerçek değer taşıyor — queue `Player.Deviation`'ına güvenen gelecek politika (ör. provisional eşleme kısıtı) burada kancalanabilir.
- MINIPRO-10 (CI): bu dosyanın testleri `-race` ile ilk kez gerçek yarış kanıtını üretecek; özellikle `TestMinipro6RecordRoomResultIdempotentConcurrent`, `TestMinipro6CancelVsMatchRace` ve ledger'lı `RecordRoomResult` race altında yeniden koşulmalı.

## (Prompt dosyasındaki "RAPOR EK BÖLÜMÜ")

### Derece formülü ve parametreleri (koddan çıkarılmış hali)

Sistem **Glicko-2**'dir (`internal/rating/glicko2.go`); Elo/K-faktörü yoktur.

| Öğe | Değer / kural |
|---|---|
| Ölçek | `scale = 173.7178`; ω = (r−1500)/scale, φ = RD/scale |
| Beklenen skor | E = 1/(1+exp(−g(φ_j)·(ω−ω_j))), g(φ)=1/√(1+3φ²/π²) |
| Varyans | v = 1/Σ g(φ_j)²·E_j·(1−E_j) |
| Delta | Δ = v·Σ g(φ_j)·(s_j−E_j) |
| Volatilite σ' | Illinois iterasyonu, τ=0.5, ε=1e-6 (adım tavanı 1000, bölme korumalı) |
| φ* | √(φ²+σ'²) |
| RD' | scale/√(1/φ*²+1/v) |
| r' | 1500 + scale·(ω + φ'²·Σ g(φ_j)(s_j−E_j)) |
| τ (sistem sabiti) | 0.5 |
| Başlangıç (provisional) | r=1500, RD=350, σ=0.06 |
| Idle dönem (oyun yok) | r ve σ aynı, RD φ*=√(φ²+σ²) ile büyür (Service kaydı her oyunda tek oyunluk dönem uygular) |
| Havuzlar | Variant başına tek havuz: standard, chess960, threecheck, koth, atomic, crazyhouse, antichess. **Zaman kontrolü havuzu ayırmaz.** |
| Sıfır toplam | Simetrik oyuncular (aynı r/RD/σ) içinde tam sıfır-toplam (kanıtlı); farklı RD'lerde değildir — örn. RD50 kazanan +5.38, RD300 kaybeden −148.22 (toplam −142.84). Elo'dan beklenen sıfır-toplam burada bilinçli olarak geçerli değildir. |
| Glickman referansı | 1500/200/0.06 → (1400,30)G (1550,100)K (1700,300)K = **1464.0507 / 151.5165 / 0.059996** (kağıt: 1464.06/151.52/0.05999) |

### Eşleştirme kuralları ve simülasyon istatistikleri

**Kuyruk (`internal/matchmaking/queue.go`):**
- Kimlik = `Player.ID` (serviste oturum kullanıcı/guest kimliği); aynı kimlik tek giriş (map anahtarı), `Add` üzerine yazar, `AddIfAbsent` atomik tekil kabul.
- Eşleşme koşulu: aynı `Variant` **ve** aynı `TimeControl`; derece farkı ≤ iki oyuncunun da bekleme aralığı (`100 + 10 sn/sn`, tavansız). Farklı havuzlar asla eşleşmez (testler + simülasyon kanıtlı).
- Seçim: bekleme süresine göre sıralı listede skor = `fark/50 − bekleme_A(sn) − bekleme_B(sn)` en küçük olan; `Find` ikisini de kuyruktan siler. `FindFor(now,id)` yalnızca `id`'yi içeren eşleşmeyi döndürür.
- Cancel: `Remove` ve `Find` aynı kilit altında seridir; yarış sonucu tutarlıdır (ya iptal ya eşleşme — stres testinde muhasebe invariantı kanıtlı).
- Temizlik: serviste 15 dk kuyruk TTL (`SweepExpired` poll/sweep'te), delivery 2 dk TTL (süresi dolan delivery `poll`/`join`/`Sweep` ile her iki taraftan silinir; `join` artık dolmuş delivery'yi kendisi temizler).
- Renk: **yok** (bkz. MEVCUT DEĞİL). `Match.A` her zaman önce kuyruğa giren oyuncudur (sıralama garantisi); renk ataması bu sırayla yapılırsa sistematik olarak tek taraf oluşurdu.

**Simülasyon (`TestMinipro6SimulationFairness`, sabit seed 20261211, 0.24 sn):** 1000 parti × 10 çift = **10.000 eşleşme** (20.000 oyuncu; 3 variant × 3 TC havuzu, derece 810–2190, beklemeler 0–120 sn):
- Havuz ihlali (farklı variant/TC): **0**; kendine eşleşme: **0**; iki kez eşleşen oyuncu: **0**; aralık dışı eşleşme: **0**.
- Ortalama derece farkı 172.5, en büyük 1223.8.
- A konumu: 9862 eşleşmede kesin önce kuyrukta (%98.62), 138 eşleşmede aynı zaman damgası (ID sırası kırar) → A her zaman önce-kuyrukta olan; A→beyaz eşlemesinde beyaz oranı **%100** olurdu (renk dengesi için ayrıca sayaçlı atama gerekir).
