#!/usr/bin/env bash
# =====================================================================
#  MiniPro döngüsü — Android → Termux → proot-distro Ubuntu için
#  Her görev AYRI bir `opencode run` süreci = YENİ OTURUM (bağlam sıfır)
#
#  ÖNCE Termux'ta (proot'a girmeden):  termux-wake-lock
#  Sonra:                               proot-distro login ubuntu
#
#  Kullanım (Ubuntu içinde, go-satranc klasöründe):
#    bash scripts/minipro_calistir.sh --kurulum   apt paketleri + güncel Go + Go araçları
#    bash scripts/minipro_calistir.sh             sıradaki işaretsiz görevden başla, hepsini bitir
#    bash scripts/minipro_calistir.sh --tek 4     yalnızca MINIPRO-4'ü (yeniden) çalıştır
#    bash scripts/minipro_calistir.sh --sifirla   tüm [x] işaretlerini kaldır
#
#  Ortam değişkenleri:
#    MODEL=provider/model   ör. anthropic/claude-sonnet-4-5 (boşsa OpenCode varsayılanı)
#    MAX_DENEME=3           görev başına deneme
#    OTO_ONAY=1             opencode run --auto (araç izinlerini sormadan onayla)
#    DOGRULA=1              ajan işaretledikten sonra betik de build/vet/test -short çalıştırır
#    GIT_COMMIT=1           başlangıçta ve her başarılı görevden sonra commit
#    SURE_LIMIT=0           oturum başına saniye sınırı (0 = sınırsız)
#    SOGUMA=30              görevler arası bekleme (sn) — telefon soğusun
#    GO_PARALEL=2           aynı anda derlenen/test edilen paket sayısı (GOFLAGS=-p=N)
#    GO_GUNCELLE=0          --kurulum'da Go varsa bile resmi son sürümü kur (1)
# =====================================================================
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1   # betik scripts/ altında; proje köküne geç

PLAN="MINIPRO_GOREVLER.md"; PROMPT_DIR="docs/minipro"; RAPOR_DIR="docs/minipro/raporlar"; LOG_DIR=".minipro_loglar"
MODEL="${MODEL:-}"; MAX_DENEME="${MAX_DENEME:-3}"; OTO_ONAY="${OTO_ONAY:-1}"; DOGRULA="${DOGRULA:-1}"
GIT_COMMIT="${GIT_COMMIT:-1}"; SURE_LIMIT="${SURE_LIMIT:-0}"; SOGUMA="${SOGUMA:-30}"
GO_PARALEL="${GO_PARALEL:-2}"; GO_GUNCELLE="${GO_GUNCELLE:-0}"

bilgi() { printf '\033[1;36m[MiniPro]\033[0m %s\n' "$*"; }
uyari() { printf '\033[1;33m[MiniPro]\033[0m %s\n' "$*"; }
hata()  { printf '\033[1;31m[MiniPro]\033[0m %s\n' "$*"; }

# Resmi Go kurulumu ve go install araçları PATH'te olsun
for p in /usr/local/go/bin "$HOME/go/bin"; do [ -d "$p" ] && case ":$PATH:" in *":$p:"*) ;; *) PATH="$p:$PATH";; esac; done
export PATH

proot_mu() {
  uname -r 2>/dev/null | grep -qi proot && return 0
  [ "$(awk '/^TracerPid:/{print $2}' /proc/self/status 2>/dev/null)" != "0" ]
}
sed_plan()      { sed -i.bak "$@" "$PLAN" && rm -f "$PLAN.bak"; }
siradaki()      { grep -m1 -E '^- \[ \] \*\*MINIPRO-[0-9]+\*\*' "$PLAN" | sed -E 's/.*MINIPRO-([0-9]+).*/\1/'; }
isaretli()      { grep -qE "^- \[[xX]\] \*\*MINIPRO-$1\*\*" "$PLAN"; }
isaret_kaldir() { sed_plan -E "s/^- \[[xX]\] \*\*MINIPRO-$1\*\*/- [ ] **MINIPRO-$1**/"; }
git_acik()      { [ "$GIT_COMMIT" = "1" ] && git rev-parse --is-inside-work-tree >/dev/null 2>&1; }
commit_at() {
  git_acik || return 1
  local kimlik=()
  [ -z "$(git config user.email)" ] && kimlik=(-c user.name="MiniPro" -c user.email="minipro@localhost")
  git add -A && git ${kimlik[@]+"${kimlik[@]}"} commit -qm "$1" && bilgi "Commit: $1"
}

