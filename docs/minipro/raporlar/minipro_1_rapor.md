# MINIPRO-1 Raporu — Hamle üretimi, kural motoru ve perft doğrulaması
DURUM: TAMAMLANDI

## Başlangıç durumu
- Ortam: `MINIPRO_ORTAM=proot-ubuntu`, `MINIPRO_RACE=0`, `GOFLAGS=-p=2`, go1.26.8 linux/arm64, `go.mod` bağımlılıksız (`module go-satranc`, go 1.22).
- Tahta temsili: 0x88 mailbox (`internal/chess/types.go`, `Position.Board [128]Piece`). Hamle üretimi `movegen.go` (`GeneratePseudoMoves`/`GenerateLegalMoves`, yasal filtre make/unmake + şah-güvenliği ile), uygulama `makemove.go` (`MakeMove`/`UnmakeMove`, artımlı Zobrist), saldırı `attack.go`, bitiş `status.go` (`InsufficientMaterial`, `ClaimableFiftyMove`, `ClaimableThreefold`, `AutomaticFivefold`). Varyantlar (960/Crazyhouse/Atomic/…) aynı çekirdeği paylaşıyor; bu görev standart satranç kurallarına odaklandı.
- Başlangıç: `go build ./...` ✅; `go test ./... -count=1` tüm paketlerde ✅ (go-satranc, ai, ai/cluster, ai/tb5, chess, chess/custom, coach, lan, matchmaking, rating, realtime, server, storage, stress). Not: kökteki `errors.md` #1'deki Crazyhouse PGN testi bu oturumun başında zaten geçiyordu (suite'in tamamı yeşildi); o düzeltme bu görevde yapılmadı, `errors.md`'ye dokunulmadı.
- Mevcut perft kapsamı eksikti: başlangıç d5 yoktu, pozisyon 3 d5 yoktu, pozisyon 4 d4 yoktu, renk aynası yoktu, `divide` yoktu; ayrıca mevcut testler d4'ü `-short` altında da koşuyordu (telefon politikasına aykırı). Özel kural testleri kısmen vardı (şah altında/geçişte rok, yatay EP açmazı, at açmazı, mat/pat, d1 hash-walk); rok varış karesi/dolu kare, hak kaybı ayrıntıları, dikey EP açmazı, EP ile şah çözme, alarak/veren terfi, çift şah, şah-hattı açmaz hareketi, krallar arası mesafe, yetersiz materyal canlı/ölü ayrımı ve tekrar eşikleri yoktu.

## Yapılanlar
- Perft tablosunu MINIPRO-1'deki 6 referans pozisyonun tamamı + pozisyon 4'ün renk aynası ile genişlettim; her pozisyonda kök konumun perft sonrası birebir korunduğunu (make/unmake) da doğruluyorum. Derinlik ≥4, `-short` altında atlanıyor; başlangıç d5 ayrıca `heavy` build tag'li dosyada.
- `divide(pos, depth)` yazdım (yalnızca test kodu): kök hamle başına düğüm sayısı; toplamın perft ile eşitliği ve başlangıç d3 için yayımlanmış divide değerleri (e2e4=600, d2d4=560, g1f3=440, b1a3=400, g1h3=400) ile doğruluyorum.
- Özel kurallar için 6 yeni test fonksiyonu (hepsi ayrı `t.Run` alt testleri): rok (varış karesi saldırıda, geçiş/varış dolu, şah/kale hareketinde ve kale alındığında hak kaybı, rokun kendisi), en passant (yalnızca hemen sonra, dikey açmaz, yatay açmaz, EP ile şahdan kurtulma), terfi (alarak Q/R/B/N, şah veren terfi, yalnızca vezirle mat olan terfi konumu), şah (çift şah, açmaz hattında hareket, tehditli kareye gidememe, iki şah yan yana gelemez), bitişler (Aptal Matı hamle dizisiyle + SAN `Qh4#`, pat, yetersiz/yaratan materyal tabloları), tekrar/beraberlik eşikleri (hash kimliği, at salınımıyla üçlü/üçlü-beşli, 50/75 sınırları).
- Derin make/unmake invariantı: 6 perft pozisyonu + başlangıçta derinlik 3'e kadar her düğümde anlık görüntü (`Position` değer eşitliği: tahta, sıra, rok hakları, EP karesi, sayaçlar, `KingSq`, hash, cepler, `Promoted`) unmake sonrası birebir geri geliyor; her adımda artımlı hash == sıfırdan `computeHash`.
- Zobrist rastgele oyun testi: sabit seed (20261211), 6 farklı başlangıç FEN'inden dönerli 1000 oyun (kısa modda 200), her ply sonrası artımlı hash == tam hash.
- `TestPerftStartPosition`'ı `chess_test.go`'dan `perft_test.go`'ya taşıdım (isim silinmedi, kapsam d5'e genişletildi); üretim koduna hiç dokunmadım.

