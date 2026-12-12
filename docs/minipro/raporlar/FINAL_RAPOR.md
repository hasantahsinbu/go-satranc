# FINAL RAPOR — go-satranc MiniPro döngüsü (MINIPRO-1..10)

Tarih: 2026-12-11 · Ortam: Android telefonda Termux → proot-distro Ubuntu (go1.26.8 linux/arm64, `MINIPRO_RACE=0`, `GOFLAGS=-p=2`) · Kapsam: bağımlılıksız Go satranç platformu (kural motoru, notasyon, oyun/saat yaşam döngüsü, SSE gerçek-zamanlı çok oyunculu katman, Glicko-2 derecelendirme + eşleştirme, dosya-tabanlı kalıcılık, güvenlik, performans/yük, motor entegrasyonu, e2e + CI kapıları).

## Genel sağlık puanı: 86 / 100

Gerekçe (ağırlıklı): doğruluk ve bütünlük kanıtları çok güçlü — perft tablosu birebir, make/unmake + Zobrist invariantları, 4 fuzz hedefi, saat/sonuç/derece idempotentlik ve atomikliği, güvenlik negatif test matrisi, SSE dayanıklılık matrisi (a–e senaryoları), e2e kullanıcı akışı (3 varyant) ve gerçek ikili motor süreci. Puanı kıranlar: race dedektörü bu ortamda hiç koşulamadı (CI'a devredildi, henüz ilk yeşil koşu görülmedi), server kapsama %79.7 hedefin 0.3 altında, telefon yükünde p99 hedefi kaçırıldı (cihaz/proot koşulu), bazı ürün kararları hâlâ açık (abandon, replay bayt tavanı, TC havuzları, renk ataması), tek-süreç FileStore ölçek sınırları.

## Sayılar

- **Düzeltmeler:** errors.md özet tablosunda 41 ✅ satırı — 38 kod düzeltmesi (MINIPRO-2: 3, MINIPRO-3: 4, MINIPRO-4: 7, MINIPRO-5: 3, MINIPRO-6: 5, MINIPRO-7: 5, MINIPRO-8: 8, MINIPRO-9: 2, MINIPRO-10: 1) + 2 önceden-düzelmiş doğrulama (#1/#2) + 1 CI toolchain aksiyonu (#39). Şiddet dağılımı: 2 high (PGN sonsuz döngü, arena snapshot yarışı), ~13 medium/high-orta, kalanı low/perf.
- **Testler:** `func TestMinipro*` toplamı 140 (10 görev). MINIPRO-10'da eklenen: 22 test fonksiyonu + 3 e2e senaryosu (aynı sayıya dahil) ve 1 gerçek-süreç engine testi. Her düzeltme kırmızı→yeşil regresyon testiyle geldi.
- **Kapsama (final):** ağırlıklı genel %76.2 (hedef ≥70 ✅); chess %91.8 (≥90 ✅); rating %93.9, matchmaking %88.1 (≥80 ✅); server %79.7 (hedefe 0.3 puan eksik, kritik fonksiyonlar ≥%90); kök %74.2, ai %87.2, realtime %81.8, storage %56.3, cluster %74.3, tb5 %40.6, custom %70.1, coach %78.2, lan %67.6, stress %86.1.
- **Lint:** golangci-lint 94 bulgu → 0 (yerelde kuruldu ve koşuldu; CI `lint` işi de aynı kapıyı koşar). govulncheck: yamalı toolchain'de **0 affecting** (yerel go1.26.8'de 16 stdlib — #39, CI pinlendi).
- **Performans (telefon):** PGN parse −%83, FEN tahsisleri 17→1, hub replay reallocasyonu giderildi; yük platosu ≈330 hamle/sn, hata %0, goroutine/FD sızıntısız (p99 <150ms hedefi bu cihazda sağlanamadı: 435ms @250 oyuncu).

## Açık kalan riskler (önem sırasıyla)

1. **Race kanıtı yok (yerelde).** Tüm eşzamanlılık düzeltmeleri invariant stresleriyle kanıtlandı ama TSAN hiç koşmadı. İlk CI `race` koşusu MINIPRO-4..9 testlerini dedektörle ilk kez çalıştıracak — kırmızı çıkarsa düzeltme gerekir. (Orta-yüksek bilgi riski; kod incelemeleri temiz.)
2. **Ürün kararı bekleyen oyun kuralları:** kopan oyuncu saati süresiz duraklatıyor (abandon yenilgisi yok), ilk-hamle süresi yok, renk dengeli eşleştirme yok, zaman-kontrolü-başına derece yok. Bunlar hatadan çok eksik ürün tanımı; dereceli oyunda suistimal yüzeyi (bilerek kopma) barındırıyor.
3. **Tek-süreç FileStore ölçek sınırları:** aynı veri dizinine ikinci sunucu süreci = desteklenmiyor (kilit yok); `ListGames()` her istekte tam kopya; her geçişte çift fsync; tek dev snapshot. Bellek/CPU tavanı telefon ölçümlerinde görüldü (replay ring ~1–2 MB/oda canlı heap).
4. **Telefon performansı:** proot + paylaşılan CPU'da throughput ~330 hamle/sn'de plato yapıyor; gerçek Linux sunucuda davranışın farklı olması bekleniyor ama ölçülmedi. 500+ oda hedefinde kapasite planı bu veriye dayanmalı.
5. **Güvenlik artıkları:** hesap-başına login kısma yok (IP strict kademe var), şifre sıfırlama yok, cluster-status ucu kimliksiz (redaksiyonlu), aynı-IP sockpuppet verisi eşleştirmede tutuluyor değil, bazı 500 yanıtları iç hata metni döndürüyor.
6. **tb5 kapsama %40.6:** ağır üretim/codec yolları gerçek CLI milestone'unda koşuyor; birim kapsama düşük ama yol canlı kanıtlı.
7. **Dökümantasyon borcu:** `docs/ROADMAP.md` "açık defektler" tablosu eski (errors.md #4, düşük).

## Ürünü chess.com seviyesine taşımak için ilk 10 teknik adım

1. **İlk CI koşusunu yeşil yap:** race/lint/heavy/e2e/fuzz/load işlerini izle; race bulgularını (varsa) kapat, lint sürüm farklarını sabitle. Bu, on görevin tüm kanıtını tek kapıda birleştirir.
2. **Abandon/ilk-hamle kuralları:** kopma süresi sonunda hükmen yenilgi + derecesiz erken abort; ürün kararını verip `MINIPRO-3` test desenine bağla.
3. **Renk dengeli eşleştirme + köprü:** `MatchDetails`'e `roomId` ve renk alanları; oyun geçmişi sayaçlarıyla dengeli atama; web istemcisini eşleştirme API'sine bağla.
4. **Zaman-kontrolü derece havuzları (opsiyonel):** anahtar geçişi + migration planı; yoksa variant havuzlarının yeterli olduğunu ürün belgesine yaz.
5. **Replay bayt tavanı + oyun kaydı tek-satır atomikliği:** hub replay'i bayt bütçeli yap; `game.put` + state event'ini tek satır yaz (derece çiftindeki `rating.batch` deseninin aynısı).
6. **FileStore ölçeği:** kullanıcı→oyun ikincil indeksi (ListGames tam taramasını bitir), artımlı snapshot; çok-süreç istenirse `flock` + CAS değerlendirmesi. Alternatif: SQLite yolu için ADR.
7. **Web istemcisi güncellemeleri:** oda hamlelerinde `ply` token'ı gönder, SSE handler'ında seat `LastSeen` tazele, kalan tüm SSE handler'larını `SubscribeWithReplay`'e taşı.
8. **Güvenlik sertleştirme turu:** hesap-başına ilerlemeli login gecikmesi, cluster-status'a kapı (loopback/token), 500 yanıtlarında jenerik metin, Ably token'ını query'den header/cookie'ye.
9. **Şifre sıfırlama + e-posta doğrulama akışı** (yoksa): tek-kullanımlık süreli token, aynı zamanlama disiplini (dummy hash deseni hazır).
10. **Gerçek sunucu yük ölçümü + kapasite bütçesi:** CI `load` işini 250+ oyuncuya çıkarıp p99 hedefini gerçek donanımda doğrula; replay bayt tavanı ve oda başına bellek bütçesini metriklerle sabitle; `benchstat`'i CI'a ekle.

## Doğrulama özeti (MINIPRO-10 final koşusu)

build ✅ · vet ✅ · golangci-lint 0 bulgu ✅ · tam suite ✅ · perft (tam) ✅ · heavy d5 ✅ · integration ✅ · e2e (3 senaryo) ✅ · engine ikili süreç ✅ · govulncheck (1.26.12) 0 affecting ✅ · race ⚠️ CI'a devredildi (yerel TSAN yok).
