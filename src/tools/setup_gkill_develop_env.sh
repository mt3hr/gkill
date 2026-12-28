#!/usr/bin/env bash
# gkill を開発する Ubuntu / WSL に、必要な開発ツールを入れる。
#
#   何も入っていない Ubuntu から:  bash src/tools/setup_gkill_develop_env.sh
#   Node.js が入っていれば:        npm run setup_gkill_develop_env
#   普段の開発に使うものだけ:      どちらにも --minimal を付ける（npm では -- --minimal）
#   入れずに検査だけする:          npm run setup_gkill_develop_env -- --check
#
# 引数が無ければ、Android とリリースに使うものまで全部入れる（ADR-0907）。
# 何度実行しても同じ結果になる。すでに条件を満たすものは入れ直さず、設定済みの環境変数も書き換えない。
# 1つ入れられなくても残りを続け、最後の検査で足りないものを全部出す。
# Node.js が無い状態から始められるように、ここは bash だけで書く。検査は setup_gkill_develop_env.mjs が行う。
#
# Android SDK の利用規約には自動で同意しない。入れる前に規約の URL を出し、利用者が答える。

set -euo pipefail

# バージョンの決め方:
#   Go      … src/server/go.mod の go の行
#   Node.js … CI（.github/workflows）と同じ 24 系の最新
#   rsrc・Android … ここに書いたもの。Android の platform は build.gradle.kts の compileSdk と同じ数にする
#                    （setup_gkill_develop_env.test.mjs が比べて検査する）
NODE_MAJOR=24
RSRC_VERSION=v0.10.2
ANDROID_CMDLINE_TOOLS=commandlinetools-linux-17093898_latest.zip
# 公式の一覧（https://dl.google.com/android/repository/repository2-3.xml）に載っているチェックサム
ANDROID_CMDLINE_TOOLS_SHA1=004febf4fc1c08a429c3a8bb9811ce5b48c69652
ANDROID_PLATFORM='platforms;android-37.0'
ANDROID_BUILD_TOOLS='build-tools;36.0.0'
ANDROID_NDK_VERSION=26.3.11579264

INSTALL_DIR="$HOME/.local/share/gkill_develop"
ENV_FILE="$HOME/.config/gkill/develop_env.sh"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
WORK_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR"' EXIT

step() { printf '\n== %s\n' "$*"; }
info() { printf '   %s\n' "$*"; }
fail() { printf '\nエラー: %s\n' "$*" >&2; exit 1; }

# run_step は1つの作業を、失敗したらそこで止まる設定（set -e）のサブシェルで実行する。失敗しても、次の作業へ進む。
# 「|| 」や if に付けて呼ぶと、中の set -e が効かなくなるので、終了コードは変数で受け取る
run_step() {
  local status
  set +e
  (set -e; "$@")
  status=$?
  set -e
  [ "$status" -eq 0 ] || info "入れ終えていません（終了コード $status）。残りを続けます"
}

# version_at_least 1.26.12 1.26.3 … 1つ目が2つ目以上なら成功
version_at_least() {
  [ "$(printf '%s\n%s\n' "$2" "$1" | sort -V | head -n 1)" = "$2" ]
}

run_as_root() {
  if [ "$(id -u)" -eq 0 ]; then "$@"; else sudo "$@"; fi
}

# apt_install は、まだ入っていないものだけを入れる
apt_install() {
  local missing=() package
  for package in "$@"; do
    dpkg-query -W -f='${Status}' "$package" 2>/dev/null | grep -q 'install ok installed' || missing+=("$package")
  done
  if [ "${#missing[@]}" -eq 0 ]; then
    info "入っています: $*"
    return
  fi
  apt_update_once
  run_as_root apt-get install -y "${missing[@]}"
}

# 作業ごとにサブシェルが分かれるので、済んだことは変数ではなくファイルで覚える
apt_update_once() {
  [ ! -e "$WORK_DIR/apt_updated" ] || return 0
  run_as_root apt-get update
  touch "$WORK_DIR/apt_updated"
}

download() {
  curl -fL --retry 3 --progress-bar -o "$2" "$1"
}

setup_base_packages() {
  step 'apt のパッケージ（curl・git など）'
  apt_install ca-certificates curl git xz-utils
}

# ffmpeg と vips が無いと、サムネイルのテストはスキップされて成功扱いになる。gcc は go test -race が使う
setup_test_packages() {
  step 'apt のパッケージ（テストに使う ffmpeg・vips・gcc）'
  apt_install ffmpeg libvips-tools gcc libc6-dev
}