# ---------- Kurulum ----------
kurulum() {
  command -v apt >/dev/null || { hata "apt bulunamadı; bu betik proot-distro Ubuntu içinde çalışmalı."; exit 1; }
  local SUDO=""; [ "$(id -u)" -ne 0 ] && SUDO="sudo"
  bilgi "apt paketleri kuruluyor..."
  $SUDO apt update && $SUDO apt install -y git curl ca-certificates build-essential make sqlite3 stockfish tar \
    || { hata "apt kurulumu başarısız."; exit 1; }

  if ! command -v go >/dev/null || [ "$GO_GUNCELLE" = "1" ]; then
    local arch V
    case "$(dpkg --print-architecture)" in
      arm64) arch=arm64 ;; amd64) arch=amd64 ;; armhf) arch=armv6l ;;
      *) hata "Bilinmeyen mimari: $(dpkg --print-architecture)"; exit 1 ;;
    esac
    V="$(curl -fsSL 'https://go.dev/VERSION?m=text' | head -1)"
    [ -n "$V" ] || { hata "Go sürümü öğrenilemedi (internet?)."; exit 1; }
    bilgi "Resmi Go kuruluyor: $V ($arch) → /usr/local/go"
    $SUDO rm -rf /usr/local/go
    curl -fSL "https://go.dev/dl/$V.linux-$arch.tar.gz" | $SUDO tar -C /usr/local -xz || { hata "Go indirilemedi."; exit 1; }
    export PATH="/usr/local/go/bin:$HOME/go/bin:$PATH"
  fi
  bilgi "Go: $(go version)"
  if [ -f go.mod ]; then bilgi "go.mod'un istediği: $(grep -m1 -E '^go [0-9]' go.mod || echo '?')  (daha yeniyse: GO_GUNCELLE=1 ile tekrar çalıştır)"; fi

  bilgi "Go araçları kuruluyor (proot'ta birkaç dakika sürebilir)..."
  export GOFLAGS="-p=1"
  go install golang.org/x/vuln/cmd/govulncheck@latest      || uyari "govulncheck kurulamadı"
  go install honnef.co/go/tools/cmd/staticcheck@latest     || uyari "staticcheck kurulamadı"
  go install golang.org/x/perf/cmd/benchstat@latest        || uyari "benchstat kurulamadı"
  go install github.com/securego/gosec/v2/cmd/gosec@latest || uyari "gosec kurulamadı"
  grep -q '/usr/local/go/bin' "$HOME/.bashrc" 2>/dev/null || echo 'export PATH="/usr/local/go/bin:$HOME/go/bin:$PATH"' >> "$HOME/.bashrc"
  bilgi "Bitti. 'source ~/.bashrc' çalıştır. İsteğe bağlı: apt install -y postgresql && service postgresql start"
  exit 0
}

[ "${1:-}" = "--kurulum" ] && kurulum
[ -f "$PLAN" ] || { hata "$PLAN bulunamadı. Betik go-satranc/scripts/ içinde, MD dosyası go-satranc/ kökünde olmalı."; exit 1; }
[ -f go.mod ] || { hata "go.mod bulunamadı; proje kökü yanlış: $PWD"; exit 1; }

TEK=""
case "${1:-}" in
  --sifirla) sed_plan -E 's/^- \[[xX]\] (\*\*MINIPRO-[0-9]+\*\*)/- [ ] \1/'; bilgi "Tüm işaretler kaldırıldı."; exit 0 ;;
  --tek)     TEK="${2:?--tek için görev numarası ver (1-10)}"; isaret_kaldir "$TEK" ;;
  "")        ;;
  *)         hata "Bilinmeyen argüman: $1"; exit 1 ;;
esac

# ---------- Ön kontroller ----------
command -v opencode >/dev/null 2>&1 || { hata "opencode bulunamadı (Ubuntu içinde PATH'te olmalı)."; exit 1; }
command -v go >/dev/null 2>&1 || { hata "go bulunamadı. Önce: bash scripts/minipro_calistir.sh --kurulum"; exit 1; }
proot_mu || uyari "proot algılanmadı; yine de devam ediliyor."

