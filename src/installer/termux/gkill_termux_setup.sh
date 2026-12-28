#!/usr/bin/env bash
# gkill を Termux（Android）に入れて起動するセットアップスクリプト。
#
# インストールも更新も、Termux で次の同じ1行を実行する（入っていなければ入れ、入っていれば新しいバージョンへ入れ替える）:
#
#   curl -fsSL https://raw.githubusercontent.com/mt3hr/gkill/main/src/installer/termux/gkill_termux_setup.sh | bash
#
# 更新のときは前回の --home と自動起動の設定を引き継ぐ。最新が入っていれば取得せず、起動するだけ。
# オプションは `| bash -s -- --no-boot` の形で渡す:
#   --no-boot / --boot  Termux:Boot での自動起動を外す / 付ける（デフォルトは付ける。一度決めると次の更新でも引き継ぐ）
#   --home <dir>        データの保存先（デフォルト /storage/emulated/0/gkill。APK 版と同じ場所。次の更新でも引き継ぐ）
#   --version <バージョン>      入れるバージョンを固定する（デフォルトは最新リリース。環境変数 GKILL_VERSION でも可。古いバージョンへは戻せない）
#   --force             入っているバージョンが同じでも入れ直す
#   --no-start          入れるだけで起動しない
#   --no-open           起動してもブラウザを開かない
#
# やること: 最新リリースの android_<アーキ>_gkill_server_<バージョン>.zip と SHA256SUMS_<バージョン>.txt を取得してハッシュを確かめる
# → 共有ストレージの許可 → 新しい gkill_server が動くことを確かめる → 動いている gkill を止めて入れ替え
# → gkill-start / gkill-stop を置く → Termux:Boot の起動スクリプトを置く → 起動してブラウザで開く。
# 起動（gkill-start）は毎回 migrate を通すので、バージョンを上げたあとのデータの移行も自動（移行の前にバックアップを取る）。
#
# 配布名は src/tools/package_release.mjs の binaryZipPlan が基準（src/tools/__tests__/termux_setup.test.mjs が突き合わせる）。
# 全体を main() に入れて最後の行で呼ぶ: `curl | bash` では bash が標準入力からスクリプトを読むので、
# 途中のコマンドが標準入力を読むとスクリプトの続きまで読み取ってしまう。main() に入れておけば main を呼ぶ時点で読み終わっている。
#
# GKILL_TERMUX_ARCH（android_arm64 / android_arm）は CPU の判定を上書きする（x86_64 のエミュレータで確かめるとき）。
# GKILL_TERMUX_TEST_ROOT はテスト専用（Termux 以外で実行するとき、$PREFIX・$HOME・共有ストレージをその下へ差し替え、
# Android 用の gkill_server を実行する手順を飛ばす）。

set -euo pipefail

GKILL_REPO="mt3hr/gkill"
GKILL_SETUP_URL="https://raw.githubusercontent.com/mt3hr/gkill/main/src/installer/termux/gkill_termux_setup.sh"
GKILL_DEFAULT_URL="http://localhost:9999"

say() {
  # 日本語と英語を1行ずつ出す
  printf '%s\n' "$1"
  if [ -n "${2:-}" ]; then printf '  %s\n' "$2"; fi
}

die() {
  printf '\n[gkill] ' >&2
  say "$1" "${2:-}" >&2
  exit 1
}

have() { command -v "$1" >/dev/null 2>&1; }

parse_args() {
  OPT_BOOT=""
  OPT_HOME=""
  OPT_VERSION="${GKILL_VERSION:-}"
  OPT_FORCE=0
  OPT_START=1
  OPT_OPEN=1
  while [ $# -gt 0 ]; do
    case "$1" in
      --no-boot) OPT_BOOT=0 ;;
      --boot) OPT_BOOT=1 ;;
      --home)
        [ $# -ge 2 ] || die "--home にはディレクトリを指定してください" "--home needs a directory"
        OPT_HOME="$2"; shift ;;
      --version)
        [ $# -ge 2 ] || die "--version にはバージョンを指定してください（例 1.1.14）" "--version needs a version (e.g. 1.1.14)"
        OPT_VERSION="$2"; shift ;;
      --force) OPT_FORCE=1 ;;
      --no-start) OPT_START=0 ;;
      --no-open) OPT_OPEN=0 ;;
      -h|--help)
        say "使い方は $GKILL_SETUP_URL の先頭のコメントを見てください" "See the comment at the top of $GKILL_SETUP_URL"
        exit 0 ;;
      *) die "未対応のオプションです: $1" "Unknown option: $1" ;;
    esac
    shift
  done
  OPT_VERSION="${OPT_VERSION#v}"
}

