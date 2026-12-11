# MINIPRO-5 Raporu — Gerçek zamanlı çok oyunculu: WebSocket protokolü ve dayanıklılık
DURUM: TAMAMLANDI

## Başlangıç durumu
- Ortam: `MINIPRO_ORTAM=proot-ubuntu`, `MINIPRO_RACE=0`, `GOFLAGS=-p=2`, go1.26.8 linux/arm64, `go.mod` bağımlılıksız (yalnızca stdlib). Başlangıç: `go build ./...` ✅, `go vet ./...` ✅, `go test -short -count=1 ./internal/server/ ./internal/realtime/` ✅ (server 53.2s, realtime 0.08s). `MINIPRO_RACE=0` olduğundan -race koşulmadı; invariant'lı stres (`-count=50 -cpu=1,2,4,8`) yapıldı, **race doğrulaması CI'a devredildi** (errors.md #5, MINIPRO-10).
- Keşif özeti: **WebSocket yok.** `grep` ile tüm repoda `Sec-WebSocket-`/`Upgrade` araması sıfır sonuç verdi; el yazısı WS çerçeve kodu da yok. Gerçek zamanlı katman üç parçalı: (1) otoriter HTTP POST'lar (hamle/aksiyon), (2) SSE yayınları (`GET /api/room/events` ve `GET /api/rooms/{id}/stream`; arena/battle/simul/tv için kardeş SSE uçları), (3) isteğe bağlı Ably REST aynası (sunucu `room:{id}` kanalına publish eder, tarayıcı scoped token ile abone olur; hamleler yine HTTP'den gider). Taşıma çekirdeği `internal/realtime` hub'ıdır: oda başına artan `seq`, 128 kapasiteli abone kanalları, 256 olaylık replay tamponu. Oda durumu `RoomState.version` ile sürümlenir; web istemcisi (`web/shared.js`) EventSource'un otomatik yeniden bağlanmasına, replay'e, seq boşluğu dedektörüne (`refreshState`) ve version dedup'una dayanır. Bu mimaride RFC 6455 maddeleri (maskeleme, fragmentation, kontrol çerçeveleri) **uygulanamaz — MEVCUT DEĞİL**; aşağıdaki dayanıklılık maddeleri SSE+HTTP protokolüne birebir uygulandı.

## Yapılanlar
- **Protokol belgelendi** (ek bölüm): istemci→sunucu HTTP mesajları, SSE çerçeve tipleri, Ably aynası, hata kodları/statüleri, boyut ve hız sınırları.
- **Sunucu otoritesi negatif testlerle kanıtlandı:** sıra dışı oyuncu, yasak hamle, jetonsuz public seat-id, spectator hamlesi, başlamadan hamle ve sahte `fen/result/clocks` alanları taşıyan hamleler tablo testiyle geçildi; uydurma alanlar yoksayılıyor, sonuç hep motorun durumu.
- **Ply/idempotency mekanizması eklendi (geriye uyumlu):** `POST /api/room/move` artık opsiyonel `ply` alanı kabul ediyor (hamle öncesi beklenen ply sayısı). `RoomManager.MoveDropWithPly` bunu `room.mu`+`Game.mu` altında tutarlılık kontrolünden **önce** denetliyor: düşükse `stale ply`, yüksekse `future ply` — ikisi de tahtaya dokunmadan reddediliyor ve yanıta güncel durum anlık görüntüsü ekleniyor (istemci senkronize edebilsin). `ply` göndermeyen eski istemciler aynen çalışır.
- **Bağlantı kopması/yeniden bağlanma kanıtlandı:** SSE kopma → `Last-Event-ID` ile replay + `hello` tam durum eşitleme (FEN/hamle listesi, iki saat, version); koltuk süresi dolması (`SweepStale`) saati duraklatıyor, yanlış reclaim token'ı reddediliyor, doğru token + ping saatleri sürdürüyor. İki sekme aynı koltukta birlikte yaşıyor (paylaşılan-koltuk politikası) ve ikisi de yayınları alıyor.
- **Geri baskı düzeltildi:** dolan hub kuyruğu artık olayı sessizce düşürmüyor; yavaş abone **bağlantı kesiliyor** (kanal kapatılıyor), SSE handler dönüyor, istemci replay+hello ile eşitleniyor. Yayıncı ve diğer aboneler hiç bloklanmıyor. Bu, MINIPRO-4 raporundaki "dolu tampon = düşür" notunu MINIPRO-5 §5 gereği supersede eder.
- **Atomik subscribe+replay:** `Transport.SubscribeWithReplay` replay anlık görüntüsünü ve aboneliği tek hub kilidi altında alıyor; iki oda SSE handler'ı buna geçti. Eskiden Subscribe→Replay arası pencerede tek olay iki kez teslim edilebiliyordu.
- **Heartbeat kanıtlandı:** `/stream` uç noktası saniyede `event: tick` (`serverNow`) üretiyor; `/events` 15 sn'de `: keepalive` yorumu gönderiyor; her yazıda 30 sn write deadline var. Koltuk varlığı istemcinin 8 sn'lik `/api/room/ping`'ine bağlı (SSE bağlantısının kendisi koltuğu `Connected` yapmaz).
- Beş entegrasyon senaryosu (a–e) gerçek `httptest` sunucusu + gerçek HTTP/SSE istemcileriyle otomatikleştirildi; beklemeler hep mesajla sınırlı zaman aşımıyla, `time.Sleep` tahmini yok.
- `errors.md`'ye #19–#21 ve MINIPRO-5 ek bölümü eklendi.