# ---------- Projeye özel hazırlık (go-satranc) ----------
proje_hazirla() {
  # SD kart / proot: dosya sahibi farklı göründüğü için git "dubious ownership" hatası verir
  if [ -d .git ] && git status 2>&1 | grep -qi 'dubious ownership'; then
    git config --global --add safe.directory "$PWD" && bilgi "git safe.directory eklendi: $PWD"
  fi
  case "$PWD" in
    /storage/*|/sdcard*|/mnt/*)
      git config core.fileMode false 2>/dev/null
      git config core.symlinks false 2>/dev/null
      uyari "Proje SD kartta ($PWD). Çalışır ama proot + SD kart YAVAŞTIR."
      uyari "Hız için öneri: cp -r \"$PWD\" ~/ && cd ~/$(basename "$PWD")"
      ;;
  esac
  # Derlenmiş ikili dosya ve geçici çıktılar commit'lenmesin
  local bin_adi; bin_adi="$(awk '/^module /{print $2; exit}' go.mod)"; bin_adi="${bin_adi##*/}"
  touch .gitignore
  [ -s .gitignore ] && [ -n "$(tail -c1 .gitignore)" ] && echo >> .gitignore
  local e
  for e in "/${bin_adi:-go-satranc}" "/.minipro_loglar/" "*.test" "*.prof" "*.pprof" "cover.out" "coverage.out"; do
    grep -qxF "$e" .gitignore || { printf '%s\n' "$e" >> .gitignore; bilgi ".gitignore'a eklendi: $e"; }
  done
  if [ -n "$bin_adi" ] && git ls-files --error-unmatch "$bin_adi" >/dev/null 2>&1; then
    git rm --cached -q "$bin_adi" && uyari "'$bin_adi' ikili dosyası git takibinden çıkarıldı (diskte duruyor)."
  fi
  [ -f errors.md ] && bilgi "errors.md bulundu; ajan her oturumda okuyacak."
}
proje_hazirla
mkdir -p "$RAPOR_DIR" "$LOG_DIR"
ulimit -n 4096 2>/dev/null || true
uyari "Hatırlatma: Termux'ta 'termux-wake-lock' çalıştırdın mı? (Yoksa ekran kapanınca Android işlemi öldürebilir.)"

export GOFLAGS="${GOFLAGS:+$GOFLAGS }-p=$GO_PARALEL"
export MINIPRO_ORTAM="proot-ubuntu"

# Yarış dedektörü: derle VE çalıştır (Android çekirdeğinde TSAN "unsupported VMA range" verebilir)
race_destek() {
  local d r; d="$(mktemp -d)"
  cat > "$d/main.go" <<'GO'
package main
import "sync"
func main() { var wg sync.WaitGroup; var mu sync.Mutex; n := 0
  for i := 0; i < 4; i++ { wg.Add(1); go func() { defer wg.Done(); mu.Lock(); n++; mu.Unlock() }() }
  wg.Wait(); _ = n }
GO
  ( cd "$d" && GOFLAGS= go mod init mprace >/dev/null 2>&1 && GOFLAGS= CGO_ENABLED=1 go build -race -o x . >/dev/null 2>&1 \
    && timeout 60 ./x >/dev/null 2>&1 ); r=$?
  rm -rf "$d"; return $r
}
bilgi "Yarış dedektörü test ediliyor..."
if race_destek; then export MINIPRO_RACE=1; bilgi "Yarış dedektörü: ÇALIŞIYOR (-race kullanılacak)."
else export MINIPRO_RACE=0; uyari "Yarış dedektörü: ÇALIŞMIYOR (gcc eksik ya da çekirdek desteklemiyor). Race doğrulaması CI'a devredilecek."; fi

RUN_ARGS=(run)
[ -n "$MODEL" ] && RUN_ARGS+=(--model "$MODEL")
if [ "$OTO_ONAY" = "1" ]; then
  if opencode run --help 2>&1 | grep -q -- '--auto'; then RUN_ARGS+=(--auto)
  else uyari "Bu OpenCode sürümünde --auto yok; izinleri opencode.json içinden 'allow' yap."; fi
fi
ZAMAN=()
if [ "$SURE_LIMIT" -gt 0 ] 2>/dev/null; then ZAMAN=(timeout "$SURE_LIMIT"); fi