setup_environment() {
  if [ -n "${GKILL_TERMUX_TEST_ROOT:-}" ]; then
    TEST_MODE=1
    PREFIX="$GKILL_TERMUX_TEST_ROOT/usr"
    HOME="$GKILL_TERMUX_TEST_ROOT/home"
    SHARED_DIR="$GKILL_TERMUX_TEST_ROOT/shared"
    # テストを実行する PC の 9999 で動いている gkill（本番のことがある）へ問い合わせない
    GKILL_DEFAULT_URL="http://127.0.0.1:1"
    mkdir -p "$PREFIX/bin" "$PREFIX/tmp" "$HOME" "$SHARED_DIR"
  else
    TEST_MODE=0
    case "${PREFIX:-}" in
      *com.termux*) ;;
      *) die "Termux の中で実行してください（Termux は F-Droid 版を推奨）" "Run this inside Termux (the F-Droid build is recommended)" ;;
    esac
    SHARED_DIR="/storage/emulated/0"
  fi
  INSTALL_DIR="$PREFIX/opt/gkill"
  STATE_DIR="$PREFIX/var/lib/gkill"
  BIN_DIR="$PREFIX/bin"
  BOOT_SCRIPT="$HOME/.termux/boot/gkill"
  SETTINGS_FILE="$STATE_DIR/settings"
  VERSION_FILE="$STATE_DIR/version"
}

# 前回の --home と自動起動の設定を引き継ぐ（オプションで指定されたものが優先）
load_settings() {
  local saved_home="" saved_boot=""
  if [ -f "$SETTINGS_FILE" ]; then
    saved_home="$(sed -n 's/^home=//p' "$SETTINGS_FILE" | head -n 1)"
    saved_boot="$(sed -n 's/^boot=//p' "$SETTINGS_FILE" | head -n 1)"
  fi
  GKILL_HOME_DIR="${OPT_HOME:-${saved_home:-$SHARED_DIR/gkill}}"
  BOOT="${OPT_BOOT:-${saved_boot:-1}}"
  INSTALLED_VERSION="$(cat "$VERSION_FILE" 2>/dev/null || true)"
  if [ -n "$saved_home" ] && [ "$saved_home" != "$GKILL_HOME_DIR" ]; then
    say "データの保存先を変えます: $saved_home → $GKILL_HOME_DIR（前の場所のデータは動かしません）" \
        "Changing the data folder: $saved_home -> $GKILL_HOME_DIR (existing data is not moved)"
  fi
}

save_settings() {
  mkdir -p "$STATE_DIR"
  printf 'home=%s\nboot=%s\n' "$GKILL_HOME_DIR" "$BOOT" > "$SETTINGS_FILE"
  printf '%s\n' "$VERSION" > "$VERSION_FILE"
}

install_packages() {
  local missing=()
  have unzip || missing+=(unzip)
  have sha256sum || missing+=(coreutils)
  [ ${#missing[@]} -eq 0 ] && return 0
  if [ "$TEST_MODE" = 1 ] || ! have pkg; then
    die "次のコマンドが必要です: ${missing[*]}" "Required commands are missing: ${missing[*]}"
  fi
  say "必要なパッケージをインストールします: ${missing[*]}" "Installing packages: ${missing[*]}"
  pkg install -y "${missing[@]}" </dev/null
}

detect_arch() {
  # GKILL_TERMUX_ARCH は CPU の判定を上書きする（ARM の翻訳を持つ x86_64 のエミュレータで確かめるとき）
  case "${GKILL_TERMUX_ARCH:-}" in
    '') ;;
    android_arm64|android_arm) ARCH="$GKILL_TERMUX_ARCH"; return 0 ;;
    *) die "GKILL_TERMUX_ARCH は android_arm64 か android_arm です: $GKILL_TERMUX_ARCH" "GKILL_TERMUX_ARCH must be android_arm64 or android_arm: $GKILL_TERMUX_ARCH" ;;
  esac
  local machine
  machine="$(uname -m)"
  case "$machine" in
    aarch64|arm64) ARCH="android_arm64" ;;
    armv7l|armv8l|arm) ARCH="android_arm" ;;
    *)
      if [ "$TEST_MODE" = 1 ]; then
        ARCH="android_arm64"
      else
        die "この CPU（$machine）向けの gkill は配布していません（arm64 / arm のみ）" "No gkill build for this CPU ($machine); only arm64 and arm are released"
      fi ;;
  esac
}