## Bulunan hatalar
1. **Hamlede ply/idempotency yoktu** → belirti: gelecek ply iddiasıyla (ply=1, tahta boşken) gönderilen ilk hamle 200 ile kabul edildi (alan yoksayılıyordu); çift teslim ancak yanlışlıkla "not your turn"a çarpıyordu → kök neden: `RoomRequest`'te sıra alanı yoktu, ret yalnızca yan etkisel turn/yasal­lık kontrolünden geliyordu → düzeltme: `Ply *int` + `ErrStalePly`/`ErrFuturePly` kapısı (`dto.go`, `room.go`, `room_handlers.go`) → test: `TestMinipro5PlyIdempotency` (öncesi kırmızı: future ply kabulü; sonrası yeşil). **Şiddet: orta.**
2. **Yavaş hub abonesi açık akışta sessizce olay kaybediyordu** → belirti: hiç okumayan abonenin kanalı 128'de dolunca olaylar `select/default` ile düşürülüyor ama abonelik/akış açık kalıyordu; istemci süresizce güncel olmayan durumda kalabiliyordu (kırmızı test: "stream still open after 128 buffered events (silent drop)") → kök neden: hub politikası düşürmekti → düzeltme: kuyruk dolunca abone haritadan silinip kanalı kapatılıyor (`realtime.go:publishSequenced`, tek-kapatma koruması unsubscribe yolu ile paylaşımlı) → test: `TestMinipro5HubSlowSubscriberClosed`. **Şiddet: orta.**
3. **Subscribe/Replay dikişinde mükerrer teslim** → Subscribe ile Replay arasına yayınlanan olay hem replay diliminde hem canlı kanalda gelebiliyordu (state kareleri web istemcisinde version ile dedup'lanıyordu ama chat/reaction dedup'sızdı) → düzeltme: `SubscribeWithReplay` atomik kaydı her iki oda SSE handler'ına bağlandı → testler: `TestMinipro5SubscribeWithReplayExactOnceSeam`, `TestMinipro5HubConcurrentSubscribeReplayInvariant`. **Şiddet: düşük.**
4. Kendi test hatası (üretim değil): ilk yavaş-abone testinde "hızlı" tüketici de sıkı yayın döngüsünde 128 tamponu doldurup kesiliyordu (`-cpu=1` altında deterministik kırmızı). Test batch'li hale getirildi (her 50 olay sonrası hızlı tüketici boşaltmayı bekliyor) — bu aynı zamanda yeni politikanın bedelini gösteriyor: ağda takılan meşru bir istemci de kesilir ve replay+hello ile eşitlenir (tasarım gereği).

