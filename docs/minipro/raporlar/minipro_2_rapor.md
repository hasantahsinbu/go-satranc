# MINIPRO-2 Raporu — Notasyon: FEN, SAN, UCI, PGN ayrıştırma ve üretimi
DURUM: TAMAMLANDI

## Başlangıç durumu
- Ortam: `MINIPRO_ORTAM=proot-ubuntu`, `MINIPRO_RACE=0`, `GOFLAGS=-p=2`, go1.26.8 linux/arm64, `go.mod` bağımlılıksız.
- Başlangıç: `go build ./...` ✅; `go test ./... -count=1` tüm paketlerde ✅ (`errors.md` #1 bu oturumda da geçiyordu; #3 kısmen önceden giderilmişti — şah/piyon/sayma ve sıra-olmayan-şah kontrolleri ortaklaşmıştı, rok/EP tutarlılığı hâlâ yalnız `ValidateFEN`'deydi).
- Envanter (görev öncesi): FEN `FromFEN` (`internal/chess/position.go`), `ValidateFEN` (`fenvalidate.go`), `Position.FEN()`; SAN `MoveToSAN` (`notation.go`), `findSANMove`+`normalizeSAN` (`pgn.go`, dışa kapalı); UCI için chess paketinde ortak çözümleyici **yoktu** — kopyalar: `internal/server/analysis.go:parseUCIMove`, `internal/ai/uci.go:parseUCIMove` (motor protokolü, `UCI_Chess960` kapılı), `internal/ai/puzzles.go:puzzleMove`, `internal/ai/tt_wire.go:ttParseMove`, `internal/server/lessons.go:hasLegalUCI`, `internal/server/generated_puzzles.go:findMoveByUCI`; üretim tarafı `moveToUCI`/`ucify`/`uciOf` üç kopyaydı. PGN: `ParsePGN`/`retainPGNAnnotations`/`stripPGNAnnotations` (`pgn.go`), `ExportPGN` (`notation.go`), `ParsePGNTree`/`ExportPGNTree` (`pgn_tree.go`). Kullanım: `internal/server/{coach_report,repertoire,opening_explorer}.go` (`ParsePGN`), `{study,studio,qol}.go` (`ParsePGNTree`), `game.go` (`ExportPGN`), `internal/coach` (`MoveToSAN`/`FromFEN`).
- Mevcut fuzz hedefleri farklı isimlerdeydi (`FuzzFromFEN`, `FuzzSANParsing`, `FuzzParsePGN`, `FuzzPGNTreeCodec`); görevdeki dört isimden yalnız `FuzzParsePGN` vardı, `FuzzParseUCI` yoktu. `errors.md` #3 ve MINIPRO-1 raporu okundu.

## Yapılanlar
- **FEN:** Rok hakkı tutarlılığı (standart ev kareleri / Chess960 Shredder kale dosyası) ve EP tutarlılığı (yatay, hedef boş, arkasında doğru renk piyon, önü boş) denetimleri `validateCastlingRights`/`validateEnPassant` yardımcılarına çıkarıldı; `FromFEN` ve `ValidateFEN` ikisi de bunları çağırıyor. Eksik sayaç (4/5 alan) **reddediliyor** (6 alan zorunlu, 7. alan yalnız varyant işaretçisi) — politika korundu ve testle belgelendi. Baş sıfırlı sayaçlar (`00`) da kanonik olmadığı için reddediliyor (mevcut davranış).
- **SAN:** `normalizeSAN` genişletildi (aşağıdaki tolerans tablosu) ve dışa açık `ParseSAN` eklendi (`chess.ParseSAN`); `internal/server` `matchMove` artık ona delege ediyor. Belirsiz girdi, üretilen kanonik SAN'ların hiçbirine eşleşmediği için doğal olarak reddediliyor.
- **UCI:** Chess paketine `MoveToUCI` + `ParseUCIMove` eklendi (tek sözdizimi: küçük/büyük harf ve boşluk toleransı, terfi soneki zorunlu, drop `N@f3`, Chess960'ta hem şah→varış hem şah→kale rok gösterimi, standartta yalnız şah→varış, `0000` reddi). Sunucunun `parseUCIMove`'u buna delege ediyor. AI motoru çözümleyicisi (`internal/ai/uci.go`) kasıtlı olarak ayrı tutuldu: mevcut testler şah→kale gösteriminin `UCI_Chess960` açık değilken reddini şart koşuyor (motor protokolü semantiği).
- **PGN okuma:** UTF-8 BOM toleransı; `;` satır yorumları (`ParsePGNTree`'de artık düğüm üretmiyor, `retainPGNAnnotations`'ta ply saymıyor); yorum içi parantezler varyasyonu erken bitiremiyor; çok oyunlu dosyada `ParsePGN` **yalnız ilk oyunu** (etiketler + ilk sonuç işaretine kadar) dönüyor, `ParsePGNAll` satır sınırında bölen tüm oyunları dönüyor; hata mesajı `illegal PGN move "X" at ply N (move M, <taraf> to move)` biçiminde; giriş sınırları tek oyun 10 MiB / tüm dosya 64 MiB, ağaç varyasyon derinliği 256 (ötesi dengeli grup olarak atlanıyor, ana hat sürüyor).
- **PGN yazma:** `ExportPGN` 80 sütununda sarıyor (sözcük sınırında; 80'i aşan tek sözcük olduğu gibi kalır); vurgular (`[%csl ...]`) artık yorum süslü parantezinin **içine** yazılıyor (önceden yorum dışında yazılıp tekrar okunamıyordu); yorumdaki `{`/`}` karakterleri temizleniyor. Etiket sırası ve sonuç sonda davranışı korundu.
- **Fuzz:** `FuzzParseFEN`, `FuzzParseSAN` (sabit 5 pozisyon), `FuzzParseUCI` yeni; `FuzzParsePGN` tohumları ve gidiş-dönüş değişmeziyle genişletildi. Eski hedefler (`FuzzFromFEN` vb.) silinmedi.
- `errors.md` #3 "çözüldü (MINIPRO-2)" işaretlendi; bulunan iki yeni hata #6/#7 olarak eklendi.

## Bulunan hatalar
1. **`FromFEN` rok/EP tutarsızlıklarını kabul ediyordu** (`errors.md` #3'ün kalan kısmı) → belirti: `FromFEN("... w K - ...")` kalesizken bile kabul; kök neden: ev-karesi/kale-dosyası ve EP denetimleri yalnız `ValidateFEN`'deydi → düzeltme: ortak yardımcılar (`fenvalidate.go:100,142`, `position.go` çağrısı) → test: `TestMinipro2FENRejectsInvalid` (44 durum, iki giriş de reddetmeli) + `FuzzParseFEN` eşdeğerlik değişmezi.
2. **`retainPGNAnnotations` sonsuz döngü** → belirti: `ParsePGN("1. e4 ) e5 *")` hiç dönmüyor (probe ile doğrulandı, süreç timeout ile öldürüldü; yorum içi `)` da aynı) → kök neden: sıfır uzunluklu sözcükte dizin geri alınıyordu → düzeltme: ilerleme garantili durum makinesi + yorum-önceliği (`pgn.go`) → test: `TestMinipro2PGNMalformedNoHang`. **Şiddet: yüksek** (düşmanca PGN sunucu isteğini sonsuza asar).
3. **BOM'lu PGN reddediliyordu / ağaçta etiket kaybı** → kök neden: BOM ilk sözcüğe yapışıyordu → düzeltme: giriş BOM soyma (`ParsePGN`, `ParsePGNTree`) → test: `TestMinipro2PGNReading/bom-ve-crlf`.
4. **Çok oyunlu PGN birleşiyordu** → belirti: iki oyun `[e4 e5 d4 d5]`, etiketler ikinci oyundan geliyordu; sonuç-sonrası hamleler oyuna ekleniyordu → kök neden: etiketler tüm dosyadan, hamleler sonuçtan sonra da çözülüyordu → düzeltme: `splitPGNGames` + ilk-oyun sınırı + sonuçta dur + `ParsePGNAll` → test: `TestMinipro2PGNMultipleGames`.
5. **`exd6 e.p.` PGN'de yasadışı, SAN'da eşleşmezdi** → düzeltme: `normalizeSAN` e.p. sonekini ve bağımsız `e.p.` sözcüğünü kabul ediyor → test: `TestMinipro2SANParsingTolerance/ep-*`, `TestMinipro2PGNReading/ep-yazimi`.
6. **SAN tolerans eksikleri**: `e8Q`, `o-o`, küçük harf taş/kare reddediliyordu → politika + `normalizeSAN` yenilemesi → test: `TestMinipro2SANParsingTolerance`.
7. **UCI'da ortak çözümleyici yoktu; sunucu kopyası drop/960 kabul etmiyordu, `ttParseMove` kısa girdide panic üretiyordu** (üretim çağrısı önceden doğruladığı için gizli) → düzeltme: `chess.ParseUCIMove`/`MoveToUCI`, sunucu delegasyonu, `ttParseMove` boy koruması → testler: `TestMinipro2UCI`, `TestMinipro2ServerParseUCIMoveDelegates`, `TestTTParseMoveShortInputNoPanic`.
8. **`ExportPGN` vurguları okunamayan biçimde yazıyordu ve 80-sütun sarma yoktu** → belirti: `[%csl ...]` yorum dışında kaldığı için çıktının kendisi `ParsePGN`'de yasadışı hamle veriyordu (uzun yorumlar/note'lar 80'i aşıyordu) → düzeltme: vurgular yorum içinde + satır yazıcı → test: `TestMinipro2PGNExport`.
9. **`ParsePGNTree`'de `;` satır yorumları hamle düğümü oluyordu; derin varyasyon sınırsız özyineleme; sınırsız giriş boyu** → düzeltme: tokenizer'da satır yorumu durumu, 256 derinlik sınırı (dengeli grup atlama), 10 MiB giriş sınırı → test: `TestMinipro2PGNReading/derin-varyasyon-10000`, `FuzzPGNTreeCodec` (mevcut).

## Eklenen/değişen testler
- `internal/chess/minipro2_notasyon_test.go` (yeni): `TestMinipro2FENRoundTripValid`, `TestMinipro2FENRejectsInvalid` (44 alt test), `TestMinipro2FENMissingCountersPolicy`, `TestMinipro2SANGeneration` (dosya/yatay/iki-ayrım, rok, terfi, mat), `TestMinipro2SANParsingTolerance` (19 alt test), `TestMinipro2SANRejectsAmbiguousAndIllegal`, `TestMinipro2SANAndUCIRoundTripRandomGames` (sabit seed, SAN+UCI gidiş-dönüş), `TestMinipro2UCI` (kabul/red tabloları, 960 şah→kale, crazyhouse drop), `TestMinipro2PGNReading` (tam özellikli belge, ağaç varyasyonu, BOM/CRLF, FEN'li siyah başlangıç, hamle-nos biçimleri, sonuçlar), `TestMinipro2PGNMultipleGames`, `TestMinipro2PGNExport` (80-sütun, etiket sırası, nitelik gidiş-dönüşü), `TestMinipro2PGNErrors` (ply/hamle-no/taraf mesajı, aşırı boyut), `TestMinipro2PGNMalformedNoHang` (sapmış `)`/`}`, kapanmamış yorum/varyasyon, 10.000 derinlik).
- `internal/chess/fuzz_minipro2_test.go` (yeni): `FuzzParseFEN`, `FuzzParseSAN`, `FuzzParseUCI`.
- `internal/chess/fuzz_test.go`: `FuzzParsePGN` tohumları + gidiş-dönüş değişmezi genişletildi.
- `internal/server/minipro2_uci_test.go` (yeni): `TestMinipro2ServerParseUCIMoveDelegates`.
- `internal/ai/tt_wire_test.go`: `TestTTParseMoveShortInputNoPanic` eklendi.
- **Fixture düzeltmeleri** (iddialar zayıflatılmadı; FEN'ler önceden de `ValidateFEN`'e göre yasadışıydı): `internal/chess/variant_test.go` ve `audit_regression_test.go` ile `internal/ai/uci_test.go`, `chess960_analysis_test.go`'daki rok-hakkı FEN'lerine eksik siyah kaleler eklendi / kale dosyası harfi `CAha`→`CHha` düzeltildi; `chess_test.go` ve `minipro1_rules_test.go`'daki EP fixture'ından d7 piyonu kaldırıldı (EP yolu doluydu); `internal/ai/eco_canonical_test.go` fixture'larına gerçek kaleler eklendi, siyah-EP durumu `-` yapıldı.

## Değişen dosyalar
- `internal/chess/position.go`, `fenvalidate.go` (ortak rok/EP doğrulaması)
- `internal/chess/notation.go` (`MoveToUCI`, `ParseUCIMove`, 80-sütun `ExportPGN`, vurgu biçimi)
- `internal/chess/pgn.go` (`normalizeSAN`, `ParseSAN`, BOM/limit/çoklu-oyun, `stripPGNAnnotations`/`retainPGNAnnotations` yeniden yazımı)
- `internal/chess/pgn_tree.go` (BOM, `;` yorumları, derinlik sınırı, boyut sınırı)
- `internal/server/analysis.go` (`parseUCIMove`/`matchMove` delegasyonları)
- `internal/ai/tt_wire.go` (boy koruması)
- Testler: yukarıdaki 5 dosya + fixture düzeltmeleri (`variant_test.go`, `audit_regression_test.go`, `chess_test.go`, `minipro1_rules_test.go`, `internal/ai/{uci_test,eco_canonical_test,chess960_analysis_test}.go`)
- `errors.md` (#3 çözüldü işareti + MINIPRO-2 ek bölümü #6/#7)
- `docs/minipro/raporlar/minipro_2_rapor.md` (bu rapor), `MINIPRO_GOREVLER.md` (yalnız MINIPRO-2 kutusu + Not)

## Doğrulama çıktısı
- `go build ./...` → ✅
- `go vet ./...` → ✅ (golangci-lint kurulu değil; tam lint CI'da — MINIPRO-10)
- `go test -short -count=1 ./...` → ✅ tüm paketler (önce iki fixture-kaynaklı kırılma ayıklanıp düzeltildi)
- `go test -count=1 ./...` (tam) → ✅ tüm paketler — chess 16.4s, ai 34.2s, server 52.8s
- `go test ./internal/chess/ -run 'TestMinipro2(PGNMalformedNoHang|SANRejects|FENRejects|UCI|PGNErrors)' -count=50 -cpu=1,2,4,8` → ✅ 6.5s. Statik inceleme: notasyon yollarında paylaşılan değişken durum yok (saf fonksiyonlar, konum kopyası üzerinde); **race doğrulaması CI'a devredildi** (`MINIPRO_RACE=0`, `errors.md` #5; MINIPRO-10 CI'a ekler).
- Fuzz (ayrıntısı ek bölümde): 4 hedef × 60 sn, `-parallel=2` → ✅ çökme yok; `testdata/fuzz` altında korpus oluşmadı.
- `gofmt -l` (değişen dosyalar) → temiz.

## Varsayımlar
- Eksik sayaçlı FEN (4/5 alan) toleranslı kabul yerine **reddediliyor**; 6 alan standarttır ve mevcut testler de bunu şart koşuyordu.
- SAN'da yanlış/fazla `+`/`#` işareti doğrulamadan kabul ediliyor (yalnızca üretilen kanonik biçim karşılaştırılıyor); gerekli olandan farklı ya da gereksiz belirsizlik giderme (`Ng1f3`, `N1d2`) reddediliyor — girdi yazımı kanonik olmalıdır.
- Büyük/küçük harf: kare taş harfleri ve N/R/Q/K duyarsız; `B`/`b` ayrımı (fil ↔ b-piyonu) korunuyor, o yüzden `bc4` fil hamlesi olarak okunmuyor.
- UCI'de büyük harf toleranslı (`E7E8Q` kabul); şah→kale gösterimi yalnız konum Chess960 ise kabul ediliyor (chess katmanında motor bayrağı kavramı yok; AI motorundaki `UCI_Chess960` kapısı motor katılımcısı için korundu).
- `ParsePGN` çok oyunlu dosyada ilk oyunu döner (imza tek oyun); tümü için `ParsePGNAll`. Aynı satırda sonuçtan sonra başlayan etiketsiz ikinci oyun `ParsePGNAll`'da bölünmez (satır sınırı varsayımı), ama `ParsePGN` ilk oyunu doğru döner.
- `MoveToUCI` rok için şahın varış karesi gösterimini üretir (hamlenin kendisinde kale karesi bilgisi yok); çözümleyici iki gösterimi de kabul eder.
- 80-sütun garantisi sözcük düzeyindedir; 80 karakterden uzun tek sözcük (ör. çok uzun tek sözcüklü bir yorum) bölünmeden satırda kalır.
- Stokfish/telefona araç kurulmadı; referans SAN/FEN değerleri kurallardan ve mevcut yayımlanmış perft konumlarından türetildi.

## MEVCUT DEĞİL / ertelenenler
- `internal/chess/custom` paketinin kendi SAN/PGN'i (`custom/san.go`) bu görevin kapsamı dışıydı; dokunulmadı, testleri yeşil kaldı.
- Sunucudaki diğer kopya UCI çözümleyicileri (`lessons.go:hasLegalUCI`, `generated_puzzles.go:findMoveByUCI`) dahili (üretilmiş) veriyle çalıştığı için delege edilmedi; ikincisi 5 karakterden uzun girdide soneki yok sayıyor — dahili veri için zararsız, istenirse MINIPRO-5/10'da birleştirilebilir.
- `extractMovetext` (`internal/server/analysis.go`) kendi sözcük çözümlemesini koruyor; `e.p.` gibi uç durumlar orada ayrıca ele alınmadı (PGN içe aktarma `ParsePGN` üzerinden gidiyor).

## Sonraki görevler için notlar
- MINIPRO-3 (yaşam döngüsü/saat): `chess.ParseSAN` ve `chess.ParseUCIMove` artık hamle girişi için kanonik iki kapı; sunucu `matchMove` ikisini de kullanıyor. `ParsePGN` çok-oyun dosyada ilk oyunu döner — toplu içe aktarma gerekiyorsa `ParsePGNAll` kullanın.
- MINIPRO-4 (eşzamanlılık): notasyon katmanı saf fonksiyonlardan oluşuyor; paylaşılan durum bulgusuna gerek yok. `ParsePGN` 10 MiB sınırı HTTP gövde sınırlarıyla uyumlu tutulmalı.
- MINIPRO-5 (WebSocket): istemci hamleleri `parseUCIMove` toleranslarıyla (büyük harf, drop, 960) çözülüyor; protokol belgesine bu tablo alınabilir.
- MINIPRO-10 (CI): fuzz hedefleri (`FuzzParseFEN` vb.) ve `-race` CI'a eklenmeli; telefonda 60 sn'lik fuzz koşuları yapıldı (sonuçlar aşağıda), CI'da daha uzun koşu önerilir.

## RAPOR EK BÖLÜMÜ

### Fuzz özeti
Koşu biçimi: `go test -run=^$ -fuzz=<Hedef> -fuzztime=60s -parallel=2 ./internal/chess/` (`GOFLAGS=-p=2` korundu). Çökme bulunmadı; `internal/chess/testdata/fuzz/` altında kalıcı korpus oluşmadı (yalnız çökme durumunda yazılır). SAN/PGN koşularındaki son saniyelerdeki `0/sec` kesintisi, fuzzer'ın son aşamadaki ilgi çekici girdi küçültme evresidir; koşular `PASS` ile tamamlandı.

| Hedef | Süre | Yürütme | Bulunan çökme | Düzeltme |
|---|---|---|---|---|
| `FuzzParseFEN` | 60 sn | 1.407.822 | yok | — |
| `FuzzParseSAN` (sabit 5 pozisyon) | 60 sn | 114.415 | yok | — |
| `FuzzParsePGN` | 60 sn | 183.601 | yok | — |
| `FuzzParseUCI` | 60 sn | 1.361.229 | yok | — |

Not: Sonsuz döngü hatası (#2) fuzz'da değil, hedefli probe ile bulundu; `FuzzParsePGN` tohumlarına sapmış `)` ve yorum-içi-parantez girdileri kalıcı tohum olarak eklendi.

### Tolerans politikası tablosu

**FEN** — Kabul: 6 alan (+ 7. alanda varyant işaretçisi), kanonik sayaç yazımı. Red: eksik alan (4/5), baş sıfırlı/negatif/harfli sayaçlar, 8'den çok/az satır-sütun, `0`/`9` rakamları, bilinmeyen taş, 0/2+ şah (Atomic/Antichess terminal biçimleri hariç), 1./8. yatayda piyon, sırası olmayanın şah altında olması, kalesiz/şahı-yerinde-olmayan rok hakkı (KQkq ev kareleri; Shredder'da ilan edilen dosyada doğru renk kale), EP'de yanlış yatay/dolu hedef/arkada piyon yok/önü dolu/yanlış renk piyon.

**SAN** — Kabul edilen "hatalı ama anlaşılır" biçimler: `0-0`/`0-0-0`, `o-o`, `O-O+`/`#` (yanlış bile olsa), `Nf3!?`, `e8Q` (= olmadan), `e8=q`, `exd6 e.p.` / `exd6e.p.`, taş harfinde küçük harf (`nf3`), karede büyük harf (`NF3`, `E4`), PGN'de bağımsız `e.p.` sözcüğü. Reddedilenler: belirsiz girdi (`Nd2` iki at gidebilirken), gereksiz/farklı belirsizlik giderme (`Ng1f3`, kanonik olmayan `N1d2`), yasadışı hamle, `a8=K` (standart), eksik terfi parçası (`a8`), UCI biçimi (`e2e4`), `b`/`B` belirsizliği (`bc4` fil sayılmaz).

**UCI** — Kabul: boşluk kırpma, büyük harf (`E7E8Q`), drop (`N@f3`, `P@e4`), Chess960'ta şah→kale (`e1h1`) ve şah→varış (`e1g1`). Red: boş/kısa/uzun girdiler, terfi soneki eksik (`a7a8`) ya da geçersiz (`a7a8x`, standartta `a7a8k`), yasadışı/yanlış-taraf hamlesi, standart konumda `e1h1`, `0000` null hamlesi, şah drop'u (`K@e4`), cebe sahip olmayan konumda drop.

**PGN** — Kabul: UTF-8 BOM, CRLF, Türkçe/UTF-8 etiket değerleri, 7 zorunlu + ek etiketler, `{yorum}` + `;satır yorumu`, iç içe varyasyonlar (ana hat etkilenmez), `$N` NAG'lar, hamle sonu `!?` ekleri, `1. e4` / `1...e5` / `1.e4` biçimleri, `FEN`/`SetUp` ile siyah başlangıç, çok oyunlu dosya (`ParsePGNAll`), sonuç işaretinde bitiş. Red/bound: yasadışı hamlede ply + hamle-no + taraf içeren hata, geçersiz `FEN` etiketi, tek oyunda 10 MiB / dosyada 64 MiB aşımı, 256'dan derin varyasyon (grup atlanır, hata değil). Sapmış `)`/`}` ve kapanmamış yorum/varyasyon çökme/asılı kalma olmadan hata ya da kısmi ana hat üretir.