resolve_version() {
  if [ -n "$OPT_VERSION" ]; then
    VERSION="$OPT_VERSION"
    return 0
  fi
  local url
  url="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$GKILL_REPO/releases/latest")" \
    || die "最新リリースを調べられませんでした（ネットワークを確かめてください）" "Could not look up the latest release (check the network)"
  VERSION="${url##*/tag/v}"
  case "$VERSION" in
    ''|*/*) die "最新リリースのバージョンを読み取れませんでした: $url" "Could not read the latest version from: $url" ;;
  esac
}

# 入っているバージョンと同じなら取得しない（--force で入れ直す）
already_installed() {
  [ "$OPT_FORCE" = 0 ] && [ "$INSTALLED_VERSION" = "$VERSION" ] && [ -x "$INSTALL_DIR/gkill_server" ]
}

# 古いバージョンへは戻さない: 新しいバージョンで移行したデータは古いバージョンでは開けず、起動を拒否される（README「更新するとき」）
refuse_downgrade() {
  [ "$OPT_FORCE" = 0 ] || return 0
  [ -n "$INSTALLED_VERSION" ] && [ "$INSTALLED_VERSION" != "$VERSION" ] || return 0
  local newest
  newest="$(printf '%s\n%s\n' "$VERSION" "$INSTALLED_VERSION" | sort -V | tail -n 1)"
  if [ "$newest" = "$INSTALLED_VERSION" ]; then
    die "インストール済みの ${INSTALLED_VERSION} より古い ${VERSION} は入れません（移行したデータを古いバージョンでは開けません。承知の上なら --force）" \
        "Refusing to install ${VERSION}, which is older than the installed ${INSTALLED_VERSION} (migrated data cannot be opened by older versions; use --force if you are sure)"
  fi
}

download_and_verify() {
  WORK_DIR="$(mktemp -d "${TMPDIR:-$PREFIX/tmp}/gkill_setup.XXXXXX")"
  trap 'rm -rf "$WORK_DIR"' EXIT
  ZIP_NAME="${ARCH}_gkill_server_${VERSION}.zip"
  SUMS_NAME="SHA256SUMS_${VERSION}.txt"
  local base="https://github.com/$GKILL_REPO/releases/download/v${VERSION}"
  say "gkill ${VERSION}（${ARCH}）を取得しています…" "Downloading gkill ${VERSION} (${ARCH})..."
  # curl | bash では curl が端末の幅を取れず、プログレスバーが折り返して何十行も表示される。幅を端末から聞いて渡す
  local cols progress=(-s)
  cols="$(stty size </dev/tty 2>/dev/null | awk '{ print $2 }' || true)"
  case "$cols" in
    ''|*[!0-9]*|0) ;;
    *) progress=(--progress-bar) ;;
  esac
  COLUMNS="${cols:-80}" curl -fSL "${progress[@]}" -o "$WORK_DIR/$ZIP_NAME" "$base/$ZIP_NAME" \
    || die "$ZIP_NAME を取得できませんでした（入っている gkill はそのままです）" "Could not download $ZIP_NAME (the installed gkill is unchanged)"
  curl -fsSL -o "$WORK_DIR/$SUMS_NAME" "$base/$SUMS_NAME" \
    || die "$SUMS_NAME を取得できませんでした（入っている gkill はそのままです）" "Could not download $SUMS_NAME (the installed gkill is unchanged)"

  local expected actual
  expected="$(awk -v n="$ZIP_NAME" '$2 == n || $2 == "*" n { print $1; exit }' "$WORK_DIR/$SUMS_NAME")"
  [ -n "$expected" ] || die "$SUMS_NAME に $ZIP_NAME の行がありません" "$ZIP_NAME is not listed in $SUMS_NAME"
  actual="$(sha256sum "$WORK_DIR/$ZIP_NAME" | awk '{ print $1 }')"
  [ "$expected" = "$actual" ] \
    || die "ダウンロードしたファイルのハッシュが一致しません。中止します（入っている gkill はそのままです）" \
           "Checksum mismatch for the downloaded file; aborting (the installed gkill is unchanged)"
  say "ハッシュが一致しました" "Checksum verified"

  unzip -o -q "$WORK_DIR/$ZIP_NAME" -d "$WORK_DIR/extract" </dev/null
  [ -f "$WORK_DIR/extract/gkill_server" ] || die "zip に gkill_server が入っていません" "gkill_server is not in the zip"
  chmod 755 "$WORK_DIR/extract/gkill_server"
}

prepare_home() {
  case "$GKILL_HOME_DIR" in
    /*) ;;
    *) die "--home は絶対パスで指定してください: $GKILL_HOME_DIR" "--home must be an absolute path: $GKILL_HOME_DIR" ;;
  esac
  if mkdir -p "$GKILL_HOME_DIR" 2>/dev/null && [ -w "$GKILL_HOME_DIR" ]; then
    return 0
  fi
  case "$GKILL_HOME_DIR" in
    /storage/*|/sdcard/*) ;;
    *) die "$GKILL_HOME_DIR に書き込めません" "Cannot write to $GKILL_HOME_DIR" ;;
  esac
  [ "$TEST_MODE" = 1 ] && die "$GKILL_HOME_DIR に書き込めません" "Cannot write to $GKILL_HOME_DIR"
  say "" ""
  say "記録を共有ストレージに置くため、ストレージへのアクセスを許可してください（画面に確認が出ます）" \
      "gkill keeps its data in shared storage. Please allow storage access when Android asks."
  if [ -r /dev/tty ]; then
    termux-setup-storage </dev/tty || true
  else
    termux-setup-storage </dev/null || true
  fi
  local _
  for _ in $(seq 1 60); do
    if mkdir -p "$GKILL_HOME_DIR" 2>/dev/null && [ -w "$GKILL_HOME_DIR" ]; then
      return 0
    fi
    sleep 1
  done
  die "ストレージへのアクセスが許可されませんでした。許可してから、もう一度実行してください" \
      "Storage access was not granted. Allow it and run this again."
}

# 新しい gkill_server がこの端末で動くことを、差し替える前に確かめる（動かなければ今のものを残して止める）
check_new_binary() {
  [ "$TEST_MODE" = 1 ] && return 0
  "$WORK_DIR/extract/gkill_server" --gkill_home_dir "$GKILL_HOME_DIR" --log none version >/dev/null </dev/null \
    || die "新しい gkill_server を実行できませんでした（入っている gkill はそのままです。Termux は F-Droid 版を使ってください）" \
           "Could not run the new gkill_server (the installed gkill is unchanged; please use the F-Droid build of Termux)"
}

# 下の2本（gkill-start / gkill-stop）の先頭に埋め込む定数
launcher_header() {
  printf '#!%s\n' "$PREFIX/bin/bash"
  printf '# gkill_termux_setup.sh が書き出したファイル。手動で直さず、セットアップの1行をもう一度実行すること。\n'
  printf 'set -u\n'
  printf 'GKILL_BIN=%q\n' "$INSTALL_DIR/gkill_server"
  printf 'GKILL_HOME_DIR=%q\n' "$GKILL_HOME_DIR"
  printf 'GKILL_STATE_DIR=%q\n' "$STATE_DIR"
  printf 'GKILL_DEFAULT_URL=%q\n' "$GKILL_DEFAULT_URL"
  printf 'GKILL_REPO=%q\n' "$GKILL_REPO"
  printf 'GKILL_SETUP_URL=%q\n' "$GKILL_SETUP_URL"
}

write_launchers() {
  mkdir -p "$BIN_DIR" "$STATE_DIR"

  { launcher_header; cat <<'EOF'
# gkill_termux_setup.sh が入れた gkill_server を止める。
PID_FILE="$GKILL_STATE_DIR/gkill.pid"
if [ -f "$PID_FILE" ]; then
  pid="$(cat "$PID_FILE")"
  # PID が別のプロセスに使い回されていたら触らない
  if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null && tr '\0' ' ' < "/proc/$pid/cmdline" 2>/dev/null | grep -qF "$GKILL_BIN"; then
    kill -TERM "$pid" 2>/dev/null || true
    for _ in $(seq 1 30); do
      kill -0 "$pid" 2>/dev/null || break
      sleep 1
    done
    if kill -0 "$pid" 2>/dev/null; then
      kill -KILL "$pid" 2>/dev/null || true
    fi
    echo "gkill を止めました / gkill stopped"
  fi
  rm -f "$PID_FILE"
fi
command -v termux-wake-unlock >/dev/null 2>&1 && termux-wake-unlock || true
EOF
  } > "$BIN_DIR/gkill-stop.tmp"


  { launcher_header; cat <<'EOF'
# gkill_termux_setup.sh が入れた gkill_server を起動し、ブラウザで開く。
#   gkill-start            起動してブラウザで開く
#   gkill-start --no-open  起動だけ（Termux:Boot から呼ぶとき。新しいバージョンの確認もしない）
OPEN=1
[ "${1:-}" = "--no-open" ] && OPEN=0
PID_FILE="$GKILL_STATE_DIR/gkill.pid"
URL_FILE="$GKILL_STATE_DIR/url"
LOG_DIR="$GKILL_HOME_DIR/logs"
CONSOLE_LOG="$LOG_DIR/gkill_server_console.log"
URL_PREFIX="Access your record space at : "

open_url() {
  if [ "$OPEN" = 1 ] && command -v termux-open-url >/dev/null 2>&1; then
    termux-open-url "$1" || true
  fi
  echo "gkill: $1"
}

responds() { curl -fsk -o /dev/null --max-time 3 "$1" 2>/dev/null; }

# 新しいバージョンが出ていれば通知するだけ（入れ替えはセットアップの1行。通信できなければエラーを出さずに飛ばす）
notify_update() {
  [ "$OPEN" = 1 ] || return 0
  local installed latest
  installed="$(cat "$GKILL_STATE_DIR/version" 2>/dev/null || true)"
  latest="$(curl -fsSLI -o /dev/null --max-time 5 -w '%{url_effective}' "https://github.com/$GKILL_REPO/releases/latest" 2>/dev/null || true)"
  latest="${latest##*/tag/v}"
  case "$latest" in ''|*/*) return 0 ;; esac
  if [ -n "$installed" ] && [ "$latest" != "$installed" ]; then
    echo "新しいバージョン $latest があります（いまは $installed）。次の1行で更新できます"
    echo "  gkill $latest is available (installed: $installed). Update with:"
    echo "  curl -fsSL $GKILL_SETUP_URL | bash"
  fi
}

command -v termux-wake-lock >/dev/null 2>&1 && termux-wake-lock || true

# 電源を入れた直後は共有ストレージのマウントが遅れることがある
for _ in $(seq 1 60); do
  [ -d "$GKILL_HOME_DIR" ] && [ -w "$GKILL_HOME_DIR" ] && break
  sleep 1
done
if [ ! -w "$GKILL_HOME_DIR" ]; then
  echo "データの保存先に書き込めません / cannot write to: $GKILL_HOME_DIR" >&2
  exit 1
fi

# もう動いていれば（APK 版のサーバでも同じデータなので）開くだけ
last_url="$(cat "$URL_FILE" 2>/dev/null || true)"
for url in $last_url "$GKILL_DEFAULT_URL"; do
  if responds "$url"; then
    echo "gkill はもう動いています / gkill is already running"
    open_url "$url"
    notify_update
    exit 0
  fi
done

# このスクリプトが起動したサーバがまだ応答していない（電源を入れた直後に Termux:Boot が起動した直後など）なら、
# 二重に移行・起動せず、応答を待って開く
running_pid="$(cat "$PID_FILE" 2>/dev/null || true)"
if [ -n "$running_pid" ] && kill -0 "$running_pid" 2>/dev/null \
  && tr '\0' ' ' < "/proc/$running_pid/cmdline" 2>/dev/null | grep -qF "$GKILL_BIN"; then
  echo "gkill は起動中です。応答を待ちます / gkill is starting; waiting for it..."
  for _ in $(seq 1 120); do
    for url in $(cat "$URL_FILE" 2>/dev/null || true) "$GKILL_DEFAULT_URL"; do
      if responds "$url"; then
        open_url "$url"
        notify_update
        exit 0
      fi
    done
    kill -0 "$running_pid" 2>/dev/null || break
    sleep 1
  done
  if kill -0 "$running_pid" 2>/dev/null; then
    echo "gkill が応答しません。gkill-stop のあと gkill-start してください。ログ: / gkill does not respond; run gkill-stop then gkill-start. Log: $CONSOLE_LOG" >&2
    exit 1
  fi
  rm -f "$PID_FILE"
fi

# 新しいバージョンはデータの形を合わせてから（移行してから）でないと起動しない。
# 移行の前に設定のデータを <データの保存先>/backups へコピーする。やることが無ければ何もしない
if ! "$GKILL_BIN" --gkill_home_dir "$GKILL_HOME_DIR" migrate </dev/null; then
  echo "データの移行に失敗しました（上の表示を見てください） / data migration failed (see above)" >&2
  exit 1
fi

mkdir -p "$LOG_DIR" "$GKILL_STATE_DIR"
touch "$CONSOLE_LOG"
offset="$(wc -c < "$CONSOLE_LOG")"
# --gkill_home_dir は展開済みの絶対パスで渡す（端末のタイムゾーンをサーバが libc にも教えるときの条件。ADR-0220）
nohup "$GKILL_BIN" --gkill_home_dir "$GKILL_HOME_DIR" </dev/null >> "$CONSOLE_LOG" 2>&1 &
pid=$!
echo "$pid" > "$PID_FILE"
echo "gkill を起動しています（初回は少し時間がかかります） / starting gkill (the first start takes a while)..."

url=""
for _ in $(seq 1 120); do
  if ! kill -0 "$pid" 2>/dev/null; then
    echo "gkill が起動直後に終了しました。ログの末尾: / gkill exited right after starting. Log tail:" >&2
    tail -n 30 "$CONSOLE_LOG" >&2
    rm -f "$PID_FILE"
    exit 1
  fi
  line="$(tail -c +"$((offset + 1))" "$CONSOLE_LOG" | grep -m1 -F "$URL_PREFIX" || true)"
  if [ -n "$line" ]; then
    url="${line#*"$URL_PREFIX"}"
    url="$(printf '%s' "$url" | tr -d '\r' | awk '{ print $1 }')"
    break
  fi
  sleep 1
done
if [ -z "$url" ]; then
  echo "時間内に起動しませんでした。ログ: / gkill did not come up in time. Log: $CONSOLE_LOG" >&2
  exit 1
fi
echo "$url" > "$URL_FILE"
open_url "$url"
notify_update
EOF
  } > "$BIN_DIR/gkill-start.tmp"

  local name
  for name in gkill-start gkill-stop; do
    chmod 755 "$BIN_DIR/$name.tmp"
    mv -f "$BIN_DIR/$name.tmp" "$BIN_DIR/$name"
  done
}

stop_running() {
  if [ -f "$BIN_DIR/gkill-stop" ]; then
    bash "$BIN_DIR/gkill-stop" </dev/null || true
  fi
}

install_binary() {
  mkdir -p "$INSTALL_DIR"
  cp -f "$WORK_DIR/extract/gkill_server" "$INSTALL_DIR/gkill_server.new"
  chmod 755 "$INSTALL_DIR/gkill_server.new"
  mv -f "$INSTALL_DIR/gkill_server.new" "$INSTALL_DIR/gkill_server"
  ln -sf "$INSTALL_DIR/gkill_server" "$BIN_DIR/gkill_server"
  if [ -n "$INSTALLED_VERSION" ] && [ "$INSTALLED_VERSION" != "$VERSION" ]; then
    say "gkill を更新しました: ${INSTALLED_VERSION} → ${VERSION}（データの移行は次の起動で自動で行います）" \
        "Updated gkill: ${INSTALLED_VERSION} -> ${VERSION} (data is migrated automatically on the next start)"
  else
    say "gkill ${VERSION} をインストールしました: $INSTALL_DIR/gkill_server" "Installed gkill ${VERSION}: $INSTALL_DIR/gkill_server"
  fi
}

write_boot_script() {
  if [ "$BOOT" = 0 ]; then
    rm -f "$BOOT_SCRIPT"
    return 0
  fi
  mkdir -p "$(dirname "$BOOT_SCRIPT")"
  {
    printf '#!%s\n' "$PREFIX/bin/sh"
    printf '# gkill_termux_setup.sh が書き出した Termux:Boot の起動スクリプト（セットアップの1行に --no-boot を付けて実行すると削除される）\n'
    printf 'termux-wake-lock\n'
    printf 'exec %q --no-open\n' "$BIN_DIR/gkill-start"
  } > "$BOOT_SCRIPT.tmp"
  chmod 755 "$BOOT_SCRIPT.tmp"
  mv -f "$BOOT_SCRIPT.tmp" "$BOOT_SCRIPT"
}

# 後から追加できるもの（動画のサムネイルと変換に使う ffmpeg・写真のサムネイルを速く作る vips・意味検索のモデル）の案内。もう入っているものと、
# インストールしたバージョンの install_tools が対応していないものは出さない（このスクリプトは main から配られるので、
# 最新リリースの gkill_server がまだ持たないことがある）。
# データの保存先が gkill_server のデフォルトと違うので --gkill_home_dir を付ける
print_tools_hint() {
  local tools="tool=ffmpeg installed=0
tool=vips installed=0
tool=semantic installed=0
tool=semantic_image installed=0"
  if [ "$TEST_MODE" = 0 ]; then
    tools="$("$INSTALL_DIR/gkill_server" --gkill_home_dir "$GKILL_HOME_DIR" install_tools --list 2>/dev/null </dev/null)" || return 0
  fi
  case "$tools" in
    *"tool=ffmpeg installed=0"*)
      say "・動画のサムネイルを出すには、次の1行で ffmpeg をインストールしてください" "To show video thumbnails, install ffmpeg with:"
      say "  gkill_server --gkill_home_dir \"$GKILL_HOME_DIR\" install_tools ffmpeg" "" ;;
  esac
  case "$tools" in
    *"tool=vips installed=0"*)
      say "・大きい写真のサムネイルを速く作るには、次の1行で vips をインストールしてください（無くてもサムネイルは作れます）" \
          "To create thumbnails of large photos faster, install vips with (thumbnails also work without it):"
      say "  gkill_server --gkill_home_dir \"$GKILL_HOME_DIR\" install_tools vips" "" ;;
  esac
  case "$tools" in
    *"tool=semantic installed=0"*)
      say "・言葉が一致しなくても意味の近い記録を探すには、次の1行でモデル（約 280 MB。日本語向け）をインストールしてください" \
          "To find records by meaning, install the model (about 280 MB, made for Japanese) with:"
      say "  gkill_server --gkill_home_dir \"$GKILL_HOME_DIR\" install_tools semantic" ""
      say "  インストールした後、gkill を動かしたまま次の1行を実行します（記録が多いと数時間かかります。途中で止めても続きから作れます）" \
          "  Then run this while gkill is running (it can take hours; you can stop it and continue later):"
      say "  gkill_server --gkill_home_dir \"$GKILL_HOME_DIR\" generate_semantic_cache all" "" ;;
  esac
  case "$tools" in
    *"tool=semantic_image installed=0"*)
      say "・写真や動画も、写っているものの文で探すには、次の2行で画像検索のモデル（約 870 MB。データを作る間はメモリを約 1 GB 使います）を入れてください。動かないと出たときも、pkg upgrade からやり直します" \
          "To search photos and videos by a description, install the image search model (about 870 MB; preparing data uses about 1 GB of memory) with these two lines (if it says the model does not run, repeat from pkg upgrade):"
      say "  pkg upgrade" ""
      say "  gkill_server --gkill_home_dir \"$GKILL_HOME_DIR\" install_tools semantic_image" ""
      say "  入れた後、上と同じ generate_semantic_cache を実行します（スマホの GPU が使えて、CPU より速ければ、自動で使います。1枚に数十秒かかることがあります）" \
          "  Then run generate_semantic_cache as above (the phone's GPU is used automatically if it works and is faster; it can take tens of seconds per image)." ;;
  esac
}

# 画像検索のモデルがもう入っているスマホで、GPU で計算する部品が足りなければ入れる（GPU を使わなかったころに入れた人のため）。
# 何を入れるかは install_tools が決める。モデルが古いとき（update=1）は、約 870 MB を取り直すことになるので呼ばない。
# 無くても CPU で計算できるので、失敗してもセットアップは続ける
add_gpu_part() {
  [ "$TEST_MODE" = 0 ] || return 0
  [ ! -e "$PREFIX/lib/libggml-vulkan.so" ] || return 0
  local tools
  tools="$("$INSTALL_DIR/gkill_server" --gkill_home_dir "$GKILL_HOME_DIR" install_tools semantic_image --list 2>/dev/null </dev/null)" || return 0
  case "$tools" in
    *"tool=semantic_image installed=1"*" update=0 "*) ;;
    *) return 0 ;;
  esac
  say "画像検索のモデルを確かめ、スマホの GPU で計算する部品が無ければ入れます…" "Checking the image search model and adding the part for computing on the phone's GPU..."
  "$INSTALL_DIR/gkill_server" --gkill_home_dir "$GKILL_HOME_DIR" install_tools semantic_image </dev/null || true
}

print_summary() {
  say "" ""
  say "──────── gkill のセットアップが終わりました / gkill is set up ────────" ""
  if [ -z "$INSTALLED_VERSION" ]; then
    say "・ブラウザで開くとアカウント登録の画面が出ます。普段使うアカウントと管理用のパスワードを決めてください" \
        "Your browser shows the account registration screen first. Set up your account and the admin password."
    say "・Chrome のメニュー「ホーム画面に追加」で、アプリのように使えます" \
        "Use Chrome's \"Add to Home screen\" to use it like an app."
  fi
  say "・起動: gkill-start / 停止: gkill-stop / 更新: セットアップと同じ次の1行をもう一度実行する" \
      "Start: gkill-start / Stop: gkill-stop / Update: run the same setup line again:"
  say "  curl -fsSL $GKILL_SETUP_URL | bash" ""
  say "・データの保存先: $GKILL_HOME_DIR" "Data folder: $GKILL_HOME_DIR"
  case "$GKILL_HOME_DIR" in
    "$SHARED_DIR/gkill")
      say "  APK 版の gkill と同じデータを使います。APK 版と同時に起動しないでください" \
          "  This is the same data as the gkill APK. Do not run both at the same time." ;;
  esac
  if [ "$BOOT" = 1 ]; then
    say "・スマホの起動時に自動で起動するには、F-Droid から Termux:Boot を入れて一度開いてください" \
        "To start gkill when the phone boots, install Termux:Boot from F-Droid and open it once."
  fi
  print_tools_hint
}

start_gkill() {
  [ "$OPT_START" = 1 ] || return 0
  say "" ""
  if [ "$OPT_OPEN" = 1 ]; then
    bash "$BIN_DIR/gkill-start"
  else
    bash "$BIN_DIR/gkill-start" --no-open
  fi
}

main() {
  parse_args "$@"
  setup_environment
  load_settings
  install_packages
  detect_arch
  resolve_version
  prepare_home
  if already_installed; then
    say "gkill ${VERSION} は最新です（再インストールするときは --force）" "gkill ${VERSION} is up to date (use --force to reinstall)"
    write_launchers
    write_boot_script
    save_settings
    start_gkill
    return 0
  fi
  refuse_downgrade
  download_and_verify
  check_new_binary
  write_launchers
  stop_running
  install_binary
  write_boot_script
  save_settings
  add_gpu_part
  print_summary
  start_gkill
}

main "$@"