## Eklenen/değişen testler
- `internal/realtime/minipro5_hub_test.go` (yeni): `TestMinipro5HubSlowSubscriberClosed`, `TestMinipro5SubscribeWithReplayExactOnceSeam`, `TestMinipro5HubConcurrentSubscribeReplayInvariant`, `TestMinipro5ReplayBufferTruncationGap`.
- `internal/server/minipro5_realtime_test.go` (yeni, gerçek `httptest` sunucusu + SSE istemci yardımcısı): `TestMinipro5PlyIdempotency` (aynı hamle 3 kez → 1 uygulama; stale/future/negatif ply; legacy ply'siz sürüş; ret yanıtında resync anlık görüntüsü), `TestMinipro5FullGameScholarsMate` (a: Çoban Matı iki oyuncu + izleyiciye eksiksiz, spectator'a private alan sızıntısız), `TestMinipro5ReconnectResyncMidGame` (b: kopma → stale sweep → saat duraklı → yanlış token reddi → reclaim → Last-Event-ID ile eşitlenme → devam), `TestMinipro5DelayedMoveReordering` (d: kapılı handler ile gecikmiş/yeri değişmiş hamle), `TestMinipro5SimultaneousMovesOnlyTurnApplies` (e: bariyerli eşzamanlı hamleler, değişmez geçerli önek; SSE seq'leri kesin artan), `TestMinipro5ServerAuthorityNegatives` (§2/§5: 7 negatif durum + sahte alanlar + >1MiB gövde + başlamadan hamle), `TestMinipro5TwoTabsSameSeatCoexist` (§4 iki sekme), `TestMinipro5HeartbeatTick` (§4 tick), `TestMinipro5ReconnectAfterReplayGapHelloResync` (§5 tampon taşması sonrası hello eşitlemesi), `TestMinipro5RateLimitFloodRejectedServerAlive` (§5 taşma altında 429, sunucu sağ).

## Değişen dosyalar
- `internal/realtime/realtime.go` (yavaş-abone kapatma politikası, `SubscribeWithReplay`, paylaşımlı `unsubscribe` tek-kapatma koruması, Transport arayüzüne yeni metot)
- `internal/server/dto.go` (`RoomRequest.Ply` alanı + gofmt hizalaması)
- `internal/server/room.go` (`ErrStalePly`/`ErrFuturePly`, `MoveDropWithPly`, çekirdek `moveDropWithSession` refaktörü — eski imzalar aynen korunuyor)
- `internal/server/room_handlers.go` (move handler'ı ply'li yola geçirildi, ply retlerinde resync yanıtı; iki SSE handler'ı atomik subscribe+replay'e geçti)
- Testler: `internal/realtime/minipro5_hub_test.go`, `internal/server/minipro5_realtime_test.go` (yeni)
- `errors.md` (#19–#21 + MINIPRO-5 ek bölümü), `docs/minipro/raporlar/minipro_5_rapor.md` (bu rapor), `MINIPRO_GOREVLER.md` (yalnızca MINIPRO-5 kutusu + Not, en son adımda)

## Doğrulama çıktısı
- Kırmızı koşular (düzeltmelerden önce): ply testi "future ply=1 at moveCount=0 accepted (200)"; hub testi "slow subscriber stream still open after 128 buffered events (silent drop)". Sonra ikisi de yeşil.
- `go build ./...` ✅; `go vet ./...` ✅; `gofmt -l internal/realtime internal/server` temiz. (golangci-lint kurulu değil; tam lint CI'da, MINIPRO-10.)
- Kabul: `go test ./internal/server/ -run TestMinipro5 -count=10` ✅ (24.2s); `go test ./internal/realtime/ -run TestMinipro5 -count=10` ✅.
- `go test -short -count=1 ./...` ✅ tüm paketler (server 57.2s final koşu).
- Race yerine stres (`MINIPRO_RACE=0`): `go test ./internal/realtime/ -run TestMinipro5 -count=50 -cpu=1,2,4,8` ✅; `go test ./internal/server/ -run 'TestMinipro5(PlyIdempotency|DelayedMoveReordering|SimultaneousMovesOnlyTurnApplies|TwoTabsSameSeatCoexist)' -count=50 -cpu=1,2,4,8` ✅ (221s; pahalı SSE oyunları bu altküme dışında 10 kez koşuldu). **Race doğrulaması CI'a devredildi** (MINIPRO-10, GitHub Actions -race işi).

## Varsayımlar
- **Ply semantiği:** `ply` = hamle gönderilirken oynanmış ply sayısı (beklenen `moveCount` öncesi). Takeback geçmişi geri sardığı için ply numaraları yeniden kullanılır; denetim her zaman güncel uzunlukla karşılaştırılır. Premove tüketimi hamle sırasında karşı tarafın önceden kuyruklanmış hamlesini de uygulayabildiği için sayı bir hamlede +2 artabilir; ply-duyarlı istemci bir sonraki hamleden önce yayın durumundan eşitlenmelidir.
- Ply denetimi oyun-bitişinden **önce** koşar: mat sonrası aynı hamlenin tekrarı `game is over` yerine `stale ply` (+resync anlık görüntüsü) alır; doğru ply'li yeni hamle yine `game is over` alır.
- Web istemcisi bu görevde `ply` göndermeye geçirilmedi (legacy yol aynen çalışıyor; `web/`'ye gerekmedikçe dokunulmadı). İstemci geçişi takip işi olarak öneriliyor.
- Yavaş-abone kapatma, MINIPRO-4'teki "dolu tampon = düşür" notunu bilinçli olarak supersede eder: >128 olaylık patlama ağda takılırsa istemci kesilir ve EventSource+replay ile eşitlenir; bu §5'in istediği davranıştır.
- İki sekme politikası: aynı seat token'ı paylaşan sekmeler birlikte izler ve ikisi de hamle yapabilir (koltuk bayrağı tektir, sekme başına bağlantı sayacı yoktur); reclaim ilk sekmeyi düşürmez.
- Terk etme (abandon) politikası MINIPRO-3 kararı aynen korunuyor: kopan koltuk saati duraklatır, hükmen yenilgi **yoktur** (mevcut test bunu sabitliyor; değiştirmek ürün kararı + MINIPRO-6 derece etkisi gerektirir).
- SSE test istemcisinin `lastID`/`ids` alanlarına yalnızca testi çalıştıran goroutine dokunur (race-güvenli inşası); CI -race koşusunda da sorun beklenmez.

## MEVCUT DEĞİL / ertelenenler
- **WebSocket MEVCUT DEĞİL:** taşıma SSE+HTTP (+opsiyonel Ably aynası). RFC 6455 uyum testleri (el sıkışma/maskeleme/fragmentation/kontrol çerçeveleri) bu yüzden uygulanmadı; yerine SSE kare bütünlüğü, seq tekdüzeliği ve reconnect eşitlemesi test edildi. WS'e geçiş istenirse ayrı protokol işi gerekir.
- **Terk zamanlayıcısı/hükmen galibiyet MEVCUT DEĞİL:** `SweepStale` koltuğu `Connected=false` yapıp saati duraklatır; süre aşımında otomatik sonuç veya galibiyet talbi yoktur, başlamış oda `CleanupExpired`'da da silinmez (MINIPRO-3'te de kayıtlı). Öneri: ürün kararıyla süre + `abandon` nedenli kayıp; derece etkisi MINIPRO-6'da tanımlanmalı.
- arena/battle/simul/tv SSE handler'ları hâlâ ayrı Subscribe+Replay çiftini kullanıyor (atomik dikiş yalnızca oda uçlarında). Öneri: hepsini `SubscribeWithReplay`'e geçmek (mekanik, küçük).
- TV hub'ının kendi yavaş-izleyici politikası hâlâ "düşür" (reaksiyon olayları ephemeral; kabul edilebilir, ayrı envanter notu).
- Tek oyunculu `/api/move` yolunda ply yok (bot yanıtı zamanlaması ply semantiğini yarıştırır); kapsam oda protokolüyle sınırlı tutuldu.
- Koltuk varlığı SSE bağlantısından değil `/api/room/ping`'den besleniyor: SSE açık ama ping timer'ı olmayan bir istemci 20 sn'de stale işaretlenir. Öneri: SSE handler'ında bağlantı boyunca seat `LastSeen`'i tazeleme (ürün davranışı kararı).

## Sonraki görevler için notlar
- MINIPRO-6 (derece/eşleştirme): abandon hükmen yenilgisi tanımsız olduğundan derece tarafında "kopan taraf" durumu yoktur; ply ret metinleri (`stale ply`/`future ply`) ve resync yanıtı istemci kontratı olarak sabitlendi. `finalizeGame` tekilliği MINIPRO-4'te kanıtlı.
- MINIPRO-8 (güvenlik): spectator SSE sınırı (kayıtlı spectator kimliği + oturum + private odada yasak) burada uçtan uca test edildi; token yalnızca cookie'de (V21-22) notu orada tekrar taranmalı. Ply alanı kimlik doğrulamasını etkilemez (önce seat denetimi).
- MINIPRO-10 (CI): bu dosyanın testleri `-race` ile ilk kez gerçek yarış kanıtını üretecek; özellikle `TestMinipro5HubConcurrentSubscribeReplayInvariant`, `TestMinipro5SimultaneousMovesOnlyTurnApplies` ve SSE istemci yardımcıları race altında yeniden koşulmalı. Diğer SSE handler'larının `SubscribeWithReplay` geçişi de orada doğrulanabilir.

## (Prompt dosyasındaki "RAPOR EK BÖLÜMÜ")

### Protokol tablosu

**İstemci → sunucu (HTTP, JSON gövde ≤ 1 MiB; `decode` aşan/ek JSON'ı reddeder)**

| Mesaj | Uç nokta | Alanlar | Hata durumları |
|---|---|---|---|
| Oda kur | `POST /api/room/create` | `side,timeControl,baseSeconds,incrementSeconds,delaySeconds,delayType,variant,isPublic,bestOf` | 400 invalid JSON |
| Katıl / yeniden al | `POST /api/room/join` | `roomId`, `clientId` (boş=yeni misafir, seat-token=reclaim, public id=403) | 400 room not found/full, 403 seat token required |
| Başlat | `POST /api/room/start` | `roomId,clientId,sessionToken?` | 403 yetkisiz, 400 yalnızca host / misafir bekleniyor |
| Hamle | `POST /api/room/move` | `roomId,clientId(=seatToken),from,to,promo,drop?,ply?*,sessionToken?` | 400 not your turn / illegal move / match has not started / game is over / **stale ply / future ply** (+resync state), 403 seat token required, 429 rate limit |
| Aksiyon | `POST /api/room/action` | `action`: resign/abort/leave/offerDraw/declineDraw/acceptDraw/rematch | 400 unknown action / game is over / draw already offered / no draw offer to accept / match is still in progress / opponent is not connected |
| Ping (heartbeat) | `POST /api/room/ping` | `roomId,clientId` | 403 yetkisiz seat |
| Reclaim | `POST /api/room/reclaim` | `roomId,clientId(=seatToken)` | 400 invalid seat token |
| Premove | `POST /api/room/premove` (+`/cancel`) | `from,to,promo,drop?` | 400 match has not started / premove queue is full (en çok 3) |
| Takeback | `POST /api/room/takeback` | `roomId,clientId` (iki taraf da ister) | 400 finished games cannot be taken back |
| Sinyal | `POST /api/room/signal` | `type` (yalnız `reaction`), `data` | 400 unsupported room signal type |
| Ayrıl | `POST /api/rooms/{id}/leave` | `clientId` gövdede veya `?seatToken=` | 400 not seated at this table |
| İzle | `POST /api/rooms/{id}/spectate` | `sessionToken` (kayıtlı kullanıcı zorunlu) | 401 giriş yapılmalı |
| Sohbet | `POST /api/rooms/{id}/chat` | `clientId,text,sessionToken?` | 403 yetkisiz spectator/koltuk, hız limiti reddi |
| Durum çek | `GET /api/room/state?roomId&clientId&sessionToken?` | — | 403 özel oda / 404 room not found |

**Sunucu → istemci (SSE: `GET /api/room/events?roomId&clientId&spectatorId&sessionToken&lastEventId`, `GET /api/rooms/{id}/stream?...`)**

| Kare | Yön/biçim | Alanlar |
|---|---|---|
| `: connected` | bağlantıda anında yorum karesi | — |
| replay kareleri | `id: <seq>` + `event: state` | `lastEventId`'den büyük tampon olayları, izleyici-filtreli `RoomState` |
| `event: hello` | tam durum eşitlemesi (id'siz) | izleyiciye özel `RoomState`: fen, hamle listesi, saatler (`game.clocks`), `drawOfferedBy`, sonuç (`game.status/resultReason`), bağlantı bayrakları, `version`, `note` |
| `event: state` | her yayın | izleyici-filtreli `RoomState`; `note` ∈ move, timeout, resigned, aborted, draw_offered/declined/accepted, rematch, match_started, friend_joined, opponent_rejoined/disconnected/left, premove(-canceled), takeback(-requested) |
| `event: tick` | yalnız `/stream`, 1 sn'de bir | `{serverNow (ms), roomId}` |
| `: keepalive` | yalnız `/events`, 15 sn'de bir yorum | ölü TCP'yi yazma deadline'ıyla (30 sn) tespit için nabız |
| `event: reaction` / `event: chat` | işaret/sohbet yayını | ham yük nesnesi (state filtrelemesine girmez) |

Hub zarfı (iç): `realtime.Event{type, room, seq, at, data}`; `state` olaylarında `data = roomBroadcast{roomId,note,version,hostId,guestId,host,guest}` — SSE katmanı bunu her aboneye kendi `RoomState` görünümüne daraltır (spectator: legalMoves/eval/playerColor/yourColor/pemove gizli). Ably aynası aynı zarfı kanal `room:{id}`'ye `{name,seq,data}` olarak publish eder; token `GET /api/ably-token` ile oda+rol kapsamlı üretilir. Sınırlar: SSE yazma deadline'ı 30 sn; hub abone kuyruğu 128, replay tamponu 256 olay; API hız limiti normalde 600/dk IP (strict uçlarda 30/dk); sorgu 1024 bayt toplam / 512 bayt değer. Statüler: 400 doğrulama, 401 spectator kimliği, 403 seat/spectator yetkisi, 404 oda yok, 429 hız limiti; gövde `{ok:false,error:"..."}` (`RoomResponse`/`APIError`) — SSE başlangıç hatalarında `requireSSEViewer` JSON, oda-yok durumunda düz metin döner.

### Dayanıklılık matrisi

| Arıza türü | Beklenen davranış | Test adı | Sonuç |
|---|---|---|---|
| Aynı hamle 3 kez (ply=0 tekrarları) | Yalnızca ilki uygulanır; tekrarlar `stale ply` (+resync state) | `TestMinipro5PlyIdempotency` | ✅ |
| Eski ply / negatif ply | Red, tahta değişmez | `TestMinipro5PlyIdempotency` | ✅ |
| Gelecekteki ply | Red, tahta değişmez | `TestMinipro5PlyIdempotency` | ✅ |
| Ply'siz legacy hamle | Eski davranış aynen | `TestMinipro5PlyIdempotency` | ✅ |
| Yanlış sıra (siyah beyaz taşıyla) | 400 not your turn | `TestMinipro5ServerAuthorityNegatives` | ✅ |
| Yasadışı hamle | 400 illegal move | `TestMinipro5ServerAuthorityNegatives` | ✅ |
| Public seat-id ile (jetonsuz) hamle | 403 seat token required | `TestMinipro5ServerAuthorityNegatives` | ✅ |
| Spectator hamlesi | 403, tahta değişmez; spectator tam oyunu alır, private alan görmez | `TestMinipro5ServerAuthorityNegatives`, `TestMinipro5FullGameScholarsMate` | ✅ |
| Sahte fen/result/clocks alanları | Yoksayılır; durum motorun ürettiği e4 sonrası konum | `TestMinipro5ServerAuthorityNegatives` | ✅ |
| Başlamadan hamle / bitmiş oyuna hamle | 400 match has not started / game is over | `TestMinipro5ServerAuthorityNegatives`, MINIPRO-3 testleri | ✅ |
| Bozuk JSON / >1MiB gövde / bilinmeyen action+signal | 400, sunucu etkilenmez | `TestMinipro5ServerAuthorityNegatives` | ✅ |
| Ortada SSE kopması + yeniden bağlanma | Replay (Last-Event-ID) + hello tam eşitlemesi (hamleler, saatler); oyun kaldığı yerden sürer | `TestMinipro5ReconnectResyncMidGame` | ✅ |
| Koltuk stale (ping yok) | Sweep `Connected=false`, saat duraklı; reclaim+ping ile sürer; sahte token reddi | `TestMinipro5ReconnectResyncMidGame` | ✅ |
| Gecikme/yeri değişmiş teslim (d) | Erken siyah hamlesi reddedilir; gecikmeli host hamlesi sırayla uygulanır, tekrar deneyen siyah kabul görür | `TestMinipro5DelayedMoveReordering` | ✅ |
| Eşzamanlı iki hamle (e) | Yalnız sırası gelen uygulanır; sonuç listesi geçerli değişmeli önek; SSE seq kesin artan | `TestMinipro5SimultaneousMovesOnlyTurnApplies` | ✅ |
| Tam oyun akışı (a) Çoban Matı | İki oyuncu + izleyici `finished/white_won/checkmate`i aynı hamle listesiyle alır | `TestMinipro5FullGameScholarsMate` | ✅ |
| Aynı koltuk iki sekme | İkisi de izler/eyler (paylaşılan koltuk); reclaim diğerini düşürmez | `TestMinipro5TwoTabsSameSeatCoexist` | ✅ |
| Heartbeat | `/stream` 1 sn tick (`serverNow`); yazma deadline'ı ölü bağlantıyı sınırlar | `TestMinipro5HeartbeatTick` | ✅ |
| Yavaş/okumayan istemci | Kuyruk 128'de dolunca o abone kesilir; yayıncı/diğerleri etkilenmez; istemci reconnect+replay ile eşitlenir | `TestMinipro5HubSlowSubscriberClosed` | ✅ |
| Replay tamponu taşması (>256 kaçırılan olay) | İlk seq >1 (boşluk tespit edilebilir); hello anlık görüntüsü authoritative eşitlemeyi sağlar | `TestMinipro5ReconnectAfterReplayGapHelloResync`, `TestMinipro5ReplayBufferTruncationGap` | ✅ |
| Subscribe/Replay dikişi yarışı | Olay tam bir kez (replay XOR canlı kanal); birleşik akış kesin artan ve boşluksuz | `TestMinipro5SubscribeWithReplayExactOnceSeam`, `TestMinipro5HubConcurrentSubscribeReplayInvariant` | ✅ |
| Hızlı mesaj selinde rate limit | 429 + düzgün hata gövdesi; manager/sunucu ayakta | `TestMinipro5RateLimitFloodRejectedServerAlive` | ✅ |
| Yarım açık TCP (karşı taraf yazmadan kaybolur) | 1 sn tick/15 sn keepalive yazımları 30 sn deadline ile hata verip handler'ı döndürür | Kod incelemesi + `TestMinipro5HeartbeatTick` (canlı nabız), MINIPRO-4 shutdown testi | ✅ (statik) |
| Terk eden oyuncu (dönmezse) | **MEVCUT DEĞİL:** saat duraklı kalır, otomatik sonuç yok (MINIPRO-3 politikası) | `TestMinipro3PauseResumeAndAbandon` (sabitli) | ⚠️ ürün kararı bekliyor |
