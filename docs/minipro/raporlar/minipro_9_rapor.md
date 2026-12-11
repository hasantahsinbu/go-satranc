# MINIPRO-9 Raporu — Performans, profilleme ve yük testi
DURUM: TAMAMLANDI

## Başlangıç durumu
- Ortam: `MINIPRO_ORTAM=proot-ubuntu`, `MINIPRO_RACE=0`, `GOFLAGS=-p=2`, go1.26.8 linux/arm64, `go.mod` bağımlılıksız (`go 1.22`), `ulimit -n` = 4096. Başlangıç: `go build ./...` ✅, `go vet ./...` ✅, `go test -short -count=1 ./...` tüm paketlerde ✅ (server 70.2s). `MINIPRO_RACE=0` olduğu için **race doğrulaması CI'a devredildi** (errors.md #5, MINIPRO-10); yerine invariant'lı stres koşuldu.
- Mevcut benchmark envanteri: 18 bench vardı (`GenerateLegalMoves`, `FENParse`/`FromFEN`, `MakeUnmake`, `GameStateJSON`, AI benchleri, `HubPublishFanout`, `UsernameLookup`, `RateLimiterConcurrent`); talimattaki `BenchmarkMoveGen`, `BenchmarkPerft` (d4 başlangıç+Kiwipete), `BenchmarkSAN`, `BenchmarkPGNParse` (büyük dosya), `BenchmarkRatingUpdate`, `BenchmarkMatchmaking` **yoktu** → önce onlar yazıldı (baseline öncesi hazırlık, optimizasyon değil).
- İlk baseline denemesi talimattaki birebir komutla (`-bench=. -count=10`, varsayılan benchtime) koşuldu: **13+ dakika** sürdü (tek komutta ~10 dk protokol sınırını aştı) ve tek FAIL `BenchmarkAPIHandlerConfig` (429, #41) oldu. Bu yüzden baseline protokolün "kapsamı küçült" kuralıyla `-benchtime=200ms -count=10` ile yenilendi (EXIT=0, 350 satır). Önce/sonra ölçümleri bu aynı azaltılmış ayarlarla alındı; telefon ısısı için koşular arasında 90 sn+ bekletildi. proot+telefon uyarısı: ptrace her sistem çağrısını yavaşlatır; bu ölçümler gerçek Linux sunucudakinden belirgin yavaş çıkar, aynı telefonda sunucu+istemci aynı CPU'yu paylaşır.

## Yapılanlar
- **Eksik benchmarklar eklendi:** `internal/chess/minipro9_bench_test.go` (`BenchmarkMoveGen`, `BenchmarkPerft/StartD4`+`KiwipeteD4` — perft değerlerini de assert eder, `BenchmarkSAN`, `BenchmarkPGNParse` 240 ply'lik legal oyun üzerinde, `BenchmarkFENGenerate`), `internal/rating/minipro9_bench_test.go` (`BenchmarkRatingUpdate`), `internal/matchmaking/minipro9_bench_test.go` (`BenchmarkMatchmaking`, 200 oyuncuyu kuyrukta tutan FindFor ölçümü). Baseline: `docs/minipro/raporlar/bench_once.txt` (350 satır, EXIT=0).
- **Profil oluşturma:** `go test -bench='BenchmarkMoveGen|BenchmarkSAN|BenchmarkPGNParse|BenchmarkFENParse' -cpuprofile -memprofile ./internal/chess/` + `go tool pprof -top` → CPU'da ilk sıralar `IsSquareAttacked`, `MakeMove`, `GenerateLegalMovesInto` (özet: `MoveToSAN` cum %48.6, `FromFEN` cum %14.3); mem'de alloc_space'un %72'si `GenerateLegalMoves` dönüş dilimi (48 hamle/op * 1536B alt sınır — `Into` varyantları sıfır tahsisli, doğru tasarım), kalan belirgin kalemler `strings.NewReplacer`/trie (normalizeSAN başına!), `strings.Fields` ve SAN string birleştirmeleriydi. Kaçış analizi (`go build -gcflags=-m ./internal/chess/`): `movegen.go`'daki `append escapes to heap` satırları dönüş diliminin kendisinden (zorunlu tek tahsis/op, cap=64 ön tahsisli) — sıcak yolda gizli kutu kopyası yok; `generateDrops`'taki `[]Move{}` yalnız Crazyhouse yolunda. **pprof HTTP endpointi yok** (repoda `net/http/pprof` importu sıfır — güvenlik maddesi sağlandı, endpoint açmaya gerek kalmadı).
- **Optimizasyonlar** (her biri küçük, gerekçeli; sonra `bench_sonra.txt` aynı komutla, EXIT=0):
  1. `MoveToSAN`: string birleştirme yerine 24 baytlık yığın arabelleği + bayt tablosu; check suffix için `Clone()` (tam Zobrist recompute) yerine düz struct kopyası (hash bu yolda hiç okunmuyor; `p` yine değişmiyor); disambiguation için opsiyonel önceden üretilmiş legal liste (`moveToSAN(p,m,legal)`).
  2. `findSANMove`: legal liste ply başına bir kez üretiliyor (eskiden her aday `MoveToSAN` içinde yeniden üretiyordu); üretilmiş kanonik SAN'a tam `normalizeSAN` koşmak yerine yalnız `+`/`#` suffix'i ve `=B` terfi indirgemesi uygulanıyor (normalizeSAN'ın A–H kuralı `=B`→`=b` yapar; bu tek özel durum MINIPRO-2 round-trip testinin yakaladığı ilk-hata düzeltmesidir). `normalizeSAN`'daki en/em-dash `NewReplacer` çağrı başına kurulmaktan paket seviyesinde paylaşılan tek replacer'a alındı.
  3. FEN: `fenPiece` tahsissiz bayt switch'i (eski: karakter başına `strings.ToLower(string(ch))`), `pieceFEN` 13'lük harf tablosu (eski: parça başına `strings.ToUpper`), `FEN()`'e `Builder.Grow(80)`, `FromFEN`'deki `map[rune]bool` rok-tekrar takibi bitmask'a (`castleRightBit`) çevrildi.
  4. Hamle üretimi: rok kapısı `InCheck` pahalı attack taramasından önce hak bitine bakıyor (çoğu pozisyonda hak yok; iki yol da hak biti ister, küme aynı); terfi/vezir/piyon-yön tabloları paket seviyesi sabit dizilerden (eskiden literal slice tahsisleri). Ölçülebilir kazanç yok (aşağıdaki gürültü notu) — zararsız sadeleştirme olarak kaldı.
  5. Hub replay arabelleği: 256 üzeri her publish'te önden reslice edip 256 event kopyalayan `[]Event` yerine sabit halka arabellek (`replayRing`, O(1) overwrite, warm-up sonrası sıfır tahsis); sıra/semantik birebir korundu (`TestMinipro9ReplayRingWrapsInOrder` + MINIPRO-5 replay testleri).
  6. `squareName`: 128 kare için önceden hesaplanmış string tablosu (geçersiz karede eski davranış birebir — errors.md #2'deki `h0` semantiği değişmedi).
  7. `/api/metrics` (+`/healthz` aynası) artık `goroutines`, `heapAllocMB`, `numGC`, `openFDs` (`/proc/self/fd`, Linux) alanlarını dönüyor — yük testinde sunucu tarafı izlemesi için (bkz. #43).
- **Benchmark harness düzeltmesi (#41):** `BenchmarkAPIHandlerConfig` tek kaynak IP'den 600/dk sınırına çarpıp 429 alıyordu; 200 assert'i korunarak 2048 hazır kaynak adresi döndürüyor. Üretim limiter'ı ve testlerine dokunulmadı.
- **Yük aracı `cmd/loadtest`** (yeni, yalnız stdlib + `internal/chess`): bayraklar `-oyuncular`, `-sure`, `-hedef-url`, `-dusunme-ms` (+`-seed`). Her çift bir goroutine: host create → guest join → host start → dönüşümlü rastgele legal hamleler (`POST /api/room/move`, ply token'lı), oyun bitince taze oda; hamle RTT'si ölçülür, `/api/metrics` başlangıç/bitiş örneklenir. Her sanal oyuncu ayrı loopback kaynak adresinden (127.0.0.1+) bağlanır — aksi halde tüm test tek IP'nin 600/dk kovasına girerdi; bu, header spoofing değil dürüst kaynak ayrımıdır. Kullanım:
  ```
  go run ./cmd/loadtest -oyuncular 50 -sure 30s -hedef-url http://127.0.0.1:18080 -dusunme-ms 100
  go build -o /tmp/loadtest ./cmd/loadtest
  ```
- **Yük koşuları** (sunucu izole `/tmp` veri diziniyle, `ADDR=127.0.0.1:18080`, `GO_SATRANC_LAN=0`; kademeler arası ≥15 sn soğuma; tablo ek bölümde): 50→100→250→500 oyuncu, her kademe 30 sn, `dusunme-ms=100`. İlk kırılma **100 oyuncuda** başlıyor: throughput ≈323 hamle/sn'de sabitleniyor (250'de 310, 500'de 342 — plato), gecikme kuyruklanarak büyüyor. Nedensel adaylar: aynı telefonda sunucu+istemci CPU paylaşımı, proot ptrace vergisi ve hamle başına tam durum snapshot'ı+JSON+SAN+eval kuyruğu maliyeti (ağır Linux sunucuda aynı kodun davranışı farklı beklenir).
- `errors.md`'ye #41–#43 ve MINIPRO-9 ek bölümü eklendi.

## Bulunan hatalar
1. **`BenchmarkAPIHandlerConfig` 429 ile düşüyordu (Düşük)** → belirti: ilk baseline koşusunda tek FAIL `status 429` → kök neden: benchmark httptest varsayılan tek `RemoteAddr`'sinden `/api/config`'e 600/dk üstü istek atıyor → düzeltme: 2048 hazır kaynak adresi rotasyonu, 200 assert'i aynı → test: aynı bench komutu EXIT=0.
2. **PGN ayrıştırması aday başına legal-liste + replacer + Clone üretiyordu (performans)** → belirti: `BenchmarkPGNParse` 101.8ms/op, 61600 allocs/op (240 ply) → kök neden: `findSANMove` her aday için `MoveToSAN` (içinde `GenerateLegalMoves`+`Clone`) ve aday başına `normalizeSAN` (yeni `NewReplacer`+rune dizisi) → düzeltme: yukarıdaki 1+2 → testler: MINIPRO-2 notasyon paketi (değişmeden, `d8=B` round-trip dahil ilk denemede yakaladı, düzeltildi), `BenchmarkPGNParse` sonra 16.9ms / 6106 allocs.
3. **FEN ayrıştırma/üretme karakter başına tahsis yapıyordu (performans)** → belirti: `BenchmarkFENParse` 17 allocs/op, `BenchmarkFENGenerate` 21 allocs/op → kök neden: `fenPiece`'te `ToLower(string(rune))`, `pieceFEN`'de `ToUpper`, `FromFEN`'de heap map → düzeltme: yukarıdaki 3 → sonra ikisi de 1 allocs/op.
4. **Hub replay arabelleği 256 sonrası her publish'te realloc+copy yapıyordu (performans)** → belirti: memprofile'da buffer büyümesi, `BenchmarkHubPublishFanout` 131 B/op → kök neden: önden reslice → düzeltme: halka arabellek → sonra 0 B/op; test: `TestMinipro9ReplayRingWrapsInOrder`.
5. **Yük aracının kendi sayım hatası (araç, Düşük)** → belirti: 250 oyuncu ilk koşusunda hata %0.95 ama sunucu `requests4xx` deltasu 0 → kök neden: süre bitiminde bağlamla kesilen yarım hamleler hata sayılmış → düzeltme: `ctx.Err()` kesintileri hata saymıyor; temiz tekrar %0.00. (Sunucu hatası değildi; bu bulgu aracın kendisindendi.)

## Eklenen/değişen testler
- Yeni bench dosyaları: `internal/chess/minipro9_bench_test.go` (`BenchmarkMoveGen`, `BenchmarkPerft` alt testleri, `BenchmarkSAN`, `BenchmarkPGNParse`, `BenchmarkFENGenerate`), `internal/rating/minipro9_bench_test.go` (`BenchmarkRatingUpdate`), `internal/matchmaking/minipro9_bench_test.go` (`BenchmarkMatchmaking`).
- `internal/realtime/minipro9_ring_test.go`: `TestMinipro9ReplayRingWrapsInOrder` (300 publish, wrap sonrası sıra + SubscribeWithReplay dikişi).
- `internal/server/minipro9_metrics_test.go`: `TestMinipro9MetricsRuntimeGauges`.
- `cmd/loadtest/main_test.go`: `TestPercentile`, `TestSourceIPForUniqueLoopback` (500 tekil loopback), `TestIsBrokenConn`.
- `internal/server/bench_test.go`: `BenchmarkAPIHandlerConfig` harness düzeltmesi (assert aynı güçte).
- Mevcut testlerde zayıflatma yok; MINIPRO-1 perft ve MINIPRO-2 notasyon paketleri aynen yeşil.

## Değişen dosyalar
- `internal/chess/notation.go` (MoveToSAN arabelleği + kopya + legal listesi), `internal/chess/pgn.go` (findSANMove paylaşımı + replacer), `internal/chess/position.go` (fenPiece/pieceFEN/bitmask/Grow), `internal/chess/movegen.go` (rok kapısı + sabit tablolar), `internal/chess/types.go` (squareNames + queenDirs/pawnCaptureOffsets)
- `internal/realtime/realtime.go` (replayRing), `internal/server/observability.go` (runtime metrics alanları), `internal/server/bench_test.go` (harness)
- Yeni: `cmd/loadtest/main.go` + `main_test.go`, 3 bench dosyası, 2 test dosyası, `bench_once.txt`/`bench_sonra.txt`
- `errors.md` (#41–#43 + ek bölüm), bu rapor, `MINIPRO_GOREVLER.md` (yalnızca MINIPRO-9 kutusu + Not, en son adımda)

## Doğrulama çıktısı
- `go build ./...` ✅; `go vet ./...` ✅; `gofmt -l .` temiz; `golangci-lint` kurulu değil (vet yeterli, tam lint CI'da).
- Baseline/sonrası: `go test -run=^$ -bench=. -benchmem -count=10 -benchtime=200ms ./...` → `bench_once.txt` EXIT=0 (350 satır) ve `bench_sonra.txt` EXIT=0 (350 satır). (Talimattaki varsayılan benchtime'lı ilk deneme 13+ dk sürdü ve #41 FAIL'i verdi; bkz. Başlangıç.)
- `go test -short -count=1 ./...` ✅ tüm paketler (server 73.3s, cmd/loadtest dahil 17 paket girdisi).
- Ek doğrulama (MINIPRO-1 perft tekrarı): `go test ./internal/chess/ -run Perft -count=1` ✅ (7.8s); `go test ./internal/chess/ -run 'TestMinipro1|Perft' -count=1` ✅.
- Stres (`MINIPRO_RACE=0`): `go test ./internal/realtime/ ./internal/chess/ -run 'TestMinipro9|TestMinipro5|TestMinipro2SAN' -count=5 -cpu=1,2,4,8` ✅. **Race doğrulaması CI'a devredildi** (MINIPRO-10).
- Yük koşuları: 50/100/250/500 oyuncu × 30sn koşuldu (ek bölüm tablosu); sunucu her kademede goroutine=15/FD=8 tabanına saniyeler içinde döndü (sızıntı yok).

## Varsayımlar
- **Benchtime azaltımı:** talimattaki komut varsayılan benchtime ile telefonda 13+ dk sürdü (ai paketi tek başına 275s); protokol "tek komut ~10 dakikayı aşmasın, küçült" dediği için önce/sonra ikisi de `-benchtime=200ms -count=10` ile koşuldu (ns/op medyanları benchtime'dan bağımsız karşılaştırılabilir).
- **benchstat yok:** `go install` ile kurulmadı; karşılaştırma dosyalarından elle medyan tablosu üretildi (ek bölüm). Ham veriler dosyalarda duruyor, MINIPRO-10/CI benchstat koşabilir.
- **Yük aracı çifti kilit-adımlı oynatır:** iki koltuk aynı goroutine'de dönüşümlü hamle yapar (ply senkronu deterministik, SSE'siz). Sunucunun gördüğü yük (HTTP POST hamle yolu + snapshot + publish) oyuncu-başına-goroutine tasarımıyla aynıdır; fark yalnızca istemci tarafı eşzamanlılığındadır.
- **Kaynak IP:** her oyuncu ayrı 127/8 kaynak adresi kullanır; bind reddedilirse istemci varsayılan adrese düşer (uyarısız yedek; bu ortamda çalıştı, ilk koşuda limit 0).
- **`findSANMove` eşdeğerliği:** üretilmiş SAN kanonik olduğundan normalizeSAN'ın tam geçişi yerine yalnız suffix+`=B` indirgemesi yeterli (MINIPRO-2 paketi + fuzz korpusları yeşil kanıtı). `MoveToSAN`'daki düz kopya da hash okunmadığı için eşdeğer.
- **Hedef yorumu:** "250 oyuncuda p99<150ms" hedefi bu telefonda/proot'ta **sağlanamadı** (435ms); hata <%0.1 (0%) ve sızıntısızlık hedefleri sağlandı. Hedefin gerçek sunucu donanımında yeniden ölçülmesi gerekir.

## MEVCUT DEĞİL / ertelenenler
- **WebSocket MEVCUT DEĞİL** (MINIPRO-5): "bir kez serileştirip herkesle paylaş" maddesi SSE karşılığıyla denetlendi — durum event'i izleyici başına `RoomEventForViewer` ile filtreleniyor (özel koltuk görünümü), paylaşılabilir tek serileştirme yok; filtrelenmiş yol zaten event başına bir kez marshal edip abonelere gönderiyor (hub Event.Data raw JSON paylaşılıyor). SSE `send()`'deki `fmt.Sprintf` parçaları mikro-kalıyor, dokunulmadı.
- **pprof HTTP endpointi MEVCUT DEĞİL** (güvenlik: yokluğu doğru). Yük izlemesi `/api/metrics` runtime alanlarıyla yapıldı; GC duraklama toplam süresi (`PauseTotalNs`) endpointte yok — yalnız `numGC` var; istenirse tek alanla eklenebilir, bu görevde gerek duyulmadı.
- **Replay bayt tavanı ertelendi** (#43): 256'lık sayı tavanı yerine bayt bütçesi önerisi ürün kararı ister (MINIPRO-5 reconnect semantiği).
- **benchstat** bu ortamda yok → elle tablo (yukarıda).
- **README'ye yük komutu** eklenmedi: kabul "README/rapora" diyor; komut bu raporda + `cmd/loadtest` doc-comment'inde. README şişirmemek için bilinçli.

## Sonraki görevler için notlar
- MINIPRO-10 (CI): bench adımı eklenecekse `-benchtime` telefondaki gibi kısıtlı tutulmalı (CI'da tam süre de olabilir); `-race` + `-tags=heavy` perft burada planlandığı gibi. `cmd/loadtest` CI'da ephemeral sunucuyla 50 oyunculuk smoke kademe olarak koşulabilir (hata<%0.1 + goroutine dönüşü assert'iyle).
- Nivel: PGN import artık 240 ply'da ~17ms; büyük PGN veritabanı (binlerce oyun) hâlâ doğrusal replay maliyetinde — gerekirse ileride streaming parser ayrı görev.
- Hub replay bayt tavanı ve oda başına bellek, 500+ oda hedefleniyorsa MINIPRO-10/final raporda kapasite notu olarak taşınmalı.

## (Prompt dosyasındaki "RAPOR EK BÖLÜMÜ")

### Benchmark karşılaştırma tablosu (medyan `count=10`, `-benchtime=200ms`; kaynak: bench_once.txt → bench_sonra.txt)

| Benchmark | ns/op önce → sonra | B/op önce → sonra | allocs/op önce → sonra |
|---|---|---|---|
| BenchmarkPGNParse | 101750621 → 16935025 (−83.4%) | 8877979 → 1191436 | 61600 → 6106 |
| BenchmarkFENParse | 8296 → 4319 (−47.9%) | 224 → 96 | 17 → 1 |
| BenchmarkFromFEN | 6246 → 3906 (−37.5%) | 194 → 96 | 13 → 1 |
| BenchmarkFENGenerate | 5996 → 1436 (−76.1%) | 376 → 80 | 21 → 1 |
| BenchmarkSAN | 1175718 → 1204448 (+2.4%, gürültü) | 58661 → 58528 | 134 → 86 |
| BenchmarkHubPublishFanout | 3329 → 2639 (−20.7%) | 131 → 0 | 0 → 0 |
| BenchmarkMoveGen | 26882 → 30658 (+14.0%, gürültü) | 1536 → 1536 | 1 → 1 |
| BenchmarkGenerateLegalMoves | 21108 → 27496 (+30.3%, gürültü) | 1536 → 1536 | 1 → 1 |
| BenchmarkPerft/StartD4 | 134337214 → 149471550 (+11.3%, gürültü) | 14320156 → 14320184 | 9323 → 9323 |
| BenchmarkPerft/KiwipeteD4 | 2323327551 → 2555858853 (+10.0%, gürültü) | 153523592 → 153523704 | 99954 → 99954 |
| BenchmarkMakeUnmake | 182 → 183 | 0 → 0 | 0 → 0 |
| BenchmarkGameStateJSON | 27772 → 27322 (−1.6%, gürültü) | 1840 → 1840 | 2 → 2 |
| BenchmarkRatingUpdate | 12661 → 3922 (−69% ⚠️ artefakt) | 0 → 0 | 0 → 0 |
| BenchmarkMatchmaking | 1140920 → 1067957 (−6.4%) | 21944 → 21944 | 4 → 4 |
| BenchmarkIsSquareAttacked | 239 → 227 (−5.0%, gürültü) | 0 → 0 | 0 → 0 |
| BenchmarkComputeHash | 559 → 779 (+39.3%, gürültü) | 0 → 0 | 0 → 0 |
| BenchmarkLegalMoveScan | 9454 → 10630 (+12.4%, gürültü) | 1536 → 1536 | 1 → 1 |
| BenchmarkAPIHandlerConfig | 20432 → 24512 (harness düzeltmesi sonrası; önce FAIL) | 6788 → 6789 | 26 → 26 |

Gürültü notu: bu telefonda 200ms'lik aynı bench arka arkaya ±%25 oynuyor (yalıtılmış tekrar koşusunda `BenchmarkGenerateLegalMoves` 24.6–34.4k ns aralığı verdi; before tablosundaki aynı fonksiyonun iki eşdeğer bench'i bile %27 ayrıydı). Bu yüzden %5 altı farklar talimat gereği "gürültü" sayıldı; movegen/perft/rating farkları iddia edilmiyor — özellikle `BenchmarkRatingUpdate`'deki −%69, rating koduna **hiç dokunulmadığından** termal/paralel-paket artefaktı olarak ayrıca işaretlendi. Deterministik kanıt allocs/op ve B/op değerleridir (PGNParse/FEN/hub). Perft sayıları optimizasyon sonrası MINIPRO-1 paketiyle birebir doğrulandı (ek doğrulama aşağıda).

Profil özeti (chess, karışık bench profili): CPU flat ilk 3 — `IsSquareAttacked` %20.7, `MakeMove` %10.7, `Square.valid` %7.2; cum. `MoveToSAN` %48.6, `FromFEN` %14.3, `kingSafeAfterMove` %26.7. Mem alloc_space ilk — `GenerateLegalMoves` %72 (zorunlu dönüş dilimi), `strings.makeGenericReplacer` %8.0 + `trieNode.add` %7.1 (normalizeSAN başına replacer; düzeltildi), `strings.Fields` %3.5.

### Yük testi sonuç tablosu (`cmd/loadtest`, 30 sn kademeler, `dusunme-ms=100`, sunucu+istemci aynı telefon/proot)

| Oyuncu | Hamle/sn | p50 (ms) | p95 (ms) | p99 (ms) | Hata % | Bellek (bitiş heapMB*) | Not |
|---|---|---|---|---|---|---|---|
| 50 | 208.7 | 15 | 38 | 76 | %0.07† | 120 | hedef p99 sağlandı |
| 100 | 323.5 | 53 | 91 | 117 | %0.13† | 207 | plato başlıyor |
| 250 | 310.0 | 286 | 359 | 435 | %0.00 | 683 | hedef p99 sağlanamadı |
| 500 | 342.3 | 612 | 789 | 899 | %0.00 | 641 | plato; 502 açık FD < 4096 |

\* heapMB, kademeler boyunca biriken odalarla (TTL süpürmeden) `HeapAlloc` ölçümüdür; kademe bitiminde goroutine sayısı 15'e ve açık FD 8'e **her seferinde saniyeler içinde döndü** (sızıntı yok kanıtı). † 50/100 hata oranları, araç düzeltmesi öncesi (süre-sonu yarım hamleler dahil) koşularındır; aynı koşularda sunucu `requests4xx` deltası 0'dı (sunucu reddi yok). 250 temiz tekrarı (araç düzeltmesi sonrası) %0.00'dır: hamle 9297, kopan bağlantı 0, hız sınırı 0. Kırılma noktası: throughput 100 oyuncuda ~323 hamle/sn'de sabitleniyor; yukarısı kuyruk gecikmesi. Hedef değerlendirmesi: hata <%0.1 ✅ (250'de 0), sızıntısız dönüş ✅, 250 oyuncuda p99<150ms ❌ (435ms, bu cihaz/proot koşulunda).