setup_release_packages() {
  step 'apt のパッケージ（JDK 17・7za・unzip）'
  # default-jdk は Ubuntu 22.04 以前だと JDK 11 が入り、今の Gradle では APK を作れない
  apt_install openjdk-17-jdk unzip
  if command -v 7za >/dev/null; then
    info '7za は入っています'
    return
  fi
  # 新しい Ubuntu では 7zip、古い Ubuntu では p7zip-full に 7za が入っている
  # （7zip という名前でも、7za が入っていないバージョンがある）
  apt_update_once
  run_as_root apt-get install -y 7zip || true
  command -v 7za >/dev/null || run_as_root apt-get install -y p7zip-full
}

setup_go() {
  local required installed='' tmp="$WORK_DIR/go" arch=amd64 file checksum
  required="$(sed -n 's/^go \([0-9.]*\)\r\{0,1\}$/\1/p' "$REPO_ROOT/src/server/go.mod")"
  [ -n "$required" ] || fail 'src/server/go.mod から Go のバージョンを読み取れません'
  step "Go（$required 以上）"
  if command -v go >/dev/null; then
    # go.mod のある場所で聞く。Go が必要なバージョンを自分で取ってくる設定なら、その結果のバージョンになる
    installed="$(cd "$REPO_ROOT/src/server" && go env GOVERSION 2>/dev/null | sed 's/^go//')" || installed=''
  fi
  if [ -n "$installed" ] && version_at_least "$installed" "$required"; then
    info "入っています: $installed"
    return
  fi
  file="go${required}.linux-${arch}.tar.gz"
  checksum="$(curl -fsSL "https://dl.google.com/go/${file}.sha256")"
  mkdir -p "$tmp"
  download "https://dl.google.com/go/${file}" "$tmp/$file"
  (cd "$tmp" && echo "$checksum  $file" | sha256sum -c -)
  mkdir -p "$INSTALL_DIR"
  tar -C "$tmp" -xzf "$tmp/$file"
  rm -rf "$INSTALL_DIR/go"
  mv "$tmp/go" "$INSTALL_DIR/go"
}

setup_node() {
  local installed='' tmp="$WORK_DIR/node" line file
  step "Node.js（$NODE_MAJOR）"
  if command -v node >/dev/null; then
    installed="$(node --version 2>/dev/null | sed 's/^v//')" || installed=''
  fi
  if [ -n "$installed" ] && version_at_least "$installed" "$NODE_MAJOR"; then
    info "入っています: $installed"
    return
  fi
  mkdir -p "$tmp"
  line="$(curl -fsSL "https://nodejs.org/dist/latest-v${NODE_MAJOR}.x/SHASUMS256.txt" | grep -- '-linux-x64.tar.xz$')"
  file="${line##* }"
  download "https://nodejs.org/dist/latest-v${NODE_MAJOR}.x/${file}" "$tmp/$file"
  (cd "$tmp" && echo "$line" | sha256sum -c -)
  mkdir -p "$INSTALL_DIR"
  tar -C "$tmp" -xJf "$tmp/$file"
  rm -rf "$INSTALL_DIR/node"
  mv "$tmp/${file%.tar.xz}" "$INSTALL_DIR/node"
}

