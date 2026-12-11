# MINIPRO-4 Raporu — Eşzamanlılık: yarışlar, kilitlenmeler, goroutine sızıntıları
DURUM: TAMAMLANDI

## Başlangıç durumu
- Ortam: `MINIPRO_ORTAM=proot-ubuntu`, `MINIPRO_RACE=0`, `GOFLAGS=-p=2`, go1.26.8 linux/arm64, `go.mod` bağımlılıksız.
- Başlangıç: `go build ./...` ✅; `go vet ./...` ✅; `go test -short -count=1 ./...` tüm paketlerde ✅ (root 2.1s, ai 28.8s, cluster 15.2s, server 49.4s). `MINIPRO_RACE=0` olduğu için yarış dedektörü yerine kanıtlı statik inceleme + invariant'lı stres (`-count=50 -cpu=1,2,4,8`) yapıldı; **race doğrulaması CI'a devredildi** (errors.md #5, MINIPRO-10 CI'a ekler).
- Mevcut eşzamanlılık testleri vardı (`race_harness_test.go`, `race_broadcast_test.go`, `shutdown_test.go`, `audit_runtime_lifecycle_test.go`, `accounts_concurrent_test.go`, `session_epoch_test.go`, arena/simul/series testleri) ama hiçbiri arena kalıcılığı, TT yeniden boyutlandırma, cluster pending temizliği, Ably goroutine ömrü, review iş durumu veya SSE shutdown drenajını invariant'larıyla kanıtlamıyordu.

## Yapılanlar
- **Envanter + statik inceleme:** üretimdeki tüm `go` başlatmaları (32 nokta), Mutex/RWMutex/Once/WaitGroup'lar, kanal yapımları, ticker/timer'lar, atomic kullanımlar ve context zincirleri çıkarıldı; paylaşılan durum tablosu (ek bölüm) ve kilit-sırası grafiği kanıtlı incelendi: `Manager.mu → (bırak) → Game.mu`, `RoomManager.mu → Room.mu → Game.mu`, `publishMu → Room.mu → Game.mu → hub.mu`, `Arena.mu → {RoomManager.mu/Room.mu (eşleştirme), hub.mu (yayın), persistMu}`, `MatchmakingService.mu → Queue.mu`, `epochWriteMu → epochMu → (bırak) → epochIO`, `diskMu → FileStore.mu`, `evaluator.mu → Game.mu (abandonJob; döngü yok çünkü Submit spawn eden taraf Game.mu tutarken evaluator.mu beklemiyor)`, `reviewsMu → reviewJob.mu`. Kapalı kanala gönderim/doble-close/nil-kanal beklemesi, döngü değişkeni yakalama (go 1.22 semantiği + açık parametreler), kilit altında IO/kanal gönderimi, `defer Unlock`, value-receiver Mutex kopyası (`go vet` copylocks temiz) ve context dinlemeyen goroutine'ler tek tek kontrol edildi.
- **Arena kalıcılık yarışı düzeltildi** (#12): `snapshotArena` artık derin kopya yapıyor.
- **TT yeniden boyutlandırma yarışı düzeltildi** (#13): geometri `atomic.Pointer[ttTable]` ile tek atomik yayın; store/probe/fill/clear/hint-export tek tutarlı `(shards, mask, bits)` anlık görüntüsü okuyor.
- **Cluster pending sızıntısı düzeltildi** (#14): timeout/cancel'da `abandonPending` kaydı topluyor.
- **Ably mirror goroutine sızıntısı düzeltildi** (#15): `ablyTransport.Close()` + shutdown yolunda (`CancelAISearches`) kapatma.
- **Review iş durumu kilidi düzeltildi** (#16): `reviewJob.mu` + `fail/complete/snapshot`.
- **Graceful shutdown düzeltildi** (#17): SSE handler'ları server context'ini dinliyor; `runServer` background context'i HTTP drenajından önce iptal ediyor.
- **Kilitsiz okumalar düzeltildi** (#18): simul seat çözümü, `authorizeGame` ownerID, difficulty persona yakalama, `HostIDForSession`, game-over hook'unda `hostColor`.
- 17 yeni stres/regresyon testi eklendi (aşağıda); hiçbiri üretimde `time.Sleep` ile zamanlama tahmini yapmıyor (sızıntı testlerindeki kısa yoklama döngüleri ve TT stresindeki 300ms'lik koşu penceresi hariç — ikisi de "zamanında bitmeli" invariant'ı, hız ölçümü değil). Deadlock'lar testlerde watchdog (`runWithTimeout`) ile okunabilir başarısızlığa çevrildi.
- `errors.md`'ye #12–#18 ve MINIPRO-4 ek bölümü eklendi.

## Bulunan hatalar
1. **Arena snapshot canlı haritaları alias'lıyordu** → belirti: eşzamanlı join/tick sırasında `PersistAll` içindeki `json.Marshal` fatal concurrent-map hatasıyla çöktü (stres koşusunda üretildi) → kök neden: `snapshotArena` sığ kopyalıyordu; `PersistAll`/`RecordResult` snapshot'ı `ArenaManager.mu` bırakıldıktan **sonra** marshal ediyordu → düzeltme: derin kopya (`arena.go:snapshotArena`) → test: `TestMinipro4ArenaSnapshotIsDeepCopy` (deterministik kırmızı→yeşil), `TestMinipro4ArenaPersistStress`. **Şiddet: yüksek** (sunucu çökmesi).
2. **TT resize okuyucularla yarışıyordu** → belirti: `panic: index out of range [15] with length 4` (`TTFill`) → kök neden: `ttStore` slice başlığı ve `ttEntryMask` senkronsuz okunuyordu; eski längth/mask yeni tabloyla karışabiliyordu → düzeltme: `atomic.Pointer[ttTable]` tekli yayın (`tt.go`, `tt_wire.go`) → test: `TestMinipro4TTConfigureRace` (öncesi panic, sonrası temiz; yerleşmiş durumda store/probe gidiş-dönüşü invariant'ı).
3. **Cluster pending kayıtları timeout'ta sızıyordu** → belirti: sessiz worker'a karşı 20 root hamlesi sonrası `ActiveJobs=20` → kök neden: job goroutine'u timeout/cancel yolunda `pending` kaydını silmiyordu → düzeltme: `abandonPending` (`protocol.go`, `deliverResult` ile `m.mu` altında seri) → test: `TestMinipro4MasterPendingJobsReapedOnTimeout` (kırmızı: 20 kayıt → yeşil: 0, geç sonuç no-op).
4. **Ably REST mirror goroutine'u hiç duramıyordu** → kök neden: goroutine `restQ`'yu range'liyordu, kanalı kapatan yoktu; transport başına 1 goroutine sızıntısı → düzeltme: stop kanalı + WaitGroup'lu `Close()`, publish/kapatma `mu` altında seri; `CancelAISearches` transport'u kapatıyor → test: `TestMinipro4AblyTransportCloseStopsGoroutine` (Close öncesi derleme hatası = API yokluğu kırmızısı; sonrası idempotent Close + Close sonrası publish'de panic yok + goroutine sayısı tabana dönüş).
5. **reviewJob alanları kilitsiz okunuyordu** → kök neden: worker `status/review/err` yazarken handler'lar `currentReviewJob` sonrası kilitsiz okuyordu; "complete + nil review" görüntüsü teorik olarak mümkün (statik kanıt; invariant stresi öncesi de geçiyordu çünkü arm64 görünürlüğü burada cömertti) → düzeltme: `reviewJob.mu` + snapshot yardımcıları → test: `TestMinipro4ReviewJobSnapshotConsistency`.
6. **SSE akışları shutdown context'ini dinlemiyordu** → belirti: açık SSE ile `http.Server.Shutdown(5sn)` hep `context deadline exceeded` döndü → kök neden: 6 akış handler'ı yalnız request context + transport kanalını dinliyordu; `runServer` background context'i drenajdan **sonra** iptal ediyordu → düzeltme: `Manager.shutdownCtx` (APIHandler'da construction'da bir kez yayın) + handler select'lerine shutdown dalı + `runServer`'da önce `stopBackground()` → test: `TestMinipro4GracefulShutdownIntegration` (öncesi 5sn timeout kırmızısı → sonrası prompt drenaj, flush sonrası kalıcılık, goroutine sızıntısız).
7. **Kilitsiz alan okumaları** → `Simul.Move` seat/board çözümünü `s.mu`'sız yapıyordu (`Joined`/`SeatToken` Join ile yarış); `authorizeGame` `ownerID`'yi kilitsiz okuyordu (reset ile yarış); `handleSetDifficulty` yanıtında `g.Settings.Persona` kilit bırakıldıktan sonra okunuyordu; `HostIDForSession` ve hook içindeki `hostColor(room)` kilitsizdi → hepsi sahip kilidi altında okuyor → testler: `TestMinipro4SimulConcurrentJoinAndMove`, `TestMinipro4AuthorizeGameConcurrentReset` + statik kanıt.

## Eklenen/değişen testler
- `internal/server/minipro4_concurrency_test.go` (yeni): `TestMinipro4ArenaSnapshotIsDeepCopy`, `TestMinipro4ArenaPersistStress`, `TestMinipro4RoomConcurrentDuplicateMoves` (10 ply × 100 eşzamanlı deneme = 1000 deneme, ply başına tam 1 başarı + ledger invariant'ı), `TestMinipro4RoomTerminalRace` (resign/abort/accept/tick yarışı, tek terminal sonuç), `TestMinipro4RoomCreateJoinDeleteStress` (500 oda, çift silme güvenli), `TestMinipro4MatchmakingServiceConcurrentPollLeave` (simetrik teslim invariant'ı), `TestMinipro4ReviewJobSnapshotConsistency`, `TestMinipro4EvaluatorStopRace`, `TestMinipro4RateLimiterJanitorStops`, `TestMinipro4SimulConcurrentJoinAndMove`, `TestMinipro4AuthorizeGameConcurrentReset`, `TestMinipro4GracefulShutdownIntegration` (gerçek `http.Server`, açık SSE + oynanmış oda, context iptali → Shutdown hatasız, flush kalıcılığı, goroutine tabana ≤ +4 dönüş). Ağır stres testleri `testing.Short()` ile korunuyor; deterministik regresyon testleri (derin kopya, graceful) her koşuda çalışıyor.
- `internal/matchmaking/minipro4_queue_test.go` (yeni): `TestMinipro4QueueConcurrentAddIfAbsentAndFind` (64 kimlik × 8 yarışmacı, tam 1 kabul + ayrık eşleşmeler), `TestMinipro4QueueConcurrentAddRemoveFind`.
- `internal/ai/minipro4_tt_test.go` (yeni): `TestMinipro4TTConfigureRace`.
- `internal/ai/cluster/minipro4_pending_test.go` (yeni): `TestMinipro4MasterPendingJobsReapedOnTimeout`.
- `internal/realtime/minipro4_ably_test.go` (yeni): `TestMinipro4AblyTransportCloseStopsGoroutine` (sahte RoundTripper, ağ yok).
- `minipro4_shutdown_test.go` (yeni, kök paket): `TestMinipro4StartBackgroundStopsOnCancel`.
- İki test invariant'ı düzeltildi (üretim hatası değil, test beklentisi): terminal yarışında misafirin `e7e5` hamlesi bitişten hemen önce meşru olarak düşebilir (1..2 ply aralığı); queue churn testinde yeniden eklenen kimlik ikinci kez eşleşebilir (invariant kayıt başına, benzersiz kimliklerle).

## Değişen dosyalar
- `internal/server/arena.go` (derin snapshot)
- `internal/ai/tt.go`, `internal/ai/tt_wire.go` (atomik TT yayını)
- `internal/ai/cluster/protocol.go` (`abandonPending`)
- `internal/realtime/realtime.go` (`ablyTransport.Close`, stop/WaitGroup/mu)
- `internal/server/manager.go` (`shutdownCtx`, `streamContext`, hook kilidi, transport Close kancası)
- `internal/server/review.go` (`reviewJob.mu`, snapshot yardımcıları)
- `internal/server/simul.go` (kilitli seat çözümü), `handlers.go` (`authorizeGame` kilidi + `shutdownCtx` yayını), `difficulty.go` (persona yakalama), `session.go` (`HostIDForSession` kilidi)
- `internal/server/{room,arena,battle,simul,tv}_handlers.go` (6 akış handler'ına shutdown dalı)
- `main.go` (shutdown sıralaması: önce background iptali)
- Testler: yukarıdaki 6 yeni dosya
- `errors.md` (#12–#18 + MINIPRO-4 ek bölümü), `docs/minipro/raporlar/minipro_4_rapor.md` (bu rapor), `MINIPRO_GOREVLER.md` (yalnızca MINIPRO-4 kutusu + Not, en son adımda)

## Doğrulama çıktısı
- Kırmızı koşular (düzeltmelerden önce): arena derin-kopya deterministik FAIL; arena stres marshal çökmesi; TT `index out of range [15] with length 4` panic; cluster `ActiveJobs=20`; graceful `Shutdown: context deadline exceeded after 5.001s`; Ably testi `Close undefined` derleme hatası. Sonra hepsi yeşil.
- `go build ./...` → ✅; `go vet ./...` → ✅ (golangci-lint kurulu değil; tam lint CI'da, MINIPRO-10).
- `go test -short -count=1 ./...` → ✅ tüm paketler (server 53.4s final koşu).
- Stres yerine kanıt (`MINIPRO_RACE=0`): `go test ./internal/server/ -run 'TestMinipro4(...altküme...)' -count=50 -cpu=1,2,4,8` → ✅ 152.3s; `go test ./internal/matchmaking/ ./internal/realtime/ . -run TestMinipro4 -count=50 -cpu=1,2,4,8` → ✅; `go test ./internal/ai/ -run TestMinipro4TTConfigureRace -count=50 -cpu=1,2,4,8` → ✅ 67.7s; `TestMinipro4RoomCreateJoinDeleteStress -count=20` → ✅ 16.6s; `TestMinipro4MasterPendingJobsReapedOnTimeout -count=10 -cpu=1,2,4,8` → ✅ 68.8s; `TestRunServerLifecycleAndLANOff|TestMinipro4StartBackgroundStopsOnCancel -count=3` → ✅. **Race doğrulaması CI'a devredildi** (MINIPRO-10, GitHub Actions linux/amd64 `-race` işi).
- `gofmt -l .` → temiz.

## Varsayımlar
- `Manager.shutdownCtx` APIHandler construction'ında bir kez yayınlanıyor ve öncesi `SetStore` ile aynı startup-only yayın desenini izliyor; handler'sız test manager'larında nil → `streamContext()` Background'a düşer.
- `CancelAISearches` artık Ably transport'unu da kapatıyor: fonksiyon zaten shutdown-only semantik taşıyordu (`tv.Close()` kalıcıydı); Ably mirror'ı kapanan bir manager tekrar kullanılırsa yalnız yerel hub teslimi sürer, dış mirror durur.
- `ConfigureTT` sözleşmesi genişletildi: artık eşzamanlı çağrı güvenli (yayın atomik); eski geometriye yazılan girdiler yetim kalır, bu kabul edilebilir sayıldı.
- 50×4 stres altkümesi telefon ısınma/süre sınırları için bölündü: pahalı iki senaryo (500-oda churn, sessiz-worker cluster) ayrı `count=20` / `count=10` (sonuncusu yine 4 CPU değeriyle) koşuldu; kalan tüm MINIPRO-4 testleri tam `count=50 -cpu=1,2,4,8` koştu.
- Terminal-yarış invariant'ı: bitişle yarışan meşru misafir hamlesi bitişten önce düşebilir; 1..2 ply + önek SAN + sonuç sabitliği kanıtlandı.
- Graceful testinde goroutine tabanı, evaluator pool'unu ısıttıktan sonra ölçülüyor; tolerans +4 (runtime/transport artıklarının temizlenme gecikmesi için).

## MEVCUT DEĞİL / ertelenenler
- **LAN servis goroutine'larına join yok:** `lan.Service.Close` sahip olunan soketi kapatıyor; `readLoop` 1sn read-deadline'ı arasında, `advertiseLoop` ctx/done select'inde çıkıyor ama kimse beklemiyor. Süreç çıkışıyla sınırlı; servis-içi testlerde sahte conn bloklayabilir. Öneri: Service'e WaitGroup + `Close` içinde join (sahte conn'ların da kapanışta serbest kalması için okuma tarafında deadline kontratı).
- **Arena `persistLocked` yolu hâlâ `Arena.mu` altında disk IO yapıyor** (`Create`/`UpdateSettings`/`HostAction`); `RecordResult` yolu optimize edilmiş durumda. Kilit-sırası tutarlı (`mu → persistMu`), deadlock yok; sadece yavaş diskte arena işlemleri bloklanır. Öneri: bu üç çağıranı da snapshot-al-kilit-bırak desenine çevir.
- **Cluster `Conn` yazma deadline'ı paylaşılan durumda:** `Master.Search` iş gönderirken worker conn'una write-deadline koyuyor; aynı conn'a heartbeat gönderen handleConn goroutine'u ile aynı deadline penceresini paylaşıyor. `Conn.Send` yazma kilidiyle seri olduğu için bellek yarışı yok ama deadline sızıntısı heartbeat'i etkileyebilir. Öneri: `Conn.SendWithDeadline` (deadline + send + clear aynı kilit altında).
- **`hostColor()` sözleşmesi örtük:** çağıranların `room.mu` tutması gerekiyor; hook artık kilitliyor ama isim bunu söylemiyor. Öneri: `hostColorLocked` yeniden adlandırma + kilitli sarmalayıcı (MINIPRO-5/10 race CI geldiğinde taranabilir).
- **`acquireSearchSlot` kontratı:** sıfır deadline + nil cancel + dolu semafor sonsuz bekler; üretim çağıranları gerçek cancel/deadline veriyor. Dokümante edilmiş kontrat olarak bırakıldı.
- UCI `infinite` beklemesindeki `time.After(24h)` timer'ı search bitene kadar yaşar (küçük bellek notu); davranış hatası yok.
- `Manager.Flush` oda oyunlarını **yazmıyor**; oda dayanıklılığı oyun-başı `persistTransitionLocked`'a dayanıyor (kabul edilmiş hamleler kalıcı, hamlesiz odalar salt süreç-içi). Graceful testindeki kalıcılık kanıtı bu yola dayanıyor.

## Sonraki görevler için notlar
- MINIPRO-5 (WebSocket): SSE akışları artık shutdown context'ini de dinliyor; yeni akış handler'ı eklenirse `mgr.streamContext().Done()` dalı kalıbı kullanılmalı. Hub'ın yavaş istemci politikası (dolu tampon = düşür) ve tek-close invariant'ları korunmalı.
- MINIPRO-6 (derece/eşleştirme): queue katmanı `AddIfAbsent` + `Find` atomikliğiyle kanıtlı; servis katmanı `poll/leave` simetrisi yeşil. Derece güncellemesinin çift-kayıt atomikliği ayrı konu (finalize tekilliği oda katmanında kanıtlı).
- MINIPRO-10 (CI): bu dosyanın tüm MINIPRO-4 testleri `-race` ile CI'da ilk kez gerçek yarış kanıtını üretecek; özellikle `TestMinipro4ReviewJobSnapshotConsistency`, `TestMinipro4SimulConcurrentJoinAndMove`, `TestMinipro4AuthorizeGameConcurrentReset` ve TT stresi race-detektörle yeniden koşulmalı (burada yalnız invariant'ları doğrulandı). LAN join ve arena persistLocked-IO ertelenenleri orada ele alınabilir.

## RAPOR EK BÖLÜMÜ

### Paylaşılan durum envanteri
| Durum | Yazıcılar | Okuyucular | Kilik |
|---|---|---|---|
| `Manager.games` | Create, RestoreGames, CleanupGames(ph2) | Get, TickClocks, Flush, CancelAISearches (kısa RLock anlık görüntüsü) | `Manager.mu` |
| `Game.*` (pos/history/san/hashes/clock/result/gen/eval) | applyMove, reset, AI callback (gen+hash denetimli), evaluator callback | state/Snapshot/PGN (hepsi `g.mu` altında) | `Game.mu` |
| `Room.*` (seatlar, Started, Version, premove, takeback, draw) | Join/Start/Move/Action/Ping/Sweep/Leave | Snapshot/Broadcast/TV | `Room.mu` (`RoomManager.mu → Room.mu → Game.mu`) |
| `RoomManager.rooms`, giftAt | Create/Delete/SetStore | Get/Count/Tick/Sweep (RLock kopya) | `RoomManager.mu`; `publishMu` yayın+snapshot'ı seriler |
| hub `seq/subs/buffer/closed` | Publish, CloseRoom, Subscribe-cancel | Replay, SSE handler'ları | `hub.mu`; gönderim non-blocking (yavaş tüketici düşürülür) |
| Arena `arenas`, oyuncular/eşleşmeler, rng | Create/Join/Pair/RecordResult/Tick/HostAction | State/PublicArenas/FairPlay (RLock) | `ArenaManager.mu`; kalıcılık `persistMu` (`mu→persistMu`) |
| Eşleştirme kuyruğu + delivered | join/poll/leave/Sweep | poll | `MatchmakingService.mu → Queue.mu` |
| Session local + epochs | Issue/Revoke/RevokeAll | Validate/AuthorizeSeat | `Session.mu`; epoch `epochMu`+`epochWriteMu` (IO kilit dışında) |
| Hesaplar | Register (kullanıcı adı kontrolü+ekleme atomik) | Login/Find | `AccountService.mu` → store `diskMu→mu` |
| Dereceler | RatingService.Record | Get (store) | `RatingService.mu` (RMW serisi) |
| FileStore snapshot haritaları | commit apply'ları | Get*/List* | `mu` (RW); fiziksel yazma `diskMu` (`diskMu→mu`) |
| Rate-limit kovaları + chat limiter | allow (istek yolu) | janitor sweep | limiter `mu` (janitor server ctx'inde) |
| TV featured/subscribers/reactions | Snapshot/React/Close | Current/SSE | `TVService.mu` (yaprak kilit; kanal gönderimi non-blocking) |
| Evaluator kuyruğu | Submit (oyun goroutine'larından) | 2 worker, Stop drenajı | `Evaluator.mu` (+ stopped bayrağı); Stop/Submit serisi |
| Review işleri | worker goroutine, puzzle generator | HTTP poll (snapshot) | harita `reviewsMu`; alanlar `reviewJob.mu`; WG shutdown join |
| TT shard'ları + geometri | arama goroutine'ları (shard `mu`), ConfigureTT (atomik yayın) | probe/export | shard `mu` + `atomic.Pointer` |
| Kitap/ECO RNG, indexler | BookMove/OpeningMove (yalnız RNG çekişi kilitli) | Lookup | `bookMu`/`ecoMu`; polyglot `bookConfigMu`; girdiler salt-okur |
| Paralel arama outcomes | worker'lar kendi indeksine | ana goroutine (WG join) | WG + `reportMu` (reporter serisi) |
| UCI engine durumu | komut döngüsü | search goroutine (klonlanmış pos/history) | `searchMu`; stdout `writeMu` |
| Cluster Master workers/pending/stats | handleConn/deliver/abandon | acquireWorker/Status | `Master.mu`; soket yazımı `Conn.writeMu`; job kanalı cap=1 |
| Cluster worker inFlight/cache/cancelJobs | ana döngü + job goroutine'ları | heartbeat ticker | worker `mu`; sayaç WG |
| LAN peers/rates | readLoop | Peers/Status/advertiseLoop | `Service.mu`; döngüler ctx+done |
| tb4/tb5 iş durumu | HTTP tetikleyiciler | Status | `mu` + slots kanalı (2) + WG |
| Semaphore'lar (scanner/analysis/ai search) | handler'lar | — | kanal kapasitesi; kazanım non-blocking ya da ctx'li |
| Battle/Rush/Rematch/League/Quest/Variant/Audit/Spectator | servis metotları | snapshot metotları | servis `mu` (+ bellek depolarının kendi `mu`'su, FileStore'a delege) |

### Bulunan yarış/deadlock/sızıntı listesi
| Konum | Senaryo | Düzeltme | Test |
|---|---|---|---|
| `internal/server/arena.go: snapshotArena` + `PersistAll`/`RecordResult` marshal'ı | kilit bırakıldıktan sonra canlı `Players`/`Pairings` haritalarını marshal → fatal concurrent map bozulması | derin kopya snapshot | `TestMinipro4ArenaSnapshotIsDeepCopy`, `TestMinipro4ArenaPersistStress` |
| `internal/ai/tt.go: shardFor/TTStoreGen/TTFill` ↔ `ConfigureTT` | resize sırasında eski mask/yeni tablo → index-out-of-range panic | `atomic.Pointer[ttTable]` tekli yayın | `TestMinipro4TTConfigureRace` |
| `internal/ai/cluster/protocol.go: Master.Search` job goroutine'ları | sessiz worker'da timeout → `pending` kaydı/kanal sonsuza dek kalıyor | `abandonPending` (m.mu altında reap) | `TestMinipro4MasterPendingJobsReapedOnTimeout` |
| `internal/realtime/realtime.go: ablyTransport` mirror goroutine'u | `restQ` hiç kapanmıyor → transport başına goroutine sızıntısı | `Close()` (stop+WG+idempotent), shutdown'da kapatma | `TestMinipro4AblyTransportCloseStopsGoroutine` |
| `internal/server/review.go: reviewResponseFromJob/handleGameReview` | worker yazarken handler kilitsiz `status/review/err` okuyor | `reviewJob.mu` + `snapshot()` | `TestMinipro4ReviewJobSnapshotConsistency` |
| 6 SSE handler + `main.go: runServer` shutdown sırası | açık SSE → `Shutdown` hep timeout; handler ctx dinlemiyor | `Manager.shutdownCtx` + stream select dalı + önce background iptali | `TestMinipro4GracefulShutdownIntegration`, `TestMinipro4StartBackgroundStopsOnCancel` |
| `internal/server/simul.go: Move` seat çözümü | `Joined/SeatToken` kilitsiz okuma, Join yazımıyla yarış | çözüm `s.mu` altında | `TestMinipro4SimulConcurrentJoinAndMove` |
| `handlers.go: authorizeGame`, `difficulty.go`, `session.go: HostIDForSession`, `manager.go` hook | `ownerID`/`Persona`/`Host`/`Host.Color` kilitsiz okumalar | sahip kilidi altında okuma/yakalama | `TestMinipro4AuthorizeGameConcurrentReset` |

Deadlock bulgusu yok: incelenen kilit sıralarının tamamı tutarlı (yukarıdaki grafik), tekil-close ve tekil-finalize invariant'ları kanıtlı; stres testlerindeki watchdog'ların hiçbiri tetiklenmedi. Kalan sızıntı adayları (LAN join yokluğu, UCI 24s timer'ı) yukarıda ertelenenler olarak kayıtlı.
