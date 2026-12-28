# gkill MCP サーバー セットアップガイド

本資料では、gkillのMCPサーバーをセットアップし、Claude（Claude.ai / Claude Code / Claude Desktop）から利用できるようにする手順を説明します。

> **同じ PC の AI アプリから使うだけなら、手動の設定は要りません。** Windows インストーラーで入れた場合は、「AI 連携」のページで選んだ
> AI アプリへ登録済みです。自分でビルドした場合も `gkill_server ai_clients add` の1コマンドで登録できます（[5.0](#50-コマンドで登録するインストーラーと同じ方法)）。

## 目次

1. [前提条件](#1-前提条件)
2. [gkill_server の起動](#2-gkill_server-の起動)
3. [パスワードSHA256ハッシュの生成](#3-パスワードsha256ハッシュの生成)
4. [接続方式の選択](#4-接続方式の選択)
5. [stdio方式: Claude Desktop でのセットアップ](#5-stdio方式-claude-desktop-でのセットアップ)
6. [stdio方式: Claude Code でのセットアップ](#6-stdio方式-claude-code-でのセットアップ)
7. [HTTP方式: Claude.ai Connectors でのセットアップ](#7-http方式-claudeai-connectors-でのセットアップ)
8. [HTTP方式: Claude Code (リモートMCP) でのセットアップ](#8-http方式-claude-code-リモートmcp-でのセットアップ)
9. [動作確認](#9-動作確認)
10. [トラブルシューティング](#10-トラブルシューティング)
11. [環境変数リファレンス](#11-環境変数リファレンス)
12. [MCPサーバー種別の選び方](#12-mcpサーバー種別の選び方)

---

## 1. 前提条件

### 必要なソフトウェア

| ソフトウェア | バージョン | 用途 |
|---|---|---|
| gkill_server | 最新ビルド（MCP サーバは `gkill_server mcp` サブコマンドとして同梱） | バックエンドAPI と MCP サーバー |
| Go / Node.js / npm | Go 1.26.12+、Node.js 20.19+（24.x 推奨） | 自分でビルドする場合のみ（`npm run install_server`） |

### 事前準備

1. gkillリポジトリをクローン済みであること

```bash
git clone https://github.com/mt3hr/gkill.git
cd gkill
```

2. gkill_server がビルド済みで、`gkill_server` が PATH に通っていること（まだの場合。`go install` のデフォルトの出力先は `$HOME/go/bin`）

```bash
npm install
npm run install_server
```

3. MCP サーバーの設定ファイル `$GKILL_HOME/configs/gkill_mcp.json` は**初回起動時にデフォルト値で自動生成**されます。環境変数で指定した値はファイルより優先されるので、この資料の例はそのまま動きます（フラグ > 環境変数 > ファイル > デフォルト値）

4. gkill_server を少なくとも1回起動し、**初回アカウント登録（`/register_first_account`）まで完了していること**。初回起動で `admin` ユーザーは作成されますが、`PasswordResetToken` が設定された状態のため、パスワードを設定するまで MCP サーバーからの認証は失敗します。このとき「同じPCならパスワード不要」にチェックを入れておくと、同じ PC の stdio 方式ではパスワードの設定（次のセクション3）が要りません

---

## 2. gkill_server の起動

MCPサーバーは gkill_server のAPIを呼び出すため、gkill_server が起動している必要があります。

### 基本的な起動

```bash
gkill_server
```

デフォルトでは `http://127.0.0.1:9999` で起動します。

### TLS有効の場合

TLSが有効な場合は `https://127.0.0.1:9999` になります。MCPサーバーからの接続時に自己署名証明書を使っている場合は、環境変数 `GKILL_INSECURE=true` の設定が必要です（後述）。

### リモートからアクセスする場合

gkill_server がリモートマシンで動いている場合は、そのIPアドレスまたはホスト名を `GKILL_BASE_URL` に指定します。

---

## 3. パスワードSHA256ハッシュの生成

MCPサーバーはgkill_serverへの認証にSHA256ハッシュ化されたパスワードを使用します。以下のいずれかの方法で生成してください。

**次の全部に当てはまるときは、パスワードは要りません**（`GKILL_PASSWORD_SHA256` を書かない。[ADR-0638](../adr/0638-stdio-mcp-self-issues-a-session-for-passwordless-accounts.md)）。

- stdio 方式で、`GKILL_BASE_URL` が同じ PC（`127.0.0.1` / `localhost` / `[::1]`）
- 使う利用者の「同じPCならパスワード不要」が有効（管理者の「アカウント管理」の画面で変えられる）で、無効でもパスワードの設定待ちでもない
- `GKILL_PASSWORD_SHA256`・`GKILL_PASSWORD`・`GKILL_SESSION_ID` のどれも指定していない

このとき MCP サーバーは、gkill_server と同じホームの `configs/account_state.db` に自分用のセッション（有効期間1時間。切れたら発行し直す）を書いて接続し、終了するときに消します。
`GKILL_USER` を省くと、条件に当てはまる一般の利用者がちょうど1人のときにその利用者になります（2人以上なら `GKILL_USER` で選ぶ）。
gkill_server のホームが `$HOME/gkill` でないときは、MCP サーバーにも同じ場所を `GKILL_HOME` か `--gkill_home_dir` で渡します。
HTTP 方式は、認可画面でパスワードを確かめるので、いつもパスワードが要ります。

### Linux / macOS / Git Bash (Windows)

```bash
echo -n "あなたのパスワード" | sha256sum
# 出力例: a1b2c3d4e5f6... *-
# ハッシュ部分（スペースより前）をコピー
```

### PowerShell (Windows)

```powershell
$bytes = [System.Text.Encoding]::UTF8.GetBytes("あなたのパスワード")
$hash = [System.Security.Cryptography.SHA256]::Create().ComputeHash($bytes)
($hash | ForEach-Object { $_.ToString("x2") }) -join ""
```

### Python

```bash
python3 -c "import hashlib; print(hashlib.sha256('あなたのパスワード'.encode()).hexdigest())"
```

> **補足**: 初回起動直後の `admin` ユーザーは `PasswordResetToken` が設定されており、パスワード未設定のままではログインできません（MCPサーバーからの認証も失敗します）。先に gkill のブラウザ画面で初回アカウント登録（`/register_first_account`）を行い、`admin` のパスワードを設定してから、そのパスワードのSHA256ハッシュを `GKILL_PASSWORD_SHA256` に指定してください。

---

## 4. 接続方式の選択

MCPサーバーは2つのトランスポートモードを提供しています。利用するクライアントに合わせて選択してください。

| 方式 | 対応クライアント | ネットワーク | 認証 |
|---|---|---|---|
| **stdio** | Claude Desktop, Claude Code (ローカル), ChatGPT/Codex のデスクトップアプリ, Antigravity | ローカルのみ | 「同じPCならパスワード不要」の利用者なら不要。それ以外は環境変数で認証情報を渡す |
| **HTTP** | Claude.ai Connectors, Claude Code (リモート), ChatGPT | リモート可 | OAuth 2.1 (自動) |

### 判断フローチャート

```
MCPサーバーとクライアントは同じマシン上？
├─ はい → stdio方式を推奨（設定が簡単）
│  ├─ Claude Desktop → セクション5へ
│  └─ Claude Code → セクション6へ
└─ いいえ → HTTP方式が必要
   ├─ Claude.ai → セクション7へ
   └─ Claude Code (リモート) → セクション8へ
```

---

## 5. stdio方式: Claude Desktop でのセットアップ

Claude Desktop はローカルのMCPサーバーとstdioで通信します。

### 5.0 コマンドで登録する（インストーラーと同じ方法）

設定ファイルを自分で書く代わりに、`gkill_server ai_clients` で登録できます。Windows インストーラーが使っているのも同じコマンドです。
書き込む設定にパスワードは入れないので、先に使う利用者の「同じPCならパスワード不要」を有効にしておきます（セクション3）。

```bash
gkill_server ai_clients detect                                  # 入っている AI アプリ・起動中か・登録の状態を出す（何も変えない）
gkill_server ai_clients add --clients detected --kind read      # 入っているアプリ全部へ、読み取りだけで登録する
gkill_server ai_clients add --clients claude_desktop,claude_code --kind readwrite
gkill_server ai_clients remove --managed                        # gkill が登録したものを全部外す
```

- `--clients` に書けるのは `claude_desktop`・`claude_code`・`codex`（ChatGPT / Codex のデスクトップアプリ）・`antigravity`、または `detected`
- `--kind` は `read`（デフォルト。読み取りだけ）・`readwrite`・`write`
- `--name` は設定に書く項目の名前（デフォルトは `gkill`）
- 起動中の Claude Desktop には書き込みません（アプリが終了するときに設定を上書きするため）。終了してからもう一度実行します
- `remove` が消すのは、gkill が書いた内容のままの項目だけです。自分で書き換えた項目は残ります
- 登録したあと、AI アプリを開き直すとツールが並びます

詳しい決まりは [ADR-1005](../adr/1005-installer-registers-gkill-to-ai-clients.md)。手動で書くときは、次の 5.1 から進みます。

### 5.1 設定ファイルの場所

| OS | パス |
|---|---|
| Windows | `%APPDATA%\Claude\claude_desktop_config.json` |
| macOS | `~/Library/Application Support/Claude/claude_desktop_config.json` |
| Linux | `~/.config/Claude/claude_desktop_config.json` |

### 5.2 設定の記述

`claude_desktop_config.json` を開き（なければ新規作成）、以下のように記述します。

#### Read/Write統合サーバーの場合（推奨）

```json
{
  "mcpServers": {
    "gkill-readwrite": {
      "command": "gkill_server",
      "args": ["mcp", "--kind", "readwrite"],
      "env": {
        "GKILL_BASE_URL": "http://127.0.0.1:9999",
        "GKILL_USER": "admin",
        "GKILL_PASSWORD_SHA256": "<SHA256ハッシュ>"
      }
    }
  }
}
```

#### Windows の場合の注意点

Windows では `command` に gkill_server.exe のフルパスを指定します（`go install` なら `%USERPROFILE%\go\bin\gkill_server.exe`）。

```json
{
  "mcpServers": {
    "gkill-readwrite": {
      "command": "C:\\Users\\<ユーザー名>\\go\\bin\\gkill_server.exe",
      "args": ["mcp", "--kind", "readwrite"],
      "env": {
        "GKILL_BASE_URL": "http://127.0.0.1:9999",
        "GKILL_USER": "admin",
        "GKILL_PASSWORD_SHA256": "<SHA256ハッシュ>"
      }
    }
  }
}
```

> **Tip**: gkill_server のパスは `where gkill_server`（Windows）または `which gkill_server`（macOS/Linux）で確認できます。

#### TLS + 自己署名証明書の場合

gkill_server がTLS（自己署名証明書）を使っている場合は、以下の環境変数を追加します。

```json
{
  "mcpServers": {
    "gkill-readwrite": {
      "command": "gkill_server",
      "args": ["mcp", "--kind", "readwrite"],
      "env": {
        "GKILL_BASE_URL": "https://127.0.0.1:9999",
        "GKILL_USER": "admin",
        "GKILL_PASSWORD_SHA256": "<SHA256ハッシュ>",
        "GKILL_INSECURE": "true"
      }
    }
  }
}
```

#### プロキシ環境の場合

企業プロキシ等がある環境で、gkill_server がローカルの場合はプロキシを除外します。

```json
{
  "env": {
    "GKILL_BASE_URL": "http://127.0.0.1:9999",
    "NO_PROXY": "127.0.0.1,localhost",
    "HTTP_PROXY": "",
    "HTTPS_PROXY": "",
    "ALL_PROXY": ""
  }
}
```

### 5.3 反映

設定を保存した後、Claude Desktop を再起動します。MCPサーバーが正しく認識されると、チャット画面のツールアイコンに gkill のツール一覧が表示されます。

---

## 6. stdio方式: Claude Code でのセットアップ

Claude Code ではプロジェクトルートに `.mcp.json` ファイルを配置してMCPサーバーを設定します。

### 6.1 `.mcp.json` の作成

プロジェクトルート（`gkill/`）に `.mcp.json` を作成します。

```json
{
  "mcpServers": {
    "gkill-readwrite": {
      "command": "gkill_server",
      "args": ["mcp", "--kind", "readwrite"],
      "env": {
        "GKILL_BASE_URL": "http://127.0.0.1:9999",
        "GKILL_USER": "admin",
        "GKILL_PASSWORD_SHA256": "<SHA256ハッシュ>"
      }
    }
  }
}
```

> **注意**: `.mcp.json` は `.gitignore` に追加することを推奨します。パスワードのSHA256ハッシュが含まれるため、リポジトリにコミットしないでください。

### 6.2 Windows の場合

```json
{
  "mcpServers": {
    "gkill-readwrite": {
      "command": "C:\\Users\\<ユーザー名>\\go\\bin\\gkill_server.exe",
      "args": ["mcp", "--kind", "readwrite"],
      "env": {
        "GKILL_BASE_URL": "http://127.0.0.1:9999",
        "GKILL_USER": "admin",
        "GKILL_PASSWORD_SHA256": "<SHA256ハッシュ>"
      }
    }
  }
}
```

### 6.3 TLS + 自己署名証明書 + プロキシ除外の場合

```json
{
  "mcpServers": {
    "gkill-readwrite": {
      "command": "gkill_server",
      "args": ["mcp", "--kind", "readwrite"],
      "env": {
        "GKILL_BASE_URL": "https://192.168.x.x:9999",
        "GKILL_USER": "admin",
        "GKILL_PASSWORD_SHA256": "<SHA256ハッシュ>",
        "GKILL_INSECURE": "true",
        "NO_PROXY": "192.168.x.x,localhost,127.0.0.1",
        "HTTP_PROXY": "",
        "HTTPS_PROXY": "",
        "ALL_PROXY": ""
      }
    }
  }
}
```

### 6.4 反映

Claude Code を再起動するか、`/mcp` コマンドで MCP サーバーの状態を確認します。

```
/mcp
```

接続中のMCPサーバーとツール一覧が表示されれば成功です。

---

## 7. HTTP方式: Claude.ai Connectors でのセットアップ

Claude.ai からリモートでgkillのMCPサーバーに接続する方式です。OAuth 2.1認証が自動で行われます。

### 7.1 ネットワーク要件

Claude.ai のサーバーからMCPサーバーにHTTPでアクセスできる必要があります。以下のいずれかの方法でMCPサーバーを公開してください。

| 方法 | 難易度 | 説明 |
|---|---|---|
| **Cloudflare Tunnel（推奨）** | 低 | 無料。グローバルIP不要。ポート開放不要 |
| VPS上で直接起動 | 中 | グローバルIPが必要 |
| リバースプロキシ (nginx等) | 高 | 既存のWebサーバーがある場合 |

### 7.2 Cloudflare Tunnel を使う場合

#### 7.2.1 cloudflared のインストール

```bash
# macOS
brew install cloudflare/cloudflare/cloudflared

# Windows (winget)
winget install Cloudflare.cloudflared --source winget

# Linux
# https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/downloads/
```

#### 7.2.2 Cloudflare にログイン

```bash
cloudflared tunnel login
```

ブラウザが開くので、Cloudflareアカウントでログインし、トンネルに使うドメインを選択します。

#### 7.2.3 トンネルの作成

```bash
cloudflared tunnel create gkill-mcp
```

トンネルIDが表示されるのでメモしておきます。

#### 7.2.4 DNSレコードの追加

```bash
cloudflared tunnel route dns gkill-mcp mcp.example.com
```

`mcp.example.com` の部分は、自分のドメインのサブドメインに置き換えてください。

#### 7.2.5 トンネル設定ファイルの作成

`~/.cloudflared/config.yml` を作成します。

```yaml
tunnel: <トンネルID>
credentials-file: ~/.cloudflared/<トンネルID>.json

ingress:
  - hostname: mcp.example.com
    service: http://localhost:8810
  - service: http_status:404
```

ポート番号はMCPサーバーの種別に合わせてください（Read: 8808, Write: 8809, ReadWrite: 8810）。

#### 7.2.6 トンネルの起動

```bash
cloudflared tunnel run gkill-mcp
```

### 7.3 MCPサーバーの起動（HTTP モード）

#### PowerShell (Windows)

```powershell
$env:GKILL_BASE_URL = "http://127.0.0.1:9999"
$env:GKILL_USER = "admin"
$env:GKILL_PASSWORD_SHA256 = "<SHA256ハッシュ>"
$env:MCP_PORT = "8810"
$env:MCP_OAUTH_ISSUER = "https://mcp.example.com"
gkill_server mcp --kind readwrite --transport http
```

#### Bash (Linux / macOS / Git Bash)

```bash
GKILL_BASE_URL="http://127.0.0.1:9999" \
GKILL_USER="admin" \
GKILL_PASSWORD_SHA256="<SHA256ハッシュ>" \
MCP_PORT="8810" \
MCP_OAUTH_ISSUER="https://mcp.example.com" \
gkill_server mcp --kind readwrite --transport http
```

> **重要**: `MCP_OAUTH_ISSUER` には、Claude.ai からアクセス可能な公開URLを指定してください。`http://localhost:...` のままだとOAuth認証が失敗します。

#### TLS + 自己署名証明書の場合

gkill_server がTLS（自己署名証明書）で動いている場合は、追加で以下を設定します。

```bash
GKILL_INSECURE="true"
```

### 7.4 Claude.ai での接続設定

1. [Claude.ai](https://claude.ai) にログイン
2. **Settings** → **Connectors** → **Add custom connector**
3. 以下を入力:
   - **Name**: `gkill` など任意の名前
   - **Remote MCP Server URL**: `https://mcp.example.com/mcp`
   - **Client ID**: 空欄のまま（DCRで自動登録されます）
   - **Client Secret**: 空欄のまま
4. **Add** をクリック
5. OAuth認可画面がブラウザで開くので、gkill のユーザーID・パスワードでログイン
6. 認可が完了すると、Claude.ai のチャットでgkillのツールが利用可能になります

### 7.5 接続の確認

Claude.ai のチャットで以下のように話しかけてみてください:

```
gkillのタグ一覧を取得してください
```

`gkill_get_all_tag_names` ツールが呼び出され、タグ一覧が返ってくれば成功です。

---

## 8. HTTP方式: Claude Code (リモートMCP) でのセットアップ

Claude Code からリモートのMCPサーバーに接続する場合は、HTTP方式を使います。

### 8.1 MCPサーバーの起動

セクション7.2〜7.3 と同じ手順でMCPサーバーをHTTPモードで起動し、公開URLを用意します。

### 8.2 Claude Code での設定

Claude Code で以下のシェルコマンドを実行します:

```
claude mcp add --transport http gkill-readwrite https://mcp.example.com/mcp
```

登録後、Claude Code のセッション内スラッシュコマンド `/mcp` から認証操作を行うと OAuth 認証フローが開始されます。ブラウザでgkillにログインして認可を完了してください（`claude mcp add ...` はシェルCLI、`/mcp` はセッション内コマンドで、役割が異なります）。

---

## 9. 動作確認

### 9.1 MCPサーバーの起動確認（HTTPモード）

```bash
# Protected Resource Metadata が返ること
curl https://mcp.example.com/.well-known/oauth-protected-resource

# OAuth Authorization Server Metadata が返ること
curl https://mcp.example.com/.well-known/oauth-authorization-server
```

### 9.2 Claude Desktop / Claude Code での確認

Claude Desktop では、チャット画面左下のツールアイコン（ハンマーマーク）をクリックして、gkill のツール一覧が表示されることを確認します。

Claude Code では `/mcp` コマンドでMCPサーバーの接続状態を確認します。

### 9.3 ツールの動作確認

以下のプロンプトで各ツールの動作を確認できます:

| 確認内容 | プロンプト例 |
|---|---|
| Read系の基本動作 | 「gkillのタグ一覧を教えて」 |
| データ取得 | 「今日のgkillの記録を見せて」 |
| メモ作成 | 「gkillにテストメモを追加して」 |
| タスク作成 | 「gkillに『資料作成』というタスクを追加して」 |
| プラグイン一覧 | 「gkillに入っているプラグインを教えて」 |
| プラグインの内容取得 | 「gkillのClaude Codeの記録を検索して、内容を読んで要約して」 |
| ヘルプの参照 | 「gkillの検索の使い方をヘルプで調べてから、今週のタスクを一覧して」（AI が `gkill_get_mcp_help` で topic の本文を読む。gkill とは通信しない） |
| 接続先の確認 | 「gkillのステータスを見せて」（`gkill_status` が接続先アカウント・バージョン・ツール一覧の世代を返す） |
| スキルの一覧 | 「gkillに保存したスキルの一覧を見せて」（`gkill_get_skill_list` が name / description / file_count / invalid_reason を返す。`gkill_status` の `skills[]` にも name / description だけ載る） |
| スキルが自動で並ぶか | 対応クライアント（下の「スキルの自動配信」）で、スキルの一覧に gkill のスキルが出ているか |
| スキルに従った作業 | 「gkillの『週次まとめ』のスキルを読んで作業して」（AI が `gkill_get_skill` で SKILL.md を読み、そこが指す付属ファイルを `path` で読んでから作業する。手順は `gkill_get_mcp_help` の `skills` topic） |
| スキルの作成 | 「gkillに『週次まとめ』というスキルを作って」（`gkill_add_skill`。Write / ReadWrite サーバーのみ。反映はすぐで履歴は残らないので、AI は内容を利用者と合意してから書く） |

---

## 10. トラブルシューティング

### MCPサーバーが起動しない

| 症状 | 原因 | 対処 |
|---|---|---|
| `gkill_server` が見つからない / `--kind is required` | PATH に無い、または種別未指定 | `npm run install_server` を実行して `$HOME/go/bin` を PATH に通す。`--kind read\|write\|readwrite` を付ける |
| 設定ファイルのエラーで起動しない | `$GKILL_HOME/configs/gkill_mcp.json` の書き方が正しくない（エラーを出さずにデフォルト値で起動することはない） | ファイルを直すか消す（消せば次回起動でデフォルト値が再生成される） |
| `ECONNREFUSED` エラー | gkill_server が起動していない | gkill_server を起動してから再試行 |
| `ERR000005` / 認証エラー | ユーザー名またはパスワードが間違っている（どちらが違うかは応答では区別しない） | `GKILL_USER` / `GKILL_PASSWORD_SHA256` を確認 |
| `ERR000004`（パスワードリセット中） | gkill を新しいバージョンへ上げた直後で、全アカウントのパスワードが無効化されている | gkill 側でパスワードを設定しなおす（[operations-guide.md](operations-guide.md) の「スキーマ 1.1.0 への移行」を参照）。ワイヤ形式は変わっていないので、同じパスワードを設定すれば `GKILL_PASSWORD_SHA256` はそのまま使える |
| HTTPモードで急にツールが失敗しはじめた | パスワード再設定でセッションが失効した。HTTP/OAuth モードの MCP サーバは**パスワードを保存していない**ため自力で再ログインできない | MCP クライアント側で当該サーバを一度切断し、再接続して認可しなおす。プロセス再起動では直らない（失効したセッションIDが状態ファイルから読み直されるため） |
| HTTPモードで 403 `insufficient_scope` が返る | scope がサーバ種別ごとに1値になった（2026-08-30）。それ以前に発行されたトークン、または別種のサーバ（read/write/readwrite）で取ったトークンを使っている | MCP クライアント側で当該サーバを切断し、再接続して認可しなおす（正しい scope のトークンが発行される）。401 と違いトークン自体は本物なので、資格情報の見直しは不要 |

### Claude Desktop でツールが表示されない

1. `claude_desktop_config.json` のJSON構文エラーがないか確認（末尾カンマ等）
2. `command` の gkill_server のパスが正しいか確認（PATH に無ければフルパス）
3. `args` が `["mcp", "--kind", "readwrite"]` の形か確認
4. Claude Desktop を完全に終了してから再起動

### Claude.ai Connectors でOAuth認証が失敗する

| 症状 | 原因 | 対処 |
|---|---|---|
| 「サーバーに接続できません」 | MCPサーバーにインターネットからアクセスできない | Cloudflare Tunnel等でMCPサーバーを公開する |
| OAuth画面が表示されない | `MCP_OAUTH_ISSUER` が未設定または不正 | 公開URLを正しく設定する |
| ログイン後にエラー | `GKILL_BASE_URL` が間違っている | gkill_serverのURLを確認 |

### TLS関連のエラー

| 症状 | 原因 | 対処 |
|---|---|---|
| `x509: certificate signed by unknown authority` | 自己署名証明書 | `GKILL_INSECURE=true` を設定 |
| `x509: certificate has expired` | 証明書の期限切れ | 証明書を再発行するか、上記の設定で一時的に回避 |

### Claude Code で `/mcp` に表示されるがツールが使えない

1. permissionsでMCPツールが許可されているか確認（初回利用時にプロンプトが出ます）
2. `.claude/settings.json` の `permissions.allow` にMCPツール名が含まれているか確認

---

## 11. 環境変数リファレンス

### gkill接続

| 変数名 | 必須 | デフォルト | 説明 |
|---|---|---|---|
| `GKILL_BASE_URL` | はい | `http://127.0.0.1:9999` | gkill_serverのURL |
| `GKILL_USER` | はい※2 | — | gkillのユーザーID |
| `GKILL_PASSWORD_SHA256` | はい※1・※2 | — | パスワードのSHA256ハッシュ（hex） |
| `GKILL_PASSWORD` | はい※1・※2 | — | 平文パスワード（`_SHA256`の代替。MCPサーバー内でハッシュ化） |
| `GKILL_SESSION_ID` | いいえ | — | 既存セッションIDを直接指定（ログインスキップ） |
| `GKILL_LOCALE` | いいえ | `ja` | ロケール（ja, en, zh, ko, es, fr, de） |
| `GKILL_INSECURE` | いいえ | `false` | `true` でTLS証明書検証をスキップ |
| `GKILL_FETCH_TIMEOUT_MS` | いいえ | `120000` | gkill_serverへのHTTPリクエストのタイムアウト（ミリ秒） |
| `GKILL_HOME` | いいえ | `$HOME/gkill` | ログ・設定・トークンファイルの保存先（`--gkill_home_dir` が明示されていないときだけ有効） |

※2 stdio で同じ PC の gkill_server へつなぎ、利用者の「同じPCならパスワード不要」が有効なら、省ける（セクション3）。

※1 `GKILL_PASSWORD_SHA256` と `GKILL_PASSWORD` はどちらか一方を指定。SHA256版を推奨。平文の `GKILL_PASSWORD` は環境変数からだけ受け、設定ファイルには置かない。

### 設定ファイル

環境変数の代わりに `$GKILL_HOME/configs/gkill_mcp.json` にも書ける（初回起動時にデフォルト値で自動生成。既存のファイルは書き換えない）。優先順位はフラグ（`--transport`、親の `--log`）> 環境変数 > ファイル > デフォルト値。`--config <path>` で場所を変えられる。

```jsonc
{
  "gkill": { "base_url": "http://127.0.0.1:9999", "insecure": false, "locale": "ja",
             "fetch_timeout_ms": 120000, "user": "", "password_sha256": "", "session_id": "" },
  "log_level": "access", "max_file_bytes": 8388608, "file_link_ttl_ms": 3600000,
  "transport": "stdio", "bind_addr": "127.0.0.1",
  "servers": { "read": { "port": 8808, "oauth_issuer": "" },
               "write": { "port": 8809, "oauth_issuer": "" },
               "readwrite": { "port": 8810, "oauth_issuer": "" } }
}
```

### ファイルアクセス

| 変数名 | 必須 | デフォルト | 説明 |
|---|---|---|---|
| `GKILL_MCP_MAX_FILE_BYTES` | いいえ | `8388608`（8MB） | `get_idf_file` がbase64で返すファイルサイズの上限（`constants.go`）。`gkill_get_skill` に `path` を渡してスキルのファイルを読むときも同じ上限が適用され、超えたファイルは中身を省いて返す（`content_omitted:true`。`skill_handlers.go`） |
| `GKILL_MCP_FILE_LINK_TTL_MS` | いいえ | `3600000`（1時間） | HTTPモードで発行するファイルURLトークンの有効期限（`file_link_store.go`） |

### トランスポート（HTTP モード用）

| 変数名 | 必須 | デフォルト | 説明 |
|---|---|---|---|
| `MCP_TRANSPORT` | いいえ | `stdio` | `stdio` または `http` |
| `MCP_PORT` | いいえ | サーバーごとに異なる（Read `8808` / Write `8809` / ReadWrite `8810`） | HTTPサーバーのポート番号 |
| `MCP_OAUTH_ISSUER` | HTTP時はい | `http://localhost:<port>` | OAuthメタデータのissuer URL。リモート接続時はクライアントがアクセス可能な公開URLを指定 |
| `MCP_BIND_ADDR` | いいえ | `127.0.0.1` | 待ち受けアドレス。LAN の他の端末から直に使うときだけ `0.0.0.0` などを明示する（2026-12-15 までデフォルトは `0.0.0.0`。既にある設定ファイルの `bind_addr` は書き換えない。ループバック以外で待ち受けると、起動時に警告が1行出る） |

### ログ

| 変数名 | デフォルト | 説明 |
|---|---|---|
| `MCP_LOG` | `access` | ログレベル（`none`, `error`, `warn`, `info`, `access`, `debug`, `trace`, `trace_sql`。gkill_server の `--log` と同じ値で、`--log` を明示するとそちらが優先。未知の値は起動を止める） |

ログは `$GKILL_HOME/logs/gkill_mcp_<kind>.log`（全レベル統合）と `gkill_mcp_<kind>_{error,warn,info,access,debug,trace,trace_sql}.log`（レベル別）に出る。stdio モードでは stdout が JSON-RPC の専用チャネルなので、ログが stdout に出ることは無い。

---

## 12. MCPサーバー種別の選び方

gkillは3種類のMCPサーバーを提供しています。用途に応じて選んでください。

| サーバー | 起動コマンド | ツール数 | npm スクリプト（別名） | 用途 |
|---|---|---|---|---|
| **Read専用** | `gkill_server mcp --kind read` | 15 | `mcp_read` / `mcp_read_http` | 閲覧のみ。データを変更したくない場合 |
| **Write専用** | `gkill_server mcp --kind write` | 41 | `mcp_write` / `mcp_write_http` | 書き込み中心。Read便利ツール9つ付属 |
| **Read/Write統合** | `gkill_server mcp --kind readwrite` | 46 | `mcp_readwrite` / `mcp_readwrite_http` | 全機能。迷ったらこれ |

使い方の詳細（検索条件の意味・ページング・タスクが何行に分かれて返るか・ファイルの読み方・設定ツリーの説明欄・スキルの書式と書き方など）は
どのサーバーにもある `gkill_get_mcp_help` が topic ごとに返します（スキルは `skills` topic）。ツール一覧の説明文は要約なので、
AI が迷ったらまずこれを読ませてください。利用者が AI 向けに書いたスキル（手順書。`$GKILL_HOME/skills/<user_id>/<name>/` の SKILL.md と付属ファイル）は、一覧と読み取り（`gkill_get_skill_list` / `gkill_get_skill`）がどのサーバーにも入っており、作成と更新（`gkill_add_skill` / `gkill_update_skill`）は Write専用と Read/Write統合にあります。スキルの削除とバイナリファイルの追加は利用者が設定画面から行います（AI から消す手段は無く、反映はすぐで履歴も残らないので、AI には内容を合意してから書かせてください）。プラグイン一覧を返す `gkill_get_plugin_list` はどのサーバーにも入っています（読み取り専用）。プラグインが入れてくれた記録（Claude Code / Claude.ai / ChatGPT の会話ログ等）の本文は、`gkill_get_kyous` に `include_plugin_content:true` を渡すと検索結果にそのまま埋め込まれます（Write専用サーバーには `gkill_get_kyous` が無いので本文は読めません）。詳細は [`src/server/gkill/mcp/README.md`](../../src/server/gkill/mcp/README.md) を参照。

### スキルの自動配信（Skills 拡張）

gkill の MCP は、MCP の Skills 拡張（`io.modelcontextprotocol/skills`）でもスキルを配ります。対応クライアントでは、AI がツールを呼ばなくても、
gkill のスキルがアプリのスキルとして並びます。gkill の側に設定はありません（3種類のサーバーのどれでも、stdio でも HTTP でも同じです）。

| クライアント | 対応（2026-12 の公開資料の時点） |
|---|---|
| Claude（claude.ai のコネクタ） | 公開ベータ。組織のプランでは管理者の有効化が要る |
| Claude Code | 公開ベータ（v2.1.331 以降） |
| VS Code（GitHub Copilot） | 1.147 以降でデフォルトで有効 |
| ChatGPT / Codex | 未対応。今までどおり `gkill_get_skill_list` / `gkill_get_skill` で読む |

- 2種類のサーバー（Read専用と Read/Write統合など）を両方つなぐと、同じスキルがサーバーの名前違いで2つ並びます。
- 並ばないスキルがあるときは、MCP のログの `skill_not_served` に理由が出ます（`SKILL.md` が読めない、`name` がフォルダ名と違う、512 ファイルか 16 MiB を超えている、など）。
- 対応クライアントは新しいバージョンのプロトコル（`2026-07-28`）で話し、ほかのクライアントは今までのバージョン（`2024-11-05`）のまま同じ接続先につながります（[ADR-0640](../adr/0640-serve-skills-over-mcp-skills-extension.md)）。

### デフォルトポート

| サーバー | stdio | HTTPデフォルトポート |
|---|---|---|
| Read | — | 8808 |
| Write | — | 8809 |
| ReadWrite | — | 8810 |

### 推奨

- **個人利用**: Read/Write統合サーバー1つで十分です
- **共有環境**: Read専用を公開し、Write専用は管理者のみアクセス可能にすると安全です
- **Claude.ai + Claude Code 併用**: HTTP方式（Claude.ai用）とstdio方式（Claude Code用）を別々に起動できます。同じgkill_serverに対して複数のMCPサーバーを同時に起動しても問題ありません

---

## 付録: 設定例まとめ

### 最小構成（ローカル / Claude Desktop / Read/Write統合）

```json
{
  "mcpServers": {
    "gkill-readwrite": {
      "command": "gkill_server",
      "args": ["mcp", "--kind", "readwrite"],
      "env": {
        "GKILL_BASE_URL": "http://127.0.0.1:9999",
        "GKILL_USER": "admin",
        "GKILL_PASSWORD_SHA256": "<設定したパスワードのSHA256ハッシュ>"
      }
    }
  }
}
```

### フル構成（TLS + プロキシ除外 / Claude Desktop）

```json
{
  "mcpServers": {
    "gkill-readwrite": {
      "command": "gkill_server",
      "args": ["mcp", "--kind", "readwrite"],
      "env": {
        "GKILL_BASE_URL": "https://192.168.x.x:9999",
        "GKILL_USER": "admin",
        "GKILL_PASSWORD_SHA256": "<SHA256ハッシュ>",
        "GKILL_LOCALE": "ja",
        "GKILL_INSECURE": "true",
        "NO_PROXY": "192.168.x.x,localhost,127.0.0.1",
        "HTTP_PROXY": "",
        "HTTPS_PROXY": "",
        "ALL_PROXY": ""
      }
    }
  }
}
```

### HTTP方式起動コマンド（Claude.ai 用 / Bash）

```bash
GKILL_BASE_URL="http://127.0.0.1:9999" \
GKILL_USER="admin" \
GKILL_PASSWORD_SHA256="<SHA256ハッシュ>" \
MCP_PORT="8810" \
MCP_OAUTH_ISSUER="https://mcp.example.com" \
gkill_server mcp --kind readwrite --transport http
```