# node_modules があれば触らない。Windows と WSL で同じフォルダを使っていると、OS ごとに違う部品を入れ替えてしまい、
# もう一方で動かなくなる。この OS で使えないときは、最後の検査が「不足」と出す
setup_npm_packages() {
  local npm
  step 'npm の依存パッケージ'
  if [ -e "$REPO_ROOT/node_modules" ]; then
    info 'node_modules があるので、変えません'
    return
  fi
  # WSL では、Linux 側に npm が無いと Windows 側の npm が見つかり、Windows 用の部品を入れてしまう
  npm="$(command -v npm || true)"
  case "$npm" in
    '' | /mnt/*) fail 'Linux 側の npm が見つかりません（Node.js と一緒に入る npm を入れてください）' ;;
  esac
  (cd "$REPO_ROOT" && npm ci)
}

setup_playwright() {
  step 'Playwright の Chromium（E2E テスト）'
  if node "$SCRIPT_DIR/check_develop_packages.mjs" chromium >/dev/null 2>&1; then
    info '入っています'
    return
  fi
  [ -f "$REPO_ROOT/node_modules/@playwright/test/cli.js" ] || fail 'npm の依存パッケージが入っていないので、入れられません'
  # --with-deps は、Chromium が使う Linux のライブラリも apt で入れる
  (cd "$REPO_ROOT" && node node_modules/@playwright/test/cli.js install --with-deps chromium)
}

# write_env_file は、このスクリプトが入れたものの場所を1つのファイルにまとめ、~/.bashrc からはそれを読むだけにする。
# 設定済みの ANDROID_HOME・NDK・JAVA_HOME はそのまま使う
write_env_file() {
  local line='[ -f "$HOME/.config/gkill/develop_env.sh" ] && . "$HOME/.config/gkill/develop_env.sh" # gkill の開発ツール'
  mkdir -p "$(dirname "$ENV_FILE")"
  cat > "$ENV_FILE" <<'ENV'
# gkill の開発ツールの場所。src/tools/setup_gkill_develop_env.sh が書く（手動で直しても次の実行で上書きされる）
gkill_develop_dir="$HOME/.local/share/gkill_develop"
for gkill_develop_bin in "$HOME/go/bin" "$gkill_develop_dir/go/bin" "$gkill_develop_dir/node/bin"; do
  [ -d "$gkill_develop_bin" ] || continue
  case ":$PATH:" in *":$gkill_develop_bin:"*) ;; *) PATH="$gkill_develop_bin:$PATH" ;; esac
done
export PATH
if [ -z "${JAVA_HOME:-}" ] && [ -d /usr/lib/jvm/java-17-openjdk-amd64 ]; then
  export JAVA_HOME=/usr/lib/jvm/java-17-openjdk-amd64
fi
export ANDROID_HOME="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-$gkill_develop_dir/android-sdk}}"
ENV
  # NDK はバージョンを含むパスになるので、ここだけ値を埋め込む
  printf 'export NDK="${NDK:-$ANDROID_HOME/ndk/%s}"\nunset gkill_develop_dir gkill_develop_bin\n' "$ANDROID_NDK_VERSION" >> "$ENV_FILE"
  touch "$HOME/.bashrc"
  if ! grep -qF '.config/gkill/develop_env.sh' "$HOME/.bashrc"; then
    printf '\n%s\n' "$line" >> "$HOME/.bashrc"
  fi
}

load_env_file() {
  # 途中で入れたものを、この後の処理からも使えるようにする
  # shellcheck disable=SC1090
  . "$ENV_FILE"
  hash -r
}

setup_rsrc() {
  step "rsrc（$RSRC_VERSION。Windows の exe にアイコンを埋め込む）"
  if command -v rsrc >/dev/null; then
    info "入っています: $(command -v rsrc)"
    return
  fi
  # go.mod の無い場所で実行する（リポジトリの go.mod を書き換えない）
  (cd "$HOME" && GOBIN="$HOME/go/bin" go install "github.com/akavel/rsrc@${RSRC_VERSION}")
}

# confirm_android_terms は、Android SDK の利用規約に同意するかを利用者に聞く。
# 今の sdkmanager は Android CLI を呼ぶだけで、規約の URL を出すと答えを待たずに同意済みとして入れるので、先にここで聞く
confirm_android_terms() {
  local answer=''
  info 'Android SDK を入れるには、利用規約への同意が必要です。内容を確かめてください:'
  info '  https://developer.android.com/studio/terms'
  info 'Google のコマンドは、使ったコマンドの種類などの利用状況を Google へ送ります:'
  info '  https://policies.google.com/privacy'
  # 端末が無い所（CI・パイプ）では聞けないので、同意していないものとして扱う
  if (: < /dev/tty) 2>/dev/null; then
    read -r -p '   同意して入れますか？ [y/N] ' answer < /dev/tty || answer=''
  fi
  case "$answer" in
    y | Y) return 0 ;;
  esac
  info '同意していないので、Android SDK・NDK は入れません'
  return 1
}

setup_android() {
  local sdkmanager tmp="$WORK_DIR/android" packages=() clang
  step "Android SDK・NDK（$ANDROID_HOME）"
  [ -d "$ANDROID_HOME/platforms/${ANDROID_PLATFORM#*;}" ] || packages+=("$ANDROID_PLATFORM")
  # apksigner は build-tools のどのバージョンのものでもよい
  compgen -G "$ANDROID_HOME/build-tools/*/apksigner" >/dev/null || packages+=("$ANDROID_BUILD_TOOLS")
  # 時計アプリを入れる・マニュアルの画像を撮るときに使う adb
  [ -x "$ANDROID_HOME/platform-tools/adb" ] || packages+=(platform-tools)
  clang="$NDK/toolchains/llvm/prebuilt/linux-x86_64/bin/aarch64-linux-android21-clang"
  if [ ! -x "$clang" ]; then
    if [ "$NDK" = "$ANDROID_HOME/ndk/$ANDROID_NDK_VERSION" ]; then
      packages+=("ndk;$ANDROID_NDK_VERSION")
    else
      info "環境変数 NDK の場所に、使える NDK がありません: $NDK"
      info '（設定済みの値は変えません。値を直すか、設定を消してから、もう一度実行してください）'
    fi
  fi
  if [ "${#packages[@]}" -eq 0 ]; then
    info '入っています'
    return
  fi
  confirm_android_terms || return 1
  sdkmanager="$ANDROID_HOME/cmdline-tools/latest/bin/sdkmanager"
  if [ ! -x "$sdkmanager" ]; then
    mkdir -p "$tmp" || return 1
    download "https://dl.google.com/android/repository/$ANDROID_CMDLINE_TOOLS" "$tmp/$ANDROID_CMDLINE_TOOLS" || return 1
    (cd "$tmp" && echo "$ANDROID_CMDLINE_TOOLS_SHA1  $ANDROID_CMDLINE_TOOLS" | sha1sum -c -) || return 1
    unzip -q "$tmp/$ANDROID_CMDLINE_TOOLS" -d "$tmp" || return 1
    mkdir -p "$ANDROID_HOME/cmdline-tools" || return 1
    # latest があるのに sdkmanager が無いのは、途中まで入った状態。消さずに名前を変えて残す
    [ ! -e "$ANDROID_HOME/cmdline-tools/latest" ] || mv "$ANDROID_HOME/cmdline-tools/latest" "$ANDROID_HOME/cmdline-tools/latest.$(date +%Y%m%d%H%M%S)" || return 1
    mv "$tmp/cmdline-tools" "$ANDROID_HOME/cmdline-tools/latest" || return 1
  fi
  "$sdkmanager" --sdk_root="$ANDROID_HOME" --install "${packages[@]}"
}