## Bulunan hatalar
- Üretim kodunda hata bulunmadı: 6 referans pozisyonun + aynanın tüm perft değerleri yayımlanmış tablolarla birebir eşleşti; yeni kural testlerinin tamamı ilk koşuda (bir test fixture'ı hariç, bkz. aşağı) geçti. Dolayısıyla düzeltme/regresyon-test çiftine gerek kalmadı.
- Tespit edilen kapsam açıkları → düzeltme (test altyapısı): eksik perft derinlikleri (başlangıç d5, poz.3 d5, poz.4 d4), eksik pozisyon-4 aynası, eksik `divide`, `-short` altında d4 koşulması. Hepsi `perft_test.go` / `perft_heavy_test.go` ile kapatıldı.
- Geliştirme sırasında kendi yazdığım bir fixture FEN'i yasadışıydı (varış-karesi rok testi: Ra1, a-dosyasından şah veriyordu, `FromFEN` reddediyordu); siyah şah e8'e alınarak düzeltildi. Bu proje hatası değil, test verisi düzeltmesidir.

## Eklenen/değişen testler
- `internal/chess/perft_test.go`: `TestPerftStartPosition` (d1–d5, `-short`ta d≥4 atlanır), `TestPerftReferencePositions` (kiwipete d4'e, poz.3 d5'e, poz.4 d4'e, yeni `position4-mirror`, poz.5, poz.6; kök-restore denetimi), yeni `TestPerftDivide` (3 alt test), `TestChessEdgeCases` aynen korundu.
- `internal/chess/perft_heavy_test.go` (yeni, `//go:build heavy`): `TestPerftHeavyStartPositionD5`.
- `internal/chess/minipro1_rules_test.go` (yeni): `TestMinipro1CastlingRules` (6 alt test), `TestMinipro1EnPassantRules` (4), `TestMinipro1PromotionRules` (3), `TestMinipro1CheckRules` (4), `TestMinipro1GameEndRules` (Aptal Matı, pat, ölü materyal 5 alt test, canlı materyal 6 alt test), `TestMinipro1RepetitionAndDrawThresholds` (hash kimliği 5 durum, salınım tekrarı, 50/75 sınırları), `TestMinipro1MakeUnmakeInvariant` (7 konum derinlik-3 taraması + terfiyle kale-alma unmake), `TestMinipro1ZobristRandomGames`.
- `internal/chess/chess_test.go`: yalnızca taşınan testin yerine açıklama yorumu.

## Değişen dosyalar
- `internal/chess/perft_test.go` (genişletildi)
- `internal/chess/perft_heavy_test.go` (yeni)
- `internal/chess/minipro1_rules_test.go` (yeni)
- `internal/chess/chess_test.go` (test taşıma, 1 blok)
- `docs/minipro/raporlar/minipro_1_rapor.md` (bu rapor)
- `MINIPRO_GOREVLER.md` (yalnızca MINIPRO-1 kutusu + Not satırı, en son adımda)

## Doğrulama çıktısı
- `go build ./...` → ✅
- `go vet ./...` → ✅ (golangci-lint kurulu değil; protokole göre vet yeterli, tam lint CI'da)
- `go test -short -count=1 ./...` → ✅ tüm paketler (chess 1.211s; d≥4 perft atlandı, Zobrist 200 oyun)
- `go test ./... -run Perft -count=1` (ek doğrulama, kısa olmadan) → ✅ (chess 5.910s, chess/custom 3.995s)
- `go test -tags=heavy ./internal/chess/ -run TestPerftHeavy -count=1` → ✅ (d5 = 4865609, 4.63s test süresi)
- `go test ./internal/chess/ -count=1` (tam) → ✅ 9.453s (Zobrist 1000 oyun, 231274 ply)
- Stres (race yerine, `MINIPRO_RACE=0`): `go test ./internal/chess/ -run TestMinipro1…Rules -count=50 -cpu=1,2,4,8` → ✅ 0.956s. Statik inceleme: `internal/chess` içinde goroutine/sync yok; `Position` değer tipi, tüm durum çağıranın kopyasında — paylaşılan değişken durum yok. **Race doğrulaması CI'a devredildi** (MINIPRO-10 CI'a ekler; bu ortamda TSAN çalışmıyor, `errors.md` #5).
- `go test ./internal/server/ -run TestSeventyFiveMoveRuleAutomaticDraw|TestThreefoldIsClaimableFivefoldAutomatic|TestCheckmateResultAndPGN` → ✅ (75-hamle otomatik ve üçlü-talep/beşli-otomatik sunucu bağlantısı mevcut testlerle kanıtlı)
- `gofmt -l` (değişen dosyalar) → temiz.

## Varsayımlar
- Talimatlardaki çelişki uzlaşımı: (a) "d5'i heavy tag ile ayır" ile (b) "kısa olmadan tüm tablo" ikisini de sağlamak için başlangıç d5 hem kısa-olmayan ana tabloda hem `heavy` dosyasında var; `-short -tags=heavy` altında heavy kopya d5'i zorla koşar, ikisi birlikteyken d5 iki kez koşar (bilinçli, belgeli).
- Stockfish sistemde yoktu; telefona kurmadım. Referans değerler yayımlanmış perft tablolarıdır (chessprogramming wiki); divide'daki birkaç kök değeri de aynı kaynaktan.
- Zobrist: `-short` altında oyun sayısı 200'e iner (aynı invariant, kısa koşular saniyeler içinde bitsin diye); tam koşuda 1000 oyun. Oyunlar yalnızca başlangıçtan değil 6 perft FEN'inden dönerli başlar (rok/EP/terfi kapsamı için).
- 75-hamle kuralının chess-katmanı sözleşmesi eşik sabitidir (150 ply); otomatik beraberliğin kendisi `internal/server/game.go` `checkGameEnd` içinde (mat/pat kontrolünden sonra, yani son hamle mat ise mat öncelikli) ve mevcut sunucu testleriyle kanıtlıdır — bu görevde sunucu katmanına test eklemedim.
- Perft alt testlerinde `t.Parallel()` kullanmadım: sınırlı CPU/ısınma ve süre loglarının deterministik okunması için sıralı koşu.

## MEVCUT DEĞİL / ertelenenler
- Stockfish ile çapraz divide karşılaştırması: araç yok, kurulmadı (isteğe bağlı adım; yayımlanmış tablolar yeterli kanıtı verdi).
- `internal/chess/custom` paketinin kendi hareket üreticisi bu görevde kapsam dışıydı; kendi perft testleri (`TestPerftStandardStart` vb.) koşulda yeşil kaldı, dokunulmadı.

## Sonraki görevler için notlar
- MINIPRO-2 (notasyon): SAN tarafında mat işareti doğrulandı (`Qh4#`); tekrar kimliği için hash'in EP'yi yalnızca yasal EP hamlesi varsa içermesi (FIDE) hazır — SAN/PGN testleri buna güvenebilir.
- MINIPRO-3 (yaşam döngüsü/saat): server tarafında üçlü-talep/beşli-otomatik ve 75-otomatik zaten `draw_rules_test.go` ile kanıtlı; claim akışları ve mat önceliği korunmalı.
- MINIPRO-10 (CI/final): CI'a `-race` ve istenirse `-tags=heavy` (başlangıç d5) koşuları eklenmeli; telefonda `-short` d≥4'ü bilerek atlıyor.
- `errors.md` #1 bu oturumda geçiyor olmasına rağmen bu görevde düzeltilmediği için güncellenmedi; güncellemek isteyen görev sahibi doğrulayarak "çözüldü" işaretlemeli.

## RAPOR EK BÖLÜMÜ — Perft tablosu
Beklenen = yayımlanmış referans (chessprogramming perft sonuçları); bulunan = bu oturumdaki koşu; süreler makine yüküne bağlı yaklaşık değerlerdir.

| Pozisyon | Derinlik | Beklenen | Bulunan | Süre |
|---|---|---|---|---|
| başlangıç | 1 | 20 | 20 | 65µs |
| başlangıç | 2 | 400 | 400 | 607µs |
| başlangıç | 3 | 8902 | 8902 | 11.5ms |
| başlangıç | 4 | 197281 | 197281 | 117ms |
| başlangıç | 5 | 4865609 | 4865609 | 2.706s |
| kiwipete | 1 | 48 | 48 | 37µs |
| kiwipete | 2 | 2039 | 2039 | 708µs |
| kiwipete | 3 | 97862 | 97862 | 60ms |
| kiwipete | 4 | 4085603 | 4085603 | 1.902s |
| pozisyon 3 | 1 | 14 | 14 | 24µs |
| pozisyon 3 | 2 | 191 | 191 | 265µs |
| pozisyon 3 | 3 | 2812 | 2812 | 2.6ms |
| pozisyon 3 | 4 | 43238 | 43238 | 24ms |
| pozisyon 3 | 5 | 674624 | 674624 | 438ms |
| pozisyon 4 | 1 | 6 | 6 | 18µs |
| pozisyon 4 | 2 | 264 | 264 | 144µs |
| pozisyon 4 | 3 | 9467 | 9467 | 3.7ms |
| pozisyon 4 | 4 | 422333 | 422333 | 256ms |
| pozisyon 4 ayna | 1 | 6 | 6 | 29µs |
| pozisyon 4 ayna | 2 | 264 | 264 | 224µs |
| pozisyon 4 ayna | 3 | 9467 | 9467 | 6.0ms |
| pozisyon 4 ayna | 4 | 422333 | 422333 | 235ms |
| pozisyon 5 | 1 | 44 | 44 | 19µs |
| pozisyon 5 | 2 | 1486 | 1486 | 545µs |
| pozisyon 5 | 3 | 62379 | 62379 | 50ms |
| pozisyon 6 | 1 | 46 | 46 | 30µs |
| pozisyon 6 | 2 | 2079 | 2079 | 1.9ms |
| pozisyon 6 | 3 | 89890 | 89890 | 46ms |

Bulunan hatalar özeti: üretim kodu hatası yok (belirti → kök neden → düzeltme zinciri kurulmadı); yalnızca test kapsamı açıkları yukarıdaki gibi kapatıldı, regresyon testleri tablodaki derinliklerin ve `minipro1_rules_test.go` alt testlerinin kendileridir.
