# MINIPRO-3 Raporu — Oyun yaşam döngüsü, sonuçlar ve satranç saati
DURUM: TAMAMLANDI

## Başlangıç durumu
- Ortam: `MINIPRO_ORTAM=proot-ubuntu`, `MINIPRO_RACE=0`, `GOFLAGS=-p=2`, go1.26.8 linux/arm64, `go.mod` bağımlılıksız. Başlangıç: `go build ./...` ✅; `go test -short -count=1 ./...` tüm paketlerde ✅ (server 53.8s).
- Envanter: Durum modeli iki katmanlı ve örtük — `Game.result.Over` (Winner==0 ise beraberlik, Reason serbest metin) + oda katmanında `Room.Started` / `Room.FinishedAt`. Sonuç kökenleri: `checkGameEnd` (mat/pat/75/beşli/yarım edilmiş üçlü-50/yetersiz materyal + varyant bitişleri), `Clock.syncClock` (timeout / insufficient-on-time), `finish` sarmalayıcısı (resign, draw agreed, claim), `Game.abort` (game aborted). Saat: `internal/server/clock.go` içindeki `Clock` struct'ı (Base/Increments/Delays/DelayMode/Remaining/Active/LastTick/Running), doğrudan `time.Now()`'a bağlıydı; `presetSeconds` yalnızca bullet1/1+0, blitz3/3+0, 3+2, rapid10/10+0, unlimited/casual tanıyordu (5+0, 15+10, 30+0 preset adı yoktu; sayısal BaseSeconds/IncrementSeconds yolu vardı). Süre bitimi sunucuda `main.go`'daki 1 sn'lik ticker → `Manager.TickClocks(now)` / `RoomManager.TickClocks(now)` ile (oyun başına timer goroutine'u yok); oda bitişleri `finalizeGame` ile tam bir kez hook'lanıyordu. Mevcut testler: `audit_clock_test.go` (timeout materyal tablosu, flag-önceliği, Bronstein gerçek yol), `clock_lifecycle_test.go` (freeze/abort Fischer/Bronstein premove/takeback), `draw_rules_test.go` (mat@100, 75, üçlü-talep/beşli, 50-talep-değil), `regression_test.go` (kopmada duraklatma, teklif hamleyle düşer, stale tick), `room_test.go`/`finish_bookkeeping_test.go` (teklif/terk/rematch, timeout bildirimi tek kez). `errors.md` #1 bu oturumda da geçiyordu; görevle ilgili kayıtlı hata yoktu.

## Yapılanlar
- **Zorunlu Clock refaktörü:** `ClockSource` arayüzü (`Now() time.Time`) + üretim `realClockSource` eklendi (`clock.go`); `Game.clockSource` alanı üzerinden oyun saati okumalarının tamamı (`applyMove`, `freezeClocks`, `switchClock`, `resumeClock`, `takebackLocked`, `stateForLocked`, AI bayrak zamanlaması) enjekte edilebilir kaynağa taşındı. Kalıcı `Clock` struct'ı ve public adı korundu (arayüz bu yüzden `ClockSource`); nil kaynak eski literal-kurulmuş Game'lerde gerçek saate düşer. `reset` alıcının kaynağını korur, restore gerçek kaynağı kurar. Yeni testlerin tamamı sahte saatle deterministik (uyku yok).
- **Preset'ler:** `presetSeconds`'a `5+0` (300+0), `15+10` (900+10), `30+0` (1800+0) eklendi; HTTP normalize etiket listesine de işlendi.
- **Bayraklı hamle açık hata dönüyor:** `applyMove`'un `false` dönüşünü yoksayan üç çağıran düzeltildi — oda `MoveDropWithSession` (hata + finalize + `timeout` yayını), tek oyunculu `handleMove` (HTTP 400, `game is over`), simul `Move` (hata). Önceden istemciye hamlesi oynanmış gibi başarı dönüyordu, durum timeout gösteriyordu.
- **Takeback geri sarma:** `takebackLocked` artık geri alınan ply'ların `moveTimes` örneklerini de düşürüyor (fair-play zamanlaması hamle listesiyle senkron kalır) ve geri yüklenen konum için `claimableReason`'ı `checkGameEnd` ile aynı öncelikle yeniden hesaplıyor (üçüncü tekrar konumuna dönen geri alma geçerli talebi sessizce kaybetmiyor). Saat bakiyesi kural gereği iade edilmiyor (aşağıda Varsayımlar).
- **Beraberlik teklifi korumaları:** maç başlamadan teklif reddediliyor; aynı oyuncunun ayakta teklifi varken ikinci teklifi (`draw already offered`) reddediliyor (spam sınırı); bitmiş oyuna `acceptDraw` hata dönüyor; kabul sırasında donma bayrağı düşürürse sonuç timeout kalıyor, yayın notu `timeout` ve çağrı hata dönüyor. Terk yayın notu da bayrak önceden davranırsa `timeout` oluyor.
- **Saat taşma/güvenlik:** Fischer/Bronstein kredisi `creditClock` ile `time.Duration` tavanında doyuruluyor (negatife sarmıyor); `switchClockAt` artık `LastTick`'i geri sarmıyor (bayat/geri adımda mükerrer şarj yok).
- `errors.md`'ye #8–#11 (çözüldü MINIPRO-3) ve MINIPRO-3 ek bölümü eklendi.

## Bulunan hatalar
1. **Bayraklı hamle başarı dönüyordu** → belirti: süresi dolmuş oyuncunun hamlesi oda/HTTP/simul yollarında `ok` döndürüyordu (probe: HTTP 200 `{"ok":true}`, durum zaten `timeout`) → kök neden: `applyMove` saat senkronunda bayrağı ilan edip `false` dönüyor, üç çağıran da dönüşü yoksayıyordu → düzeltme: üç yolda da ret açık hataya çevrildi (`handlers.go`, `room.go`, `simul.go`) → test: `TestMinipro3FlaggedMoveReturnsError` (oda/HTTP/simul alt testleri). **Şiddet: orta** (istemci oynanmamış hamleyi oynanmış sanır).
2. **Takeback `moveTimes`'ı geri sarmıyor, geçerli tekrar talebini düşürüyordu** → kök neden: ply kesme döngüsü yalnızca history/undos/san kesiyordu; `claimableReason` koşulsuz temizleniyordu → düzeltme: ply başına örnek düşürme + geri yüklenen konumda talep yeniden hesabı (`game.go:takebackLocked`) → test: `TestMinipro3TakebackFlow/claimable_threefold_restored…` ve `…mutual_consent…`.
3. **Beraberlik teklifi koruması yoktu** → belirti: başlamamış maçta teklif kabul ediliyor, aynı oyuncu spamleyebiliyor, bayrak düşmüşken kabul `draw_accepted` yayınlıyordu (sonuç timeout olduğu hâlde) → düzeltme: started/duplicate/finished korumaları + bayrak önceliğinde hata (`room.go:ActionWithSession`) → test: `TestMinipro3DrawOfferRoomFlow`, `TestMinipro3AcceptDrawAfterFlagFall`.
4. **Saat kredisi `time.Duration` tavanında-wrap** (gizli) → kök neden: çıplak `+=` → düzeltme: doyuran `creditClock` + `LastTick` geri-sarmama koruması (`clock.go:switchClockAt`) → test: `TestMinipro3ClockOverflowSaturates`, `TestMinipro3BackwardClockStep`. Gerçek oyunlarda erişilemez (handler tabanı ≤86400 sn kısıtlıyor); değişmez her girdiye bağımsız olsun diye kapatıldı.

## Eklenen/değişen testler
- `internal/server/minipro3_lifecycle_test.go` (yeni, 20 test fonksiyonu; tamamı sahte saat, `time.Sleep` yok): `TestMinipro3PresetsAndNumericControls`, `TestMinipro3ClockStartRules`, `TestMinipro3FischerIncrementCreditedAfterMove`, `TestMinipro3BronsteinDelayRefundsSpentUpToCap`, `TestMinipro3FlagFallBoundaries`, `TestMinipro3MatingMoveVsFlagFall`, `TestMinipro3TimeoutCannotMateTable`, `TestMinipro3AutomaticEndings`, `TestMinipro3ClaimableDraws`, `TestMinipro3ResignAndDrawAgreedSinglePlayer`, `TestMinipro3RoomMoveStateMachine`, `TestMinipro3DrawOfferRoomFlow`, `TestMinipro3AcceptDrawAfterFlagFall`, `TestMinipro3AbortFlows`, `TestMinipro3TakebackFlow`, `TestMinipro3ServerSideTimeoutTick`, `TestMinipro3FlaggedMoveReturnsError`, `TestMinipro3PauseResumeAndAbandon`, `TestMinipro3ClockOverflowSaturates`, `TestMinipro3BackwardClockStep`.
- Mevcut testler değiştirilmedi; hepsi (özellikle `audit_clock`, `clock_lifecycle`, `draw_rules`, `regression`, `room`, `finish_bookkeeping`, `ai_controls`, simul) yeniden koşularak yeşil kaldı.

## Değişen dosyalar
- `internal/server/clock.go` (`ClockSource`/`realClockSource`/`Game.now`, doyuran kredi, presetler, saat okumaları)
- `internal/server/game.go` (`clockSource` alanı, enjekte saat okumaları, takeback geri sarma)
- `internal/server/room.go` (bayraklı hamle hatası, teklif korumaları, accept/resign bayrak önceliği notları)
- `internal/server/handlers.go` (bayraklı hamlede HTTP 400, preset etiketleri)
- `internal/server/simul.go` (bayraklı hamle hatası)
- `internal/server/manager.go` (restore'da gerçek saat kaynağı)
- `internal/server/minipro3_lifecycle_test.go` (yeni)
- `errors.md` (#8–#11 + MINIPRO-3 ek bölümü), `docs/minipro/raporlar/minipro_3_rapor.md` (bu rapor), `MINIPRO_GOREVLER.md` (yalnızca MINIPRO-3 kutusu + Not, en son adımda)

## Doğrulama çıktısı
- Kırmızı koşu (düzeltmelerden önce): yeni testlerin bayraklı-hamle (3 yol), çift teklif, başlangıç-öncesi teklif, `moveTimes` alt testleri başarısız; sonra düzeltmelerle yeşil. (Test tarafı düzeltmeleri: Fool matı sonrası hamle denemesi, botun kaybederken teklifi kabul semantiği, oda-başlangıç mikrosaniye taban çizgisi — üçü de üretim hatası değil test beklentisi düzeltmesiydi.)
- `go build ./...` → ✅; `go vet ./...` → ✅ (golangci-lint kurulu değil; tam lint CI'da, MINIPRO-10).
- `go test -short -count=1 ./...` → ✅ tüm paketler (server 52.7s).
- Ek doğrulama: `go test ./internal/server/ -run 'TestMinipro3|TestClockFischer|TestClockBronstein|TestAuditTimeout|TestAuditFlagFall|TestAuditApplyMoveBronstein|TestRoomTimeoutNotifies|TestTickClocksBroadcastsTimeout|TestFinishFreezes|TestStaleClock' -count=20` → ✅ 3.2s. Yalnız MINIPRO-3: `-count=20` → ✅ 1.0s.
- Race yerine (`MINIPRO_RACE=0`): statik inceleme — `now()` çağrılarının tamamı `g.mu` altında ya da kurulum sırasında; `clockSource` kurulumda/yayın öncesi yazılıyor; sahte saat mutex'li (CI `-race`'inde yarış olmamalı). Saat-çekirdek alt kümesi `-count=50 -cpu=1,2,4,8` → ✅ 2.4s. **Race doğrulaması CI'a devredildi** (errors.md #5; MINIPRO-10).
- `gofmt -l` (değişen dosyalar) → temiz.

## Varsayımlar
- Arayüz adı `ClockSource`: görev metnindeki "Clock arayüzü (Now() time.Time)" kalıcı `Clock` struct'ının public adını kırarak karşılanmadı; gerekçe kodda belgeli.
- Kapsam: enjekte edilen kaynak **oyun saatini** kapsar. Oda varlık zamanları (`LastSeen`, `Created`, `FinishedAt`) ve kalıcılık zaman damgaları gerçek duvar saati kalır; `TickClocks(now)` zaten parametre alıyordu. CI'da `-race` koşulacak sahte saat testleri bu yüzden ağ-varlık zamanlarına bağımlı değil.
- Takeback'te saat bakiyesi **iade edilmez** (mevcut kural korundu ve testle sabitlendi): geri alma yalnızca konum/history/hash/moveTimes'ı ve `LastTick` tabanını geri sarar; harcanan süre ve kazanılmış artışlar kalır.
- Bot beraberlik semantiği mevcut testle sabit: bot kaybederken/eşitken kabul eder, yalnızca kendisi açık öndeyken reddeder.
- Abort kuralları mevcut hâliyle korundu: bekleyen/aktif/bitmiş fark etmeden oturan oyuncu tek taraflı iptal edebilir; dereceye etkisi zaten `game aborted` nedeni üzerinden dışlanıyor.
- Beraberlik spam sınırı bu görevde tanımlandı: aynı oyuncunun ayakta tek teklifi olabilir; rakip hamlesi veya decline sonrası yeniden teklif serbest.

## MEVCUT DEĞİL / ertelenenler
- **Abandon (bağlantı kopması) sonucu yok:** kopma saati duraklatır (reconnect'te iki taraf da gelince devam), terk hiçbir zaman hükmen yenilgi üretmez; başlamış ama terk edilmiş oda `CleanupExpired`'da da asla silinmez (yalnızca bitmiş-grace ve başlamamış odaya TTL var). Öneri: sweep sonrası süre sınırı sonunda (örn. ürün kararı süresiyle) kopan taraf için `abandon` nedenli kayıp — derecelendirme etkisini ürün belirlemeli.
- **İlk-hamle abort süresi yok:** ilk hamleyi süresinde yapmama, iptal değil timeout üretiyor (testle sabitlendi). Öneri: MIC/PR benzeri "ilk N saniyede hamle yoksa derecesiz abort" kuralı ürün kararı.
- **US/simple delay yok:** yalnızca Fischer artışı ve Bronstein iadesi var; bilinmeyen mod Fischer'a normalize ediliyor (testli). Günlük/yazışma saati de yok (handler tabanı 86400 sn'ye kısıtlar, hamle-başı gün sınırı tanımlı değil).
- **Takeback talebinin reddi/süresi yok:** tek taraflı istek süresiz ayakta kalır; sonraki karşılıklı istek o anki son çifti geri alır. Öneri: decline eylemi + talep süresi.
- Başlamadan önce `resign` ve teklifsiz `declineDraw` kodda korunan davranışlar (sırasıyla finish uygular / sessizce temizler); bu görevde değiştirilmedi.

## Sonraki görevler için notlar
- MINIPRO-4 (eşzamanlılık): oyun saati durumu tamamen `Game.mu` altında; merkezi 1 sn'lik ticker oyun başına goroutine sızıntısı üretmiyor, `finalizeGame` tekil. `ClockSource` okuması yayın öncesi kuruluyor — restore/rematch yolları aynı kuralı izliyor. `TickClocks` oda listesini kısa kilitle kopyalıyor.
- MINIPRO-5 (WebSocket): teklif spam hatası metni `draw already offered`; bayraklı hamlede oda `timeout` notu yayınlayıp hata dönüyor — istemci protokolüne bu iki sinyalin tablosu alınmalı.
- MINIPRO-6 (derece): `game aborted` derecesiz; abandon hükmen yenilgisi tanımlanırsa derece testi oraya bağlanmalı (şu an abandon derecesiz duraklatma).
- MINIPRO-10 (CI): bu dosyanın sahte-saat testlerini `-race` ile koşun; abandon/ilk-hamle-abort ürün kararları verilirse oraya kural testi eklenmeli.

## RAPOR EK BÖLÜMÜ

### Durum geçiş tablosu (mevcut → olay → yeni durum → test adı)
| Mevcut | Olay | Yeni durum | Test |
|---|---|---|---|
| tek oyun başlangıç (saat creation'da işliyor) | yasal hamle | playing, sıra karşı tarafta, artış hamle *sonra* kredili | `TestMinipro3FischerIncrementCreditedAfterMove` |
| siyah başlar FEN | süre ilerlemesi | siyahın saati işliyor | `TestMinipro3PresetsAndNumericControls/black-to-move…` |
| oda bekliyor (Started=false) | host start (iki koltuk bağlı) | playing, saatler şimdi başlar | `TestMinipro3ClockStartRules/multiplayer…` |
| oda bekliyor | hamle / beraberlik teklifi | hata, durum değişmez | `TestMinipro3RoomMoveStateMachine/move_before…`, `TestMinipro3DrawOfferRoomFlow/offer_before…` |
| playing | sırası olmayan / yasadışı / koltuksuz hamle | açık hata, tahta değişmez | `TestMinipro3RoomMoveStateMachine` |
| playing | mat hamlesi (bayrak öncesi ulaştı) | finished, mat sahibi kazanır (150. ply'de bile) | `TestMinipro3AutomaticEndings`, `TestMinipro3MatingMoveVsFlagFall` |
| playing | pat üreten hamle | finished draw `stalemate` | `TestMinipro3AutomaticEndings/stalemate` |
| playing | ölü materyale inen hamle | finished draw `insufficient material` | `TestMinipro3AutomaticEndings/insufficient…` |
| playing | 150. ply sessiz hamle | finished draw `seventy-five-move rule` | `TestMinipro3AutomaticEndings/seventy-five…` |
| playing | konum 5. kez | finished draw `fivefold repetition` (3. kez otomatik değil) | `TestMinipro3AutomaticEndings/fivefold…` |
| playing (3. tekrar / 100. yarı-hamle) | doğru nedenle talep | finished draw (üçlü / elli); yanlış neden/renk reddi | `TestMinipro3ClaimableDraws` |
| playing | flag fall (sync veya sunucu tick'i) | finished: rakibe `timeout`, mat imkânı yoksa draw `insufficient material on time` | `TestMinipro3FlagFallBoundaries`, `TestMinipro3TimeoutCannotMateTable`, `TestMinipro3ServerSideTimeoutTick` |
| playing | bayrak sonrası/mertebesinde hamle | reddedilir, açık hata; sonuç timeout kalır | `TestMinipro3MatingMoveVsFlagFall/at_0ms`, `TestMinipro3FlaggedMoveReturnsError` |
| playing | resign (oda / tek oyunculu) | finished, rakip `resignation` kazanır; ikinci deneme hata | `TestMinipro3RoomMoveStateMachine`, `TestMinipro3ResignAndDrawAgreedSinglePlayer` |
| playing, teklif yok | offerDraw (başladı, ayakta kendi teklifi yok) | playing, teklif ayakta | `TestMinipro3DrawOfferRoomFlow` |
| teklif ayakta | teklif sahibinin tekrar teklifi / kendi kabulü | hata (spam / self-accept) | `TestMinipro3DrawOfferRoomFlow` |
| teklif ayakta | rakip decline veya rakip hamlesi | playing, teklif düştü | `TestMinipro3DrawOfferRoomFlow` |
| teklif ayakta | rakip accept (bayrak öncesi) | finished draw `draw agreed` | `TestMinipro3DrawOfferRoomFlow`, `TestMinipro3ResignAndDrawAgreedSinglePlayer` |
| teklif ayakta | acceptor'ın bayrağı accept sırasında düşer | finished `timeout` (rakipten), accept hata | `TestMinipro3AcceptDrawAfterFlagFall` |
| tek oyun | bot teklifi: kaybeden/eşit bot kabul, önde bot reddeder | finished `draw agreed` / playing | `TestMinipro3ResignAndDrawAgreedSinglePlayer` |
| bekliyor / playing | abort veya leave (herhangi oturan) | finished draw `game aborted`, saatler donar, geçmiş korunur | `TestMinipro3AbortFlows` |
| playing | ilk hamle süresi aşılır | abort değil `timeout` (kural yok) | `TestMinipro3AbortFlows/no_first-move…` |
| playing | tek taraf takeback ister | değişmez, istek kayda geçer | `TestMinipro3TakebackFlow` |
| playing | iki taraf takeback ister | son çift geri: konum/hash/moveTimes geri, talep yeniden hesaplı, saat iadesiz | `TestMinipro3TakebackFlow` |
| finished | hamle/teklif/terk/talep/takeback denemesi | hata, sonuç aynen kalır (abort da sonucu ezmez) | `TestMinipro3RoomMoveStateMachine/…after_resign…`, `TestMinipro3TakebackFlow/finished…`, `TestMinipro3AutomaticEndings/fools_mate…` |
| playing | bağlantı stale (sweep) | playing, saat duraklı (bitiş yok) | `TestMinipro3PauseResumeAndAbandon/disconnect…` |
| duraklı | tek taraf reconnect/ping | duraklı kalır | `TestMinipro3PauseResumeAndAbandon/disconnect…` |
| duraklı | iki taraf bağlı (reclaim/ping) | playing, `LastTick`=şimdi; durak aralığı şarj edilmez | `TestMinipro3PauseResumeAndAbandon` |
| duraklı | uzun tick / CleanupExpired | hâlâ playing-duraklı (abandon hükmen yenilgi yok) | `TestMinipro3PauseResumeAndAbandon/disconnect…` |
| playing | pauseClock → resumeClock | bakiye korunur, durak aralığı şarjsız | `TestMinipro3PauseResumeAndAbandon/paused…` |
| finished | rematch (rakip bağlı) | yeni oyun, saatler taze işler | mevcut `TestRoomDrawResignAndRematch` |
| bekliyor | resign (Started denetimi yok) | finished `resignation` — kod incelemesi, davranış korundu | — |
| playing, teklif yok | declineDraw | sessiz temizlik + yayın — kod incelemesi, davranış korundu | — |

### Saat kuralları özeti ve varsayımı yapılan tanımsız noktalar
- **Başlangıç:** Tek oyunculuda saat oyun kurulduğu anda işler (ilk hamleden önce de şarj olur). Çok oyunculuda oda kurulurken durur; host start + iki koltuk bağlıyken başlar. FEN siyah başlıyorsa ilk şarj siyaha.
- **Zaman kontrolleri:** presetler 1+0=60+0, 3+0=180+0, 3+2=180+2, 5+0=300+0, 10+0=600+0, 15+10=900+10, 30+0=1800+0, sınırsız=0. Diğer her şey sayısal BaseSeconds/IncrementSeconds ile (handler kısıtları: taban ≤86400 sn, artış ≤600 sn, gecikme ≤30 sn). Günlük/yazışma modu tanımsız.
- **Fischer:** önce süre şarjı, hamle sonrası artışın tamamı kredili; artış bayrağı kurtaramaz (senkron krediden önce), anında hamleler bakiyeyi sınırsız büyütür (tavanda doyurulur).
- **Bronstein:** kredi `min(harcanan, delay)`; Fischer artışı bu modda yok sayılır (ikisi birlikte verilirse artış kaybolur). US delay tanımsız; bilinmeyen mod Fischer olur.
- **Sınırlar:** kalan tam 0 ms ile gelen hamle reddedilir (bayrak), 1 ms ile gelen geçerli; kalan asla negatif olmaz (0'a kenetlenir). Artışla bayrak kurtulamaz. Süre bitimi tespiti istemci mesajı beklemez: merkezi 1 sn ticker `TickClocks`'u çağırır, oyun başına timer yoktur, bitiş tam bir kez yayınlanır.
- **Mat edememe (timeout) sınırları:** rakibin kalan materyali yalnızca şah / şah+fil (rakip çıplak şahken) / şah+at (aynı) / aynı-renk çift fil (rakip çıplakken) ise beraberlik; iki at, fil+at, filin rakip taş engeliyle matı, at-at karşılıklı mat imkânı ve karşıt renkli çift fil galibiyet sayılır. Tablo `TestMinipro3TimeoutCannotMateTable`'da.
- **Monotonik:** üretim kaynağı `time.Now()`'ın monotonik okumasını taşır; duvar saati sıçraması süreleri bozmaz. Geri adım atan enjekte kaynakta `LastTick` iki yolda da geri sarılmaz.
- **Tanımsız sayılıp varsayılan noktalar:** abandon hükmen yenilgisi (yok; duraklatma), ilk-hamle abort süresi (yok; timeout), takeback'te saat iadesi (yok), takeback isteği reddi/süresi (yok), US delay (yok), yazışma saati (yok). Gerekçeleri ve önerileri "MEVCUT DEĞİL / ertelenenler" bölümünde.
