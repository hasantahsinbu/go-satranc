# MINIPRO-7 Raporu — Veritabanı, kalıcılık ve veri bütünlüğü
DURUM: TAMAMLANDI

## Başlangıç durumu
- Ortam: `MINIPRO_ORTAM=proot-ubuntu`, `MINIPRO_RACE=0`, `GOFLAGS=-p=2`, go1.26.8 linux/arm64, `go.mod` bağımlılıksız. Başlangıç: `go build ./...` ✅, `go vet ./...` ✅, `go test -short -count=1 ./...` tüm paketlerde ✅ (server 55.4s, storage 3.9s). `MINIPRO_RACE=0` olduğu için -race yerine invariant'lı stres (`-count=50 -cpu=1,2,4,8`) yapıldı; **race doğrulaması CI'a devredildi** (errors.md #5, MINIPRO-10).
- Keşif özeti: **SQL yok** (görev §1 öngörüsü doğru çıktı). Kalıcılık = `internal/storage.FileStore`: fsync'li JSONL append-log (`events.jsonl`, ~35 kayıt türü) + atomik tam-durum snapshot'ı (`snapshot.json`) + generation segmentleri + v3 checksum'lı taşınabilir yedek arşivi + ayrı atomik `session-epochs.json`. Veri dizini yapılandırılabilir (`storage.DataDir()` → `GO_SATRANC_DATA_DIR` veya `./data`; `main.go:133`), testler zaten `t.TempDir()` kullanıyor. Bu yüzden görevin §2–§5 SQL maddeleri (migration up/down, EXPLAIN, Rows/Tx, SQL injection, bağlantı havuzu, `MINIPRO_TEST_DB_URL` ile PostgreSQL) **MEVCUT DEĞİL** sayıldı ve §6 "DOSYA TABANLI KALICILIK" uygulandı. Şema/kısıt envanteri ek bölümde.

## Yapılanlar
- **Kullanıcı adı benzersizliği storage katmanına taşındı** (#27): `PutUser`, normalize kullanıcı adının başka bir ID'ye ait olması durumunda `ErrDuplicateUsername` döndürüyor ve kayıt log'a **hiç yazılmıyor** (kontrol `commitChecked` ile `diskMu` altında append'den önce; yazıcılar diskMu ile seri olduğu için kontrol+yazma atomik). `Register` bunu `errAccountConflict`'e çeviriyor; OAuth ilk-giriş yarışı kazanan hesabı çözüyor. Backup import hazırlığına arşiv-içi duplicate kontrolü eklendi.
- **Kayıp güncelleme (RMW) yarışı kapatıldı** (#28): `Manager.writeMu` eklendi; puzzle-progress, SM-2 review, repertoire ve analysis kayıtlarındaki `Get→değiştir→Put` döngüleri (ve sürüm kontrolleri) bu kilitle serileştirildi. League/quest/rating servislerinin kendi kilitleri zaten vardı.
- **SM-2 interval taşması düzeltildi** (#29): `IntervalDays` 36500 güne tavanlandı.
- **Biçim sürümleme** (#30): `snapshot.json` artık `"version": 1` taşıyor; sürümsüz eski snapshot'lar okunup ilk yazımda yükseltiliyor, gelecek sürüm (log compacted suffix iken) reddediliyor. `GetEpochs` bozuk/gelecek-sürümlü dosyada hata döndürüyor (eksik dosya meşru boş harita). `appendLine`, `events.jsonl`'i ilk oluştururken dizini de sync'liyor.
- **Derece çifti çökme-atomik yapıldı** (#31, MINIPRO-6 erteleneni): `FileStore.PutRatingsAtomic` iki kaydı tek log satırı (`rating.batch`) olarak yazıyor — kurtarma ya ikisini de uygular ya hiçbirini. `RatingService` destekleyen depoda bunu kullanıyor; desteklemeyende MINIPRO-6 rollback yolu aynen korunuyor (flaky-repo fake'i o yolu test ediyor).
- Küçük düzeltmeler: `GameRecord.Variant` standard oyunlarda `""` yerine `standard` (NormalizeVariant); derece kayıtlarına UTC `UpdatedAt` damgası.
- Oyun kaydı gidiş-dönüş + PGN yeniden oynatma + çökme kurtarma testi eklendi (Fool's mate; FEN/SAN/sonuç/saat birebir; snapshot silinmişken log'dan kurtarma).
- `integration` etiketli gerçek-dosya entegrasyon testi eklendi (çökme/compact/rotate/backup-restore döngüsü).
- `errors.md`'ye #27–#31 ve MINIPRO-7 ek bölümü eklendi.

## Bulunan hatalar
1. **Kullanıcı adı benzersizliği yalnızca servis katmanındaydı** → belirti: storage ikinci bir `alice` hesabını kabul edip username index'ini üzerine yazıyordu (ilk hesap isimden ulaşılamaz oluyordu); OAuth yolu kilitsiz check-then-put ile aynı harici kimlikten iki yerel hesap (biri sahipsiz) üretebiliyordu → kök neden: kısıt `FileStore`'da yok, `AccountService.mu`'ya güveniliyordu → düzeltme: `ErrDuplicateUsername` + `commitChecked` (append öncesi, diskMu altında) + Register/OAuth çevirisi + arşiv-içi kontrol → test: `TestMinipro7DuplicateUsernameRejected`. **Şiddet: orta.**
2. **Read-modify-write kayıp güncellemeleri ve sürüm TOCTOU** → belirti: 16 eşzamanlı puzzle sonucu → ledger'da 2 kayıt; 24 eşzamanlı SM-2 gönderimi → `Attempts=1`; 8 eşzamanlı `version:1` repertoire kaydı → 8'İ de 200, sürüm 2'de kaldı (7 satır sessizce ezildi) → kök neden: handler'larda kilitsiz/duyarsız `Get→Put`; FileStore bütün-kayıt üzerine yazıyor → düzeltme: `Manager.writeMu` ile dört döngünün serileştirilmesi → testler: `TestMinipro7PuzzleProgressConcurrentNoLostUpdate`, `TestMinipro7ReviewConcurrentSubmitCountsAttempts`, `TestMinipro7RepertoireConcurrentSaveSingleWinner`, `TestMinipro7AnalysisConcurrentSaveSingleWinner`. **Şiddet: orta.**
3. **SM-2 aralığı sınırsız büyüyordu** → belirti: #2'nin düzeltmesiyle kilitlenen ardışık perfect grade'lerde `PutReview` kalıcı 500 vermeye başladı: `Time.MarshalJSON: year outside of range [0,9999]` → kök neden: interval her başarıda ×easiness; ~17-20. denemede `DueAt` yıl 9999'u aşıyor — üretimde aynı kartı iyi oynayan her kullanıcı bunu yaşardı (#2 öncesi yarış bunu maskeliyordu: herkes attempts=1 yazıyordu) → düzeltme: 36500 gün tavanı → test: `TestMinipro7SM2IntervalCapped` (200 ardışık grade-5). **Şiddet: düşük (pratikte erişilebilir).**
4. **Snapshot'ta biçim sürümü yoktu; bozuk epochs sessizce sıfırlanıyordu** → kök neden: `snapshotData`'da version alanı hiç olmadı; `GetEpochs` unmarshal hatasını yuttu → düzeltme: v1 sürüm alanı + legacy yükseltme/gelecek reddi; epochs'ta hata döndürme; log ilk yaratılırken dizin sync → testler: `TestMinipro7SnapshotVersioning`, `TestMinipro7EpochsCorruptReturnsError`. **Şiddet: düşük.**
5. **Derece çifti iki ayrı log satırıydı (çökme penceresi)** → belirti: MINIPRO-6'nın ertelediği madde; iki yazı arasına çökme yarım çift kalıcılaştırırdı → düzeltme: `rating.batch` tek satır; torn (yarım) satır recovery'de bütün olarak atılıyor → test: `TestMinipro7RatingBatchAtomic`. Aynı sette: `GameRecord.Variant=""` (standard oyunlar kayıtta boş string) → NormalizeVariant; sıfır `UpdatedAt` → UTC damga. **Şiddet: düşük.**

## Eklenen/değişen testler
- `internal/storage/minipro7_persistence_test.go` (yeni): `TestMinipro7DuplicateUsernameRejected`, `TestMinipro7SnapshotVersioning` (legacy kabul + v1 alanı + gelecek sürüm reddi), `TestMinipro7RatingBatchAtomic` (temiz/torn batch), `TestMinipro7EpochsCorruptReturnsError`.
- `internal/storage/minipro7_integration_test.go` (yeni, `//go:build integration`): `TestMinipro7FileStoreEndToEndIntegration` — gerçek dizinde çökme→log kurtarma→compact→rotate→reopen→backup restore→checksum eşitliği.
- `internal/server/minipro7_persistence_test.go` (yeni): `TestMinipro7GameRecordRoundTripAndReplay`, `TestMinipro7RepertoireConcurrentSaveSingleWinner`, `TestMinipro7AnalysisConcurrentSaveSingleWinner`, `TestMinipro7PuzzleProgressConcurrentNoLostUpdate`, `TestMinipro7SM2IntervalCapped`, `TestMinipro7ReviewConcurrentSubmitCountsAttempts`.
- Fixture düzeltmeleri (assert gücü korundu, yalnızca geçersiz fixture verisi benzersiz kullanıcı adlarına çevrildi): `internal/storage/segments_test.go` (`TestCompactReplayAndSegments`), `internal/storage/file_test.go` (`TestWritesAfterCompactionSurviveCrash`).

## Değişen dosyalar
- `internal/storage/file.go` (snapshot sürümü, `ErrDuplicateUsername` + `commitChecked`/`commitEncoded`, `PutRatingsAtomic`+`rating.batch`, appendLine dizin-sync)
- `internal/storage/epochs.go` (bozuk dosyada hata), `internal/storage/backup.go` (arşiv-içi kullanıcı adı duplicate kontrolü)
- `internal/server/manager.go` (`writeMu`), `tactics.go`, `spaced_repetition.go` (+ SM-2 tavanı), `repertoire.go`, `studio.go` (RMW serileştirme)
- `internal/server/accounts.go`, `oauth.go` (duplicate çevirisi), `ratings.go` (atomik çift + UpdatedAt), `game.go` (Variant normalize)
- Testler: yukarıdaki 3 yeni dosya + 2 fixture düzeltmesi
- `errors.md` (#27–#31 + MINIPRO-7 ek bölümü), bu rapor, `MINIPRO_GOREVLER.md` (yalnızca MINIPRO-7 kutusu + Not, en son adımda)

## Doğrulama çıktısı
- Kırmızı koşular (düzeltmelerden önce): repertoire 8/8 "kazandı" (want 1/7), puzzle 2/16, review attempts=1/24, `Variant=""`; storage tarafı yeni API'siz derlenemedi (davranışsal kırmızı ayrıca probe ile: duplicate kabulü, sürüm alanı yokluğu, bozuk epochs'un nil hatası). Sonra hepsi yeşil.
- `go build ./...` ✅; `go vet ./...` ✅ (+ `-tags=integration` storage vet ✅); `gofmt -l .` temiz. (golangci-lint kurulu değil; tam lint CI'da, MINIPRO-10.)
- `go test -short -count=1 ./...` ✅ tüm paketler (server 51.5s final koşu).
- Kabul: `MINIPRO_TEST_DB_URL= go test -tags=integration ./internal/storage/ -count=1` ✅ (SQL olmadığı için env değişkeni kullanılmıyor; komut dosya-tabanlı entegrasyon testini koşuyor).
- Race yerine stres (`MINIPRO_RACE=0`): server `TestMinipro7 -count=50 -cpu=1,2,4,8` ✅ (51.3s; ilk koşuda fixture'a AI müdahalesi yakalandı, test `multiplayer=true` ile deterministik yapıldı), storage `TestMinipro7 -count=50 -cpu=1,2,4,8` ✅. **Race doğrulaması CI'a devredildi** (MINIPRO-10).

## Varsayımlar
- **Tek süreç varsayımı:** FileStore zaten tek yazıcı süreç varsayıyor (bellek haritaları + append log). `writeMu` da bu modele uygun süreç-içi serileştirmedir; çok-süreçli dağıtımda storage seviyesinde CAS/flock gerekir (bkz. MEVCUT DEĞİL).
- **Legacy duplicate kullanıcılar:** eski log/snapshot'lardaki duplicate normalize isimler replay'de aynen yüklenir (kurtarma asla reddetmez); benzersizlik yalnızca yeni yazmalarda zorlanır. Schema yükseltmesi snapshot yazımında v1 alanını ekler.
- **Rating defteri süreç-içi kaldı:** applied-game ledger'ı (MINIPRO-6) kalıcılaştırılmadı — odalar da süreç-içi nesneler olduğu için yeniden başlatma sonrası "aynı oyunu tekrar derecelendirme" normal akışta oluşamıyor; çökme-atomikliği asıl risk (`rating.batch` ile) kapatıldı. `rating.history` event'leri batch'ten sonra best-effort yazılmaya devam ediyor (kayıpları analitik eğrileri etkiler, dereceleri değil).
- **Epochs hata politikası:** bozuk dosyada hata döndürülüyor; `SessionManager.loadEpochs` eskiden olduğu gibi hatada epoch-0 ile başlıyor (o anahtardaki oturumlar mismatch ile reddediliyor — fail-closed korunuyor, artık sessiz değil).
- **Oyun kalıcılık politikası (belgelendi):** her onaylanmış geçiş `persistTransitionLocked` ile önce `game.put` + sonra `state` eventi olarak fsync'leniyor; oyun ortası çökmesinde en fazla cevabı dönmemiş geçiş kaybolur, onaylanmış hamle kaybolmaz. `Manager.Flush` kapanışta tüm oyunları + arena'ları yazar ve compact eder.

## MEVCUT DEĞİL / ertelenenler
- **SQL veritabanı / migration / EXPLAIN MEVCUT DEĞİL:** proje bağımlılıksız dosya deposu kullanıyor (§2–§5 bu oturumda uygulanamadı). İleride ölçek gerekirse SQLite önerisi raporda: tek dev snapshot (şu an `data/snapshot.json` ~310K ve her `Snapshot/Compact/Close`'ta tüm durum yeniden yazılıyor) ve `ListGames()`'in tüm kayıtları (PGN+snapshot ile) kopyalayan tam taramaları (`handleAnalytics`, `h2h`, `badges`, opening explorer, export her istekte çağırıyor) ileride indeksli sorgu ister. Log yazımı kayıt başına O(1) ve fsync'li olduğu için büyüme sorunu snapshot tarafında.
- **Çok-süreç kilidi MEVCUT DEĞİL:** aynı veri dizinine iki sunucu süreci açmak desteklenmiyor (kilit dosyası/flock yok). Gerekiyorsa `syscall.Flock` ile `Open`'da kilit + `Close`'da bırakma (testlerin aynı dizini canlı ikinci kez açma deseniyle çelişeceği için dikkatli tasarım gerekir).
- **Tekil oyun kaydı çifti:** `persistLocked` hâlâ `PutGame` + `AppendGameEvent("state")` iki satır; crash arası atomiklik yalnız derece çiftinde. GameRecord otoriter kayıt olduğu için pratik kayıp "state eventi eksik" ile sınırlı; istenirse `game.put` payload'ına event gömülebilir (MINIPRO-9/10'da perf ile birlikte ele alınabilir — her geçişte 2 fsync).
- **`rating.Service` ölü kodu** ve `createGenericBackup`'ın N+1 desenleri (FileStore yolu kullanılıyor) bu görevin dışında; MINIPRO-10 temizliğinde ele alınabilir.
- **Bozuk snapshot + complete log fallback'i** gelecek sürüm snapshot'ında da çalışır (log eksiksizse durum kaybı yok); reddetme yalnız compacted suffix durumunda devreye girer — bilinçli politika.

## Sonraki görevler için notlar
- MINIPRO-8 (güvenlik): kullanıcı adı benzersizliği artık storage garantisi; OAuth/Register duplicate çevirisi `ErrDuplicateUsername` üzerinden — yeni kayıt yolları aynı sentinel'i çevirmeli. Epochs bozuk dosyada artık hata veriyor; startup loglaması istenirse `loadEpochs`'a log eklenebilir.
- MINIPRO-9 (performans): baseline'da `ListGames()` kopyalama maliyetini ve her geçişteki çift fsync'i ölç; `rating.batch` deseni `game.put`+event için de uygulanabilir. Snapshot yeniden yazma maliyeti state büyüdükçe artıyor.
- MINIPRO-10 (CI): `TestMinipro7*` testleri `-race` ile ilk kez gerçek yarış kanıtını üretecek; `-tags=integration` koşusu CI'da da tanımlanmalı (SQL yok, DB_URL gerekmez). Yarış altında özellikle `TestMinipro7DuplicateUsernameRejected` ve RMW testleri yeniden koşulmalı.

## (Prompt dosyasındaki "RAPOR EK BÖLÜMÜ")

### Şema özeti ve eklenen indeks/kısıtlar

Dosya düzeni (`data/` = `storage.DataDir()`):
- `events.jsonl` — append-only log; satır = `{kind, payload}`; her yazma `O_APPEND` + `File.Sync()` (dosya ilk yaratılırken dizin de sync). ~35 tür: `user.put/delete`, `session.put/delete`, `game.put/delete`, `event.append`, `rating.put`, **`rating.batch` (yeni)**, `tournament.*`, `analysis.*`, `repertoire.*`, `review.*`, `puzzleProgress.put`, `study.*`, `rushSession.put`, `rushBest.put`, `customPuzzle.*`, `variant.*`, `leagueMembership.put`, `leagueWeek.put`, `questProgress.put`, `article*`, `challenge.put/delete`, `backup.import`, `log.compact` (marker).
- `snapshot.json` — tüm durumun JSON görüntüsü; **v1 sürüm alanlı** (yeni); alanlar: `logOffset`, `users`, `sessions`, `games`, `events`, `ratings`, `tournaments`, `analyses`, `repertoires`, `reviews`, `puzzleProgress`, `studies`, `rushSessions`, `rushBests`, `customPuzzles`, `articles`, `articleReactions`, `articleComments`, `challenges`, `segmentGen`, `variants`, `leagueMemberships`, `leagueWeeks`, `questProgress`. Atomik yazma: temp→fsync→rename→dizin fsync (`writeFileAtomic`).
- `events-gen-NNNNNN.jsonl` — SHA-256 checksum'lı segmentler (şema 1); `session-epochs.json` — v1, atomik; `lan-node-id` — atomik (LAN servisi).

"Anahtarlar" (bellek haritaları = birincil anahtarlar): User.ID, Session.Token, GameRecord.ID, GameEvent (GameID+Seq; replay'de Seq/ID ile dedup), Rating (UserID+Variant, `\x00` ayraçlı), Tournament/Analysis/Repertoire/Review/Study/RushSession/CustomPuzzle/Variant/Article(.Comment).ID, RushBest (OwnerID+Mode), LeagueWeek (WeekKey+Tier), QuestProgress (UserID+DayKey+QuestID), ArticleReaction (ArticleID+UserID+Kind), PuzzleProgress.UserID, LeagueMembership.UserID.

Eklenen kısıt (bu oturum): **normalize kullanıcı adı UNIQUE** (büyük/küçük harf + trim duyarsız, farklı ID'ler arasında) — `usernameIndex` zaten vardı, artık `PutUser` append öncesi zorluyor. Önceden var olan kısıtlar: PK benzersizliği (harita üzerine yazma — upsert semantiği), GameEvent seq/id dedup, backup arşiv checksum + sürüm (v3; sürümsüz = v1 göçü), segment checksum + şema, snapshot zorunlu alanları + logOffset sınırı, compacted log marker'ı, challenge replay cache tavanı, harita sınırları (session 4096, events/game 2048 vb. trim'leri).

İndeks/sorgu notu (SQL karşılığı): PK aramaları O(1) harita. İkincil taramalar bilinçli listelendi: `ListGames` (analytics/h2h/badges/explorer/export — tam kopya), `ListSessionsForUser`, `ListAnalyses(user)`, `ListRatings(user)`, `ListRepertoires(owner)`, `ListReviews(owner)`, `ListArticleComments(article)` vb. hepsi harita üzerinde doğrusal tarama. Kullanıcı oyun geçmişi gibi sıcak sorgu için ileride user→games ikincil indeksi veya store sorgu API'si gerekir (ölçek işi, MINIPRO-9 ölçümüyle).

### Entegrasyon testlerini çalıştırma komutu
```
go test -tags=integration ./internal/storage/ -run TestMinipro7FileStoreEndToEndIntegration -count=1 -v
# veya etiketli tüm storage paketi:
go test -tags=integration ./internal/storage/ -count=1
```
(`MINIPRO_TEST_DB_URL` kullanılmıyor: projede SQL sürücüsü yok; entegrasyon gerçek dosya sistemine karşı `t.TempDir()` içinde koşuyor. Docker/testcontainers bilinçli olarak kullanılmadı.)