mesaj() {
  local n="$1" d="$2" ek=""
  if [ "$d" -gt 1 ]; then
    ek=" DİKKAT: Bu $d. deneme. Önceki deneme yarım kaldı ya da betiğin doğrulamasından geçemedi. Önce 'git status' ve 'git diff' çalıştır, varsa $RAPOR_DIR/minipro_${n}_rapor.md dosyasını ve $LOG_DIR/ içindeki MINIPRO-$n son logunun sonunu incele; baştan başlama, kaldığın yerden devam et ve hatayı düzelt."
  fi
  printf '%s' "Otomatik MiniPro döngüsündesin. Bu YENİ bir oturum; önceki konuşmalardan hiçbir bağlamın yok. Proje: go-satranc (bağımlılıksız Go satranç platformu). Ortam: Android telefon → Termux → proot-distro Ubuntu (MINIPRO_ORTAM=$MINIPRO_ORTAM, MINIPRO_RACE=$MINIPRO_RACE, GOFLAGS=$GOFLAGS). Görevin: MINIPRO-$n (toplam 10 görevden biri). Adımlar: (1) $PLAN dosyasını oku; 'Ajan çalışma protokolü', 'Ortam: proot Ubuntu (Termux)' ve 'Genel kurallar' bölümlerine harfiyen uy ve MINIPRO-$n maddesini incele. (2) $PROMPT_DIR/minipro_$n.txt dosyasını baştan sona oku ve içindeki TÜM talimatları eksiksiz uygula. (3) Önceki görevlerin bağlamı için $RAPOR_DIR/ altındaki mevcut raporları ve kökteki errors.md dosyasını oku. (4) Raporunu $RAPOR_DIR/minipro_${n}_rapor.md dosyasına şablona uygun yaz. (5) Doğrulama komutlarının hepsi geçtikten sonra, EN SON adım olarak $PLAN içinde yalnızca '**MINIPRO-$n**' satırındaki '- [ ]' kutusunu '- [x]' yap ve altındaki 'Not:' satırına tek cümlelik özet ekle. Kullanıcıya soru sorma, onay bekleme; belirsizlikte makul varsayım yap ve raporda belirt. Görev tamamen bitmeden durma.$ek"
}

dogrula() {
  [ "$DOGRULA" = "1" ] || return 0
  bilgi "Betik doğrulaması: go build → go vet → go test -short"
  go build ./... && go vet ./... && go test -short -count=1 ./...
}

gorev_calistir() {
  local n="$1" d log
  [ -f "$PROMPT_DIR/minipro_$n.txt" ] || { hata "$PROMPT_DIR/minipro_$n.txt yok."; return 1; }
  for d in $(seq 1 "$MAX_DENEME"); do
    log="$LOG_DIR/minipro_${n}_d${d}_$(date +%Y%m%d_%H%M%S).log"
    bilgi "▶ MINIPRO-$n | deneme $d/$MAX_DENEME | yeni oturum açılıyor (log: $log)"
    ${ZAMAN[@]+"${ZAMAN[@]}"} opencode "${RUN_ARGS[@]}" "$(mesaj "$n" "$d")" 2>&1 | tee "$log"
    if ! isaretli "$n"; then uyari "MINIPRO-$n işaretlenmedi (yarım kaldı veya süre doldu)."; sleep "$SOGUMA"; continue; fi
    dogrula 2>&1 | tee -a "$log"
    if [ "${PIPESTATUS[0]}" -ne 0 ]; then
      uyari "Doğrulama başarısız; MINIPRO-$n işareti geri alındı, tekrar denenecek."
      isaret_kaldir "$n"; sleep "$SOGUMA"; continue
    fi
    return 0
  done
  return 1
}

# ---------- Ana döngü ----------
if git_acik && [ -n "$(git status --porcelain)" ]; then commit_at "MiniPro: başlangıç kontrol noktası" || true; fi
BASLA=$(date +%s)

if [ -n "$TEK" ]; then
  if gorev_calistir "$TEK"; then commit_at "MiniPro $TEK tamamlandı" || true; bilgi "✅ MINIPRO-$TEK tamam."; exit 0; fi
  hata "❌ MINIPRO-$TEK tamamlanamadı."; exit 1
fi

while :; do
  N="$(siradaki || true)"
  if [ -z "$N" ]; then
    bilgi "🎉 Tüm MiniPro görevleri tamamlandı ($(( ($(date +%s) - BASLA) / 60 )) dk). Raporlar: $RAPOR_DIR/"
    break
  fi
  if gorev_calistir "$N"; then
    commit_at "MiniPro $N: hata ayıklama ve testler tamamlandı" || true
    bilgi "✅ MINIPRO-$N bitti. ${SOGUMA} sn soğuma, sonra yeni oturum..."
    sleep "$SOGUMA"
  else
    hata "❌ MINIPRO-$N, $MAX_DENEME denemede tamamlanamadı. Döngü durdu. Loglar: $LOG_DIR/"
    hata "   Sorunu düzeltip betiği tekrar çalıştır; kaldığı yerden devam eder."
    exit 1
  fi
done