main() {
  local minimal='' status=0 arg
  for arg in "$@"; do
    case "$arg" in
      --minimal) minimal=--minimal ;;
      *) fail "未対応の引数: $arg（使えるのは --minimal だけ。検査だけなら npm run setup_gkill_develop_env -- --check）" ;;
    esac
  done
  [ "$(uname -s)" = Linux ] || fail 'Ubuntu / WSL で実行してください（Windows では npm run setup_gkill_develop_env）'
  command -v apt-get >/dev/null || fail 'apt-get が無い環境には対応していません（Ubuntu / Debian 用です）'
  # NDK の Linux 版は x86_64 用しか配られていない
  [ "$(uname -m)" = x86_64 ] || fail "$(uname -m) には対応していません（Android NDK の Linux 版が x86_64 用だけのため）"

  run_step setup_base_packages
  write_env_file
  load_env_file
  run_step setup_go
  load_env_file
  run_step setup_node
  load_env_file
  run_step setup_test_packages
  run_step setup_npm_packages
  run_step setup_playwright
  if [ -z "$minimal" ]; then
    run_step setup_release_packages
    # JDK を入れて初めて JAVA_HOME が決まる
    load_env_file
    run_step setup_rsrc
    # ~/go/bin は rsrc を入れて初めてできる。読み直さないと PATH に入らず、下の検査で「不足」になる
    load_env_file
    # 利用規約に同意しなかった・途中で止めた場合も、最後の検査で何が足りないかを出す
    run_step setup_android
  fi

  step '検査'
  # minimal が空のときは、引数を渡さない（引用符を付けると空の引数になる）
  # shellcheck disable=SC2086
  node "$SCRIPT_DIR/setup_gkill_develop_env.mjs" --check $minimal || status=$?
  printf '\n新しく開いた端末から使えます。いまの端末で続けるときは、先に次を実行してください:\n  . "%s"\n' "$ENV_FILE"
  printf '次は npm run build_test_server を実行してください（続きは documents/reverse/dev-setup.md の 2 章）。\n'
  return "$status"
}

main "$@"
