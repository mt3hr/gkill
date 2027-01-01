# 言語・プロセス境界の対応表

gkill では、制御やデータが**言語やプロセスの境目を越えるところ**を、呼び出しグラフではたどれない。
画面の TypeScript が Go のハンドラを呼ぶとき、両者をつないでいるのは `"/api/add_kmemo"` という**文字列だけ**で、
CodeGraph や Graphify のような「関数から関数への呼び出し」を集めた道具には、その先が見えない
（`graphify path "GkillAPI" "HandleGetKyous()"` は「経路なし」になる）。

この資料は、そういう**文字列だけでつながっている箇所を1か所に集めた対応表**である。

- **深さは境目まで。** 境目の手前と向こう（どの画面がそのメソッドを呼ぶか、ハンドラの中で何が起きるか）は、同じ言語の中なので
  CodeGraph（`codegraph explore "<名前>"`）でたどれる。ここには境目をまたぐ1歩だけを書く。
- **表は手書きで、`npm run verify_docs` がコードと比較する**（`src/tools/verify_docs.mjs` の `checkCrossBoundaryDoc`）。
  ルートや呼び出し先が増減すると、どの表のどの行が足りないかをエラーで教える（Web → Go の表は貼ればそのまま通る1行を出す）。
  表をコードから生成しない理由は [ADR-0709](../adr/0709-api-route-table-single-source.md) と同じ（生成は却下し、ソースをスキャンして比較する方法を採った）。
- 各項目の意味や流れの詳細は既存の資料が持つ。API の各フィールドは [api-endpoints.md](api-endpoints.md)、処理の流れは
  [sequence-diagrams.md](sequence-diagrams.md) と [scenario.md](scenario.md)、プラグインの詳細は [plugin-system.md](plugin-system.md)。

## 0. 読み方と凡例

- 表は `<!-- BOUNDARY-TABLE:<名前>:BEGIN -->` 〜 `END` のコメントで囲んである（検査がこの範囲を読む）。1列目のバッククォート内がキー。
  表の直後の `|` で始まらない行は注記。
- **※** … 命名規則から外れている箇所。規則は「`/api/xxx` ↔ `handle_xxx.go` ↔ `HandleXxx` ↔ TS の `xxx()` ↔ `UsecaseCtx.Xxx` ↔
  `XxxRequest` / `XxxResponse`」。**※ は外れているときだけ付く**（付け忘れも付けすぎも検査がエラーにする）ので、※ を追えば名前のずれを全部見つけられる。
- **— 非Web** … Web クライアントにアドレスが無いルート（MCP か CLI だけが呼び出す）。
- **— アドレスのみ** … GkillAPI にアドレスはあるが、`gkill_fetch` で呼び出すメソッドが無いもの（括弧内に使い道）。
- **直接** … ハンドラが usecase を通らず、DAO・リポジトリ・パッケージを直接使う。バッククォート内の文字列はハンドラ本体に実在する（検査される）。
- **他経路** … Web の GkillAPI 以外にそのパスを呼び出す（または横取りする）もの。`SW`＝Service Worker、`MCP`、`CLI`、`Wear`＝スマホ側 companion、
  `配信HTML`＝Go が配る HTML の中のスクリプト。
- **TS 型** … Go と同じ型名なら `=`。
- MCP の表（§4）は、ツール全体と「MCP が呼び出す /api の全体」の一致を検査する。**ツール1つ1つとパスの対応までは検査しない**（呼び出しグラフが要るため）。

## 1. 境界の全体図

```mermaid
flowchart LR
  Vue["Vue の画面<br/>gkill-api.ts"] -- "§2 HTTP /api" --> API["gkill_server<br/>gkill_server_api_address.go / serve.go"]
  SW["serviceWorker.ts"] -- "§3 横取り・share-target" --> API
  Vue -. "§9 postMessage" .- PIF["プラグインの iframe"]
  API --> UC["usecase"]
  API -- "§8 stdio の NDJSON" --> PLG["プラグイン<br/>sdk.go"]
  MCP["gkill_server mcp<br/>gkill_client.go"] -- "§4 HTTP /api" --> API
  CLI["CLI<br/>common.go / add_tag.go"] -- "§7 HTTP /api" --> API
  CLI -- "§8 --gkill-build-cache" --> PLG
  APK["Android<br/>MainActivity.kt"] -- "§5 子プロセス＋起動行" --> API
  Watch["ウォッチ<br/>GkillWearClient.kt"] -- "§6 Data Layer" --> Comp["スマホ側 companion<br/>WearRequestHandler.kt"]
  Comp -- "§6 HTTP /api" --> API
  API -- "§10 子プロセス" --> FF["ffmpeg / ffprobe / vips"]
```

## 2. Web クライアント → Go（HTTP /api、全111ルート）

### 2.1 対応表

ルート表（`src/server/gkill/api/gkill_server_api/gkill_server_api_address.go` の `apiRoutes()`）と同じ並びで、1ルート1行。
TS 側はすべて `src/client/classes/api/gkill-api.ts` の `GkillAPI`、Go 側はすべて `src/server/gkill/api/gkill_server_api/` の中。
要求/応答の型は Go が `src/server/gkill/api/req_res/`、TS が `src/client/classes/api/req_res/`（ファイル名は snake_case ↔ kebab-case）。

<!-- BOUNDARY-TABLE:web-routes:BEGIN -->
| パス | M | 認証 | TS（GkillAPI） | 他経路 | Go ハンドラ | 実装ファイル | 委譲先 | Go 型（req / res） | TS 型 |
|---|---|---|---|---|---|---|---|---|---|
| `/api/login` | POST | authNone | `login()` | MCP Wear | `HandleLogin` | handle_login.go | 直接: `ConfigDAOs.AccountDAO` / `issueLoginSession`（セッションの発行。自動ログインと共有） | LoginRequest / LoginResponse | = |
| `/api/local_auto_login` | POST | authNone | `local_auto_login()` | — | `HandleLocalAutoLogin` | handle_local_auto_login.go | 直接: `ConfigDAOs.AccountDAO` / `issueLoginSession`（同じ PC からだけ。許可のフラグが付いた一般の利用者がちょうど1人のとき。ADR-0715） | LocalAutoLoginRequest / LocalAutoLoginResponse | = |
| `/api/logout` | POST | authNone | `logout()` | — | `HandleLogout` | handle_logout.go | 直接: `getAccountFromSessionID` / `ConfigDAOs.LoginSessionDAO` / `GkillDAOManager.CloseUserRepositories` | LogoutRequest / LogoutResponse | = |
| `/api/reset_password` | POST | authNone | `reset_password()` | — | `HandleResetPassword` | handle_reset_password.go | 直接: `ConfigDAOs.AccountDAO`（リセット用トークンの発行） | ResetPasswordRequest / ResetPasswordResponse | = |
| `/api/set_new_password` | POST | authNone | `set_new_password()` | CLI | `HandleSetNewPassword` | handle_set_new_password.go | 直接: `ConfigDAOs.AccountDAO` / `ConfigDAOs.LoginSessionDAO`（全セッション失効） | SetNewPasswordRequest / SetNewPasswordResponse | = |
| `/api/get_shared_kyous` | POST | authNone | `get_shared_kyous()` | — | `HandleGetSharedKyous` | handle_get_shared_kyous.go | 直接: `ConfigDAOs.ShareKyouInfoDAO` / `collectKyouBundle`（共有者の rep を型別に読む。「HTML で出力」と同じ収集） | GetSharedKyousRequest / GetSharedKyousResponse | = |
| `/api/urlog_bookmarklet` | POST | authNone | — アドレスのみ（Go が配る HTML の inline script が呼び出す） | 配信HTML | `HandleURLogBookmarkletAddress` | handle_urlog_bookmarklet_address.go ※ | 直接: `repositories.WriteURLogRep` / `repositories.WriteThroughURLogCache` / `g.sendWebPushToTarget` | URLogBookmarkletRequest / — ※ | — |
| `/api/urlog_bookmarklet_page` | GET | authNone | — アドレスのみ（`use-application-config-view.ts` がブックマークレットの URL に使う） | — | `HandleURLogBookmarkletPage` | handle_urlog_bookmarklet_page.go | 直接: `urlogBookmarkletPageHTML`（HTML を返すだけ） | — / — ※ | — |
| `/api/get_kyous_mcp` | POST | authNone | `get_kyous_mcp()` | MCP | `HandleGetKyousMCP` | handle_get_kyous_mcp.go | 直接: `g.FindFilter.FindKyous`（usecase の GetKyous は通らない）。Web は rykv の件数カレンダーの「カレンダー表示」が型別ペイロードをまとめて引くのに使う | GetKyousMCPRequest / GetKyousMCPResponse | = |
| `/api/get_rep_infos_mcp` | POST | authNone | — 非Web | MCP | `HandleGetRepInfosMCP` | handle_get_rep_infos_mcp.go | 直接: `repositories.WriteTargetRepNames` と各 rep 群 | GetRepInfosMCPRequest / GetRepInfosMCPResponse | — |
| `/api/upload_files` | POST | authNone | `upload_files()` | MCP | `HandleUploadFiles` | handle_upload_files.go | 直接: `repositories.IDFKyouReps` / `repositories.WriteThroughIDFKyouCache` | UploadFilesRequest / UploadFilesResponse | = |
| `/api/upload_gpslog_files` | POST | authNone | `upload_gpslog_files()` | — | `HandleUploadGPSLogFiles` | handle_upload_gps_log_files.go ※ | 直接: `repositories.GPSLogReps` / `g.generateGPXFileContent` | UploadGPSLogFilesRequest / UploadGPSLogFilesResponse | = |
| `/api/upload_skill` | POST | authNone | `upload_skill()` | — | `HandleUploadSkill` | handle_upload_skill.go | 直接: `GkillDAOManager.SkillStore` | UploadSkillRequest / UploadSkillResponse | = |
| `/api/browse_zip_contents` | POST | authNone | `browse_zip_contents()` | — | `HandleBrowseZipContents` | handle_browse_zip_contents.go | 直接: `GkillDAOManager.GetRepositories`（ZIP を zip_cache へ展開） | BrowseZipContentsRequest / BrowseZipContentsResponse | = |
| `/api/get_idf_kyou_by_relative_path` | POST | authNone | `get_idf_kyou_by_relative_path()` | — | `HandleGetIDFKyouByRelativePath` | handle_get_idf_kyou_by_relative_path.go | 直接: `repositories.IDFKyouReps` | GetIDFKyouByRelativePathRequest / GetIDFKyouByRelativePathResponse | = |
| `/api/get_application_config` | POST | authSession | `get_application_config()` | SW MCP Wear | `HandleGetApplicationConfig` | handle_get_application_config.go | 直接: `ConfigDAOs.ApplicationConfigDAO` | GetApplicationConfigRequest / GetApplicationConfigResponse | = |
| `/api/get_server_configs` | POST | authSession | `get_server_configs()` | CLI | `HandleGetServerConfigs` | handle_get_server_configs.go | 直接: `ConfigDAOs.ServerConfigDAO` / `ConfigDAOs.AccountDAO` / `ConfigDAOs.RepositoryDAO` | GetServerConfigsRequest / GetServerConfigsResponse | = |
| `/api/update_application_config` | POST | authSession | `update_application_config()` | — | `HandleUpdateApplicationConfig` | handle_update_application_config.go | 直接: `ConfigDAOs.ApplicationConfigDAO` | UpdateApplicationConfigRequest / UpdateApplicationConfigResponse | = |
| `/api/update_account_status` | POST | authSession | `update_account_status()` | — | `HandleUpdateAccountStatus` | handle_update_account_status.go | 直接: `ConfigDAOs.AccountDAO` | UpdateAccountStatusRequest / UpdateAccountStatusResponse | = |
| `/api/update_account_passwordless_local_login` | POST | authSession | `update_account_passwordless_local_login()` | CLI | `HandleUpdateAccountPasswordlessLocalLogin` | handle_update_account_passwordless_local_login.go | 直接: `ConfigDAOs.AccountDAO`（許可のフラグだけを書き換える。管理者だけ） | UpdateAccountPasswordlessLocalLoginRequest / UpdateAccountPasswordlessLocalLoginResponse | = |
| `/api/update_user_reps` | POST | authSession | `update_user_reps()` | — | `HandleUpdateUserReps` | handle_update_user_reps.go | 直接: `ConfigDAOs.RepositoryDAO` | UpdateUserRepsRequest / UpdateUserRepsResponse | = |
| `/api/update_server_configs` | POST | authSession | `update_server_config()` ※ `update_server_configs_address` | — | `HandleUpdateServerConfigs` | handle_update_server_configs.go | 直接: `ConfigDAOs.ServerConfigDAO` / `g.ShutdownHTTPServer`（保存後にサーバを作り直す） | UpdateServerConfigsRequest / UpdateServerConfigsResponse | = |
| `/api/add_user` | POST | authSession | `add_account()` ※ | CLI | `HandleAddAccount` | handle_add_account.go ※ | 直接: `ConfigDAOs.AccountDAO` / `g.initializeNewUserReps` | AddAccountRequest / AddAccountResponse | = |
| `/api/generate_tls_file` | POST | authSession | `generate_tls_file()` | — | `HandleGenerateTLSFile` | handle_generate_tls_file.go | 直接: `g.getTLSFileNames`（自己署名証明書を書き出す） | GenerateTLSFileRequest / GenerateTLSFileResponse | = |
| `/api/get_gkill_notification_public_key` | POST | authSession | `get_gkill_notification_public_key()` | — | `HandleGetGkillNotificationPublicKey` | handle_get_gkill_notification_public_key.go | 直接: `ConfigDAOs.ServerConfigDAO`（VAPID 公開鍵） | GetGkillNotificationPublicKeyRequest / GetGkillNotificationPublicKeyResponse | = |
| `/api/register_gkill_notification` | POST | authSession | `register_gkill_notification()` | — | `HandleRegisterGkillNotification` | handle_register_gkill_notification.go | 直接: `ConfigDAOs.GkillNotificationTargetDAO` | RegisterGkillNotificationRequest / RegisterGkillNotificationResponse | = |
| `/api/open_directory` | POST | authSession | `open_directory()` | — | `HandleOpenDirectory` | handle_open_directory.go | 直接: `newOpenCommand`（サーバ設定のコマンドを先に空白で分けてから名前を入れて起動する。open_command_exec.go） | OpenDirectoryRequest / OpenDirectoryResponse | = |
| `/api/open_file` | POST | authSession | `open_file()` | — | `HandleOpenFile` | handle_open_file.go | 直接: `newOpenCommand`（サーバ設定のコマンドを先に空白で分けてから名前を入れて起動する。open_command_exec.go） | OpenFileRequest / OpenFileResponse | = |
| `/api/reload_repositories` | POST | authSession | `reload_repositories()` | — | `HandleReloadRepositories` | handle_reload_repositories.go | 直接: `GkillDAOManager.CloseUserRepositories` | ReloadRepositoriesRequest / ReloadRepositoriesResponse | = |
| `/api/get_updated_datas_by_time` | POST | authSession | `get_updated_datas_by_time()` | — | `HandleGetUpdatedDatasByTime` | handle_get_updated_datas_by_time.go | 直接: `repositories.LatestDataRepositoryAddressDAO` | GetUpdatedDatasByTimeRequest / GetUpdatedDatasByTimeResponse | = |
| `/api/update_cache` | POST | authSession | — 非Web | CLI | `HandleUpdateCache` | handle_update_cache.go | 直接: `repositories.UpdateCache` | UpdateCacheRequest / UpdateCacheResponse | — |
| `/api/get_plugin_list` | POST | authSession | `get_plugin_list()` | MCP | `HandleGetPluginList` | handle_get_plugin_list.go | 直接: `GetPluginManager` | GetPluginListRequest / GetPluginListResponse | = |
| `/api/get_plugin_content_html` | POST | authSession | `get_plugin_content_html()` | SW MCP CLI | `HandleGetPluginContentHTML` | handle_get_plugin_content_html.go | 直接: `GetPluginManager` / `g.pluginContentHTMLCacheOf`（§8 の get_content_html） | GetPluginContentHTMLRequest / GetPluginContentHTMLResponse | = |
| `/api/parse_kftl_text` | POST | authSession | `parse_kftl_text()` | — | `HandleParseKFTLText` | handle_parse_kftl_text.go | 直接: `kftl.KFTLStatement`（解析だけ。書かない） | ParseKFTLTextRequest / ParseKFTLTextResponse | = |
| `/api/get_plugin_config_html` | POST | authSession | `get_plugin_config_html()` | — | `HandleGetPluginConfigHTML` | handle_get_plugin_config_html.go | 直接: `GetPluginManager`（§8 の get_config_html） | GetPluginConfigHTMLRequest / GetPluginConfigHTMLResponse | = |
| `/api/post_plugin_config` | POST | authSession | `post_plugin_config()` | — | `HandlePostPluginConfig` | handle_post_plugin_config.go | 直接: `GetPluginManager` / `g.pluginContentHTMLCacheOf`（§8 の post_config） | PostPluginConfigRequest / PostPluginConfigResponse | = |
| `/api/get_skill_list` | POST | authSession | `get_skill_list()` | MCP | `HandleGetSkillList` | handle_get_skill_list.go | 直接: `GkillDAOManager.SkillStore` | GetSkillListRequest / GetSkillListResponse | = |
| `/api/get_skill` | POST | authSession | `get_skill()` | MCP | `HandleGetSkill` | handle_get_skill.go | 直接: `GkillDAOManager.SkillStore` | GetSkillRequest / GetSkillResponse | = |
| `/api/download_skill` | POST | authSession | `download_skill()` | — | `HandleDownloadSkill` | handle_download_skill.go | 直接: `GkillDAOManager.SkillStore` | DownloadSkillRequest / DownloadSkillResponse | = |
| `/api/write_skill_file` | POST | authSession | — 非Web | MCP | `HandleWriteSkillFile` | handle_write_skill_file.go | 直接: `GkillDAOManager.SkillStore` | WriteSkillFileRequest / WriteSkillFileResponse | — |
| `/api/delete_skill` | POST | authSession | `delete_skill()` | MCP | `HandleDeleteSkill` | handle_delete_skill.go | 直接: `GkillDAOManager.SkillStore` | DeleteSkillRequest / DeleteSkillResponse | = |
| `/api/add_tag` | POST | authSessionRepos | `add_tag()` | MCP CLI | `HandleAddTag` | handle_add_tag.go | `UsecaseCtx.AddTag` | AddTagRequest / AddTagResponse | = |
| `/api/add_text` | POST | authSessionRepos | `add_text()` | MCP | `HandleAddText` | handle_add_text.go | `UsecaseCtx.AddText` | AddTextRequest / AddTextResponse | = |
| `/api/add_gkill_notification` | POST | authSessionRepos | `add_notification()` ※ | MCP | `HandleAddNotification` | handle_add_notification.go ※ | `UsecaseCtx.AddNotification` | AddNotificationRequest / AddNotificationResponse | = |
| `/api/add_kmemo` | POST | authSessionRepos | `add_kmemo()` | SW MCP | `HandleAddKmemo` | handle_add_kmemo.go | `UsecaseCtx.AddKmemo` | AddKmemoRequest / AddKmemoResponse | = |
| `/api/add_kc` | POST | authSessionRepos | `add_kc()` | MCP | `HandleAddKC` | handle_add_kc.go | `UsecaseCtx.AddKC` | AddKCRequest / AddKCResponse | = |
| `/api/add_urlog` | POST | authSessionRepos | `add_urlog()` | SW MCP | `HandleAddURLog` | handle_add_urlog.go | `UsecaseCtx.AddURLog` | AddURLogRequest / AddURLogResponse | = |
| `/api/add_nlog` | POST | authSessionRepos | `add_nlog()` | MCP | `HandleAddNlog` | handle_add_nlog.go | `UsecaseCtx.AddNlog` | AddNlogRequest / AddNlogResponse | = |
| `/api/add_timeis` | POST | authSessionRepos | `add_timeis()` | MCP | `HandleAddTimeis` | handle_add_timeis.go | `UsecaseCtx.AddTimeIs` ※ | AddTimeIsRequest / AddTimeIsResponse ※ | AddTimeisRequest / AddTimeisResponse |
| `/api/add_mi` | POST | authSessionRepos | `add_mi()` | MCP | `HandleAddMi` | handle_add_mi.go | `UsecaseCtx.AddMi` | AddMiRequest / AddMiResponse | = |
| `/api/add_lantana` | POST | authSessionRepos | `add_lantana()` | MCP | `HandleAddLantana` | handle_add_lantana.go | `UsecaseCtx.AddLantana` | AddLantanaRequest / AddLantanaResponse | = |
| `/api/add_rekyou` | POST | authSessionRepos | `add_rekyou()` | MCP | `HandleAddRekyou` | handle_add_rekyou.go | `UsecaseCtx.AddReKyou` ※ | AddReKyouRequest / AddReKyouResponse ※ | = |
| `/api/add_mirekyou` | POST | authSessionRepos | `add_mirekyou()` | MCP | `HandleAddMiReKyou` | handle_add_mirekyou.go | `UsecaseCtx.AddMiReKyou` | AddMiReKyouRequest / AddMiReKyouResponse | = |
| `/api/update_tag` | POST | authSessionRepos | `update_tag()` | MCP | `HandleUpdateTag` | handle_update_tag.go | `UsecaseCtx.UpdateTag` | UpdateTagRequest / UpdateTagResponse | = |
| `/api/update_text` | POST | authSessionRepos | `update_text()` | MCP | `HandleUpdateText` | handle_update_text.go | `UsecaseCtx.UpdateText` | UpdateTextRequest / UpdateTextResponse | = |
| `/api/update_gkill_notification` | POST | authSessionRepos | `update_notification()` ※ | MCP | `HandleUpdateNotification` | handle_update_notification.go ※ | `UsecaseCtx.UpdateNotification` | UpdateNotificationRequest / UpdateNotificationResponse | = |
| `/api/update_kmemo` | POST | authSessionRepos | `update_kmemo()` | MCP | `HandleUpdateKmemo` | handle_update_kmemo.go | `UsecaseCtx.UpdateKmemo` | UpdateKmemoRequest / UpdateKmemoResponse | = |
| `/api/update_kc` | POST | authSessionRepos | `update_kc()` | MCP | `HandleUpdateKC` | handle_update_kc.go | `UsecaseCtx.UpdateKC` | UpdateKCRequest / UpdateKCResponse | = |
| `/api/update_urlog` | POST | authSessionRepos | `update_urlog()` | MCP | `HandleUpdateURLog` | handle_update_urlog.go | `UsecaseCtx.UpdateURLog` | UpdateURLogRequest / UpdateURLogResponse | = |
| `/api/update_nlog` | POST | authSessionRepos | `update_nlog()` | MCP | `HandleUpdateNlog` | handle_update_nlog.go | `UsecaseCtx.UpdateNlog` | UpdateNlogRequest / UpdateNlogResponse | = |
| `/api/update_timeis` | POST | authSessionRepos | `update_timeis()` | MCP Wear | `HandleUpdateTimeis` | handle_update_timeis.go | `UsecaseCtx.UpdateTimeIs` ※ | UpdateTimeisRequest / UpdateTimeisResponse | = |
| `/api/update_lantana` | POST | authSessionRepos | `update_lantana()` | MCP | `HandleUpdateLantana` | handle_update_lantana.go | `UsecaseCtx.UpdateLantana` | UpdateLantanaRequest / UpdateLantanaResponse | = |
| `/api/update_idf_kyou` | POST | authSessionRepos | `update_idf_kyou()` | MCP | `HandleUpdateIDFKyou` | handle_update_idf_kyou.go | `UsecaseCtx.UpdateIDFKyou` | UpdateIDFKyouRequest / UpdateIDFKyouResponse | = |
| `/api/update_mi` | POST | authSessionRepos | `update_mi()` | MCP | `HandleUpdateMi` | handle_update_mi.go | `UsecaseCtx.UpdateMi` | UpdateMiRequest / UpdateMiResponse | = |
| `/api/update_rekyou` | POST | authSessionRepos | `update_rekyou()` | MCP | `HandleUpdateRekyou` | handle_update_rekyou.go | `UsecaseCtx.UpdateReKyou` ※ | UpdateReKyouRequest / UpdateReKyouResponse ※ | = |
| `/api/update_mirekyou` | POST | authSessionRepos | `update_mirekyou()` | MCP | `HandleUpdateMiReKyou` | handle_update_mirekyou.go | `UsecaseCtx.UpdateMiReKyou` | UpdateMiReKyouRequest / UpdateMiReKyouResponse | = |
| `/api/get_kyous` | POST | authSessionRepos | `get_kyous()` | CLI Wear | `HandleGetKyous` | handle_get_kyous.go | `UsecaseCtx.GetKyous` | GetKyousRequest / GetKyousResponse | = |
| `/api/get_kyou` | POST | authSessionRepos | `get_kyou()` | SW | `HandleGetKyou` | handle_get_kyou.go | `UsecaseCtx.GetKyouHistories` ※ | GetKyouRequest / GetKyouResponse | = |
| `/api/get_kmemo` | POST | authSessionRepos | `get_kmemo()` | SW MCP | `HandleGetKmemo` | handle_get_kmemo.go | `UsecaseCtx.GetKmemoHistories` ※ | GetKmemoRequest / GetKmemoResponse | = |
| `/api/get_kc` | POST | authSessionRepos | `get_kc()` | SW MCP | `HandleGetKC` | handle_get_kc.go | `UsecaseCtx.GetKCHistories` ※ | GetKCRequest / GetKCResponse | = |
| `/api/get_urlog` | POST | authSessionRepos | `get_urlog()` | SW MCP | `HandleGetURLog` | handle_get_urlog.go | `UsecaseCtx.GetURLogHistories` ※ | GetURLogRequest / GetURLogResponse | = |
| `/api/get_nlog` | POST | authSessionRepos | `get_nlog()` | SW MCP | `HandleGetNlog` | handle_get_nlog.go | `UsecaseCtx.GetNlogHistories` ※ | GetNlogRequest / GetNlogResponse | = |
| `/api/get_timeis` | POST | authSessionRepos | `get_timeis()` | SW MCP Wear | `HandleGetTimeis` | handle_get_timeis.go | `UsecaseCtx.GetTimeIsHistories` ※ | GetTimeisRequest / GetTimeisResponse | = |
| `/api/get_mi` | POST | authSessionRepos | `get_mi()` | SW MCP | `HandleGetMi` | handle_get_mi.go | `UsecaseCtx.GetMiHistories` ※ | GetMiRequest / GetMiResponse | = |
| `/api/get_lantana` | POST | authSessionRepos | `get_lantana()` | SW MCP | `HandleGetLantana` | handle_get_lantana.go | `UsecaseCtx.GetLantanaHistories` ※ | GetLantanaRequest / GetLantanaResponse | = |
| `/api/get_rekyou` | POST | authSessionRepos | `get_rekyou()` | SW MCP | `HandleGetRekyou` | handle_get_rekyou.go | `UsecaseCtx.GetReKyouHistories` ※ | GetReKyouRequest / GetReKyouResponse ※ | = |
| `/api/get_mirekyou` | POST | authSessionRepos | `get_mirekyou()` | SW MCP | `HandleGetMiReKyou` | handle_get_mirekyou.go | `UsecaseCtx.GetMiReKyouHistories` ※ | GetMiReKyouRequest / GetMiReKyouResponse | = |
| `/api/get_rekyous_by_target_id` | POST | authSessionRepos | `get_rekyous_by_target_id()` | — | `HandleGetReKyousByTargetID` | handle_get_re_kyous_by_target_id.go ※ | `UsecaseCtx.GetReKyousByTargetID` | GetReKyousByTargetIDRequest / GetReKyousByTargetIDResponse | = |
| `/api/get_mirekyous_by_target_id` | POST | authSessionRepos | `get_mirekyous_by_target_id()` | — | `HandleGetMiReKyousByTargetID` | handle_get_mi_re_kyous_by_target_id.go ※ | `UsecaseCtx.GetMiReKyousByTargetID` | GetMiReKyousByTargetIDRequest / GetMiReKyousByTargetIDResponse | = |
| `/api/get_git_commit_log` | POST | authSessionRepos | `get_git_commit_log()` | SW | `HandleGetGitCommitLog` | handle_get_git_commit_log.go | `UsecaseCtx.GetGitCommitLog` | GetGitCommitLogRequest / GetGitCommitLogResponse | = |
| `/api/get_idf_kyou` | POST | authSessionRepos | `get_idf_kyou()` | SW MCP | `HandleGetIDFKyou` | handle_get_idf_kyou.go | `UsecaseCtx.GetIDFKyouHistories` ※ | GetIDFKyouRequest / GetIDFKyouResponse | = |
| `/api/get_mi_board_list` | POST | authSessionRepos | `get_mi_board_list()` | SW MCP | `HandleGetMiBoardList` | handle_get_mi_board_list.go | `UsecaseCtx.GetMiBoardList` | GetMiBoardRequest / GetMiBoardResponse ※ | = |
| `/api/get_all_tag_names` | POST | authSessionRepos | `get_all_tag_names()` | SW MCP | `HandleGetAllTagNames` | handle_get_all_tag_names.go | `UsecaseCtx.GetAllTagNames` | GetAllTagNamesRequest / GetAllTagNamesResponse | = |
| `/api/get_all_rep_names` | POST | authSessionRepos | `get_all_rep_names()` | SW MCP CLI | `HandleGetAllRepNames` | handle_get_all_rep_names.go | `UsecaseCtx.GetAllRepNames` | GetAllRepNamesRequest / GetAllRepNamesResponse | = |
| `/api/get_tags_by_id` | POST | authSessionRepos | `get_tags_by_target_id()` ※ | SW | `HandleGetTagsByTargetID` | handle_get_tags_by_target_id.go ※ | `UsecaseCtx.GetTagsByTargetID` | GetTagsByTargetIDRequest / GetTagsByTargetIDResponse | = |
| `/api/get_tag_histories_by_tag_id` | POST | authSessionRepos | `get_tag_histories_by_tag_id()` | MCP | `HandleGetTagHistoriesByTagID` | handle_get_tag_histories_by_tag_id.go | `UsecaseCtx.GetTagHistoriesByTagID` | GetTagHistoryByTagIDRequest / GetTagHistoryByTagIDResponse ※ | = |
| `/api/get_texts_by_id` | POST | authSessionRepos | `get_texts_by_target_id()` ※ | SW | `HandleGetTextsByTargetID` | handle_get_texts_by_target_id.go ※ | `UsecaseCtx.GetTextsByTargetID` | GetTextsByTargetIDRequest / GetTextsByTargetIDResponse | = |
| `/api/get_gkill_notifications_by_id` | POST | authSessionRepos | `get_notifications_by_target_id()` ※ | SW | `HandleGetNotificationsByTargetID` | handle_get_notifications_by_target_id.go ※ | `UsecaseCtx.GetNotificationsByTargetID` | GetNotificationsByTargetIDRequest / GetNotificationsByTargetIDResponse | = |
| `/api/get_text_histories_by_text_id` | POST | authSessionRepos | `get_text_history_by_text_id()` ※ `get_text_histories_by_text_id_address` | MCP | `HandleGetTextHistoriesByTextID` | handle_get_text_histories_by_text_id.go | `UsecaseCtx.GetTextHistoriesByTextID` | GetTextHistoryByTextIDRequest / GetTextHistoryByTextIDResponse ※ | = |
| `/api/get_gkill_notification_histories_by_notification_id` | POST | authSessionRepos | `get_notification_history_by_notification_id()` ※ `get_notification_histories_by_notification_id_address` | MCP | `HandleGetNotificationHistoriesByNotificationID` | handle_get_notification_histories_by_notification_id.go ※ | `UsecaseCtx.GetNotificationHistoriesByNotificationID` | GetNotificationHistoryByNotificationIDRequest / GetNotificationHistoryByNotificationIDResponse ※ | = |
| `/api/get_gps_log` | POST | authSessionRepos | `get_gps_log()` | MCP | `HandleGetGPSLog` | handle_get_gps_log.go | 直接: `repositories.GPSLogReps` | GetGPSLogRequest / GetGPSLogResponse | = |
| `/api/get_semantic_pending_texts` | POST | authSessionRepos | — 非Web | CLI | `HandleGetSemanticPendingTexts` | handle_get_semantic_pending_texts.go | 直接: `semantic_search.PendingTexts` | GetSemanticPendingTextsRequest / GetSemanticPendingTextsResponse | — |
| `/api/add_semantic_vectors` | POST | authSessionRepos | — 非Web | CLI | `HandleAddSemanticVectors` | handle_add_semantic_vectors.go | 直接: `semantic_search.AddVectors` | AddSemanticVectorsRequest / AddSemanticVectorsResponse | — |
| `/api/get_semantic_pending_files` | POST | authSessionRepos | — 非Web | CLI | `HandleGetSemanticPendingFiles` | handle_get_semantic_pending_files.go | 直接: `semantic_search.PendingFiles` | GetSemanticPendingFilesRequest / GetSemanticPendingFilesResponse | — |
| `/api/add_semantic_files` | POST | authSessionRepos | — 非Web | CLI | `HandleAddSemanticFiles` | handle_add_semantic_files.go | 直接: `semantic_search.AddFiles` | AddSemanticFilesRequest / AddSemanticFilesResponse | — |
| `/api/get_semantic_status` | POST | authSessionRepos | `get_semantic_status()` | — | `HandleGetSemanticStatus` | handle_get_semantic_status.go | 直接: `semantic_search.StatusOfUser` | GetSemanticStatusRequest / GetSemanticStatusResponse | = |
| `/api/get_related_kyous` | POST | authSessionRepos | — 非Web | MCP | `HandleGetRelatedKyous` | handle_get_related_kyous.go | 直接: `semantic_search.FindRelated` と周辺の記録の検索 | GetRelatedKyousRequest / GetRelatedKyousResponse | — |
| `/api/start_semantic_cache` | POST | authSession | `start_semantic_cache()` | — | `HandleStartSemanticCache` | handle_start_semantic_cache.go | 直接: `startSemanticCache`（子プロセスの起動） | StartSemanticCacheRequest / StartSemanticCacheResponse | = |
| `/api/stop_semantic_cache` | POST | authSession | `stop_semantic_cache()` | — | `HandleStopSemanticCache` | handle_stop_semantic_cache.go | 直接: `semantic_search.StopRuns` | StopSemanticCacheRequest / StopSemanticCacheResponse | = |
| `/api/report_semantic_cache_run` | POST | authSession | — 非Web | CLI | `HandleReportSemanticCacheRun` | handle_report_semantic_cache_run.go | 直接: `semantic_search.ReportRun` / `FinishRun` | ReportSemanticCacheRunRequest / ReportSemanticCacheRunResponse | — |
| `/api/add_share_kyou_list_info` | POST | authSessionRepos | `add_share_kyou_list_info()` | — | `HandleAddShareKyouListInfo` | handle_add_share_kyou_list_info.go | 直接: `ConfigDAOs.ShareKyouInfoDAO` | AddShareKyouListInfoRequest / AddShareKyouListInfoResponse | = |
| `/api/update_share_kyou_list_info` | POST | authSessionRepos | `update_share_kyou_list_info()` | — | `HandleUpdateShareKyouListInfo` | handle_update_share_kyou_list_info.go | 直接: `ConfigDAOs.ShareKyouInfoDAO` | UpdateShareKyouListInfoRequest / UpdateShareKyouListInfoResponse | = |
| `/api/get_share_kyou_list_infos` | POST | authSessionRepos | `get_share_kyou_list_infos()` | — | `HandleGetShareKyouListInfos` | handle_get_share_kyou_list_infos.go | 直接: `ConfigDAOs.ShareKyouInfoDAO` | GetShareKyouListInfosRequest / GetShareKyouListInfosResponse | = |
| `/api/delete_share_kyou_list_infos` | POST | authSessionRepos | `delete_share_kyou_list_infos()` | — | `HandleDeleteShareKyouListInfos` | handle_delete_share_kyou_list_infos.go | 直接: `ConfigDAOs.ShareKyouInfoDAO` | DeleteShareKyouListInfoRequest / DeleteShareKyouListInfosResponse ※ | DeleteShareKyouListInfosRequest / DeleteShareKyouListInfosResponse |
| `/api/get_repositories` | POST | authSessionRepos | `get_repositories()` | — | `HandleGetRepositories` | handle_get_repositories.go | 直接: `ConfigDAOs.RepositoryDAO` | GetRepositoriesRequest / GetRepositoriesResponse | = |
| `/api/commit_tx` | POST | authSessionRepos | `commit_tx()` | — | `HandleCommitTx` | handle_commit_tx.go | 直接: `repositories.CommitTx`（1つの SQLite トランザクション） | CommitTxRequest / CommitTxResponse | CommitTXRequest / CommitTXResponse |
| `/api/discard_tx` | POST | authSessionRepos | `discard_tx()` | — | `HandleDiscardTX` | handle_discard_tx.go | 直接: `repositories.DiscardTx` | DiscardTxRequest / DiscardTxResponse ※ | DiscardTXRequest / DiscardTXResponse |
| `/api/delete_kyou_cascade` | POST | authSessionRepos | `delete_kyou_cascade()` | MCP | `HandleDeleteKyouCascade` | handle_delete_kyou_cascade.go | `UsecaseCtx.DeleteKyouCascade` | DeleteKyouCascadeRequest / DeleteKyouCascadeResponse | = |
| `/api/get_delete_kyou_cascade_targets` | POST | authSessionRepos | `get_delete_kyou_cascade_targets()` | — | `HandleGetDeleteKyouCascadeTargets` | handle_get_delete_kyou_cascade_targets.go | `UsecaseCtx.FindDeleteKyouCascadeTargets` ※ | GetDeleteKyouCascadeTargetsRequest / GetDeleteKyouCascadeTargetsResponse | = |
| `/api/submit_kftl_text` | POST | authSessionRepos | `submit_kftl_text()` | MCP Wear | `HandleSubmitKFTLText` | handle_submit_kftl_text.go | 直接: `kftl.KFTLStatement` / `kftlIdempotencyStore`（再送の重複を防ぐキー） | SubmitKFTLTextRequest / SubmitKFTLTextResponse | = |
| `/api/export_kyou_html` | POST | authSessionRepos | `export_kyou_html()` | — | `HandleExportKyouHTML` | handle_export_kyou_html.go | 直接: `buildExportPayload`（列ごとに共有ページと同じ収集を通る） / `ConfigDAOs.ApplicationConfigDAO`（埋め込む設定。API キーは空文字にする） | ExportKyouHTMLRequest / ExportKyouHTMLResponse | = |
<!-- BOUNDARY-TABLE:web-routes:END -->

### 2.2 共有ページ（GkillAPIForSharedKyou）の振る舞い

共有リンクで開く画面は、`GkillAPI` を継承した `GkillAPIForSharedKyou`（同じ `gkill-api.ts`）を使う。上の表の TS メソッドは次のように振る舞いが変わる。

- **書き込み・認証・設定の書き換え**（add / update 系、login、サーバ設定、共有リストの操作など）は `not implements` を投げる。
- **読み取り**（種類ごとの取得、`get_kyous`、タグ・テキスト・通知、GPS ログ、アプリ設定など）は、最初に受け取った共有データの配列から返し、サーバへは行かない。
- `get_shared_kyous()` だけは親のメソッドを呼んでサーバへ行く（共有データそのものを取る）。
- 上書きしていないもの（通知の購読、ファイル・フォルダを開く、`reload_repositories`、`commit_tx` / `discard_tx`、KFTL、ZIP、IDF の相対パス、
  プラグイン、スキル）は親のまま、表のとおりサーバへ行く。

### 2.3 出力した HTML（GkillAPIForExportedKyou）の振る舞い

出力したファイルの中で動く画面は、`GkillAPIForSharedKyou` を継承した `GkillAPIForExportedKyou` を使う。
共有との違いは次のとおり。

- **通信は `gkill_fetch` の1点で止める。** `GkillAPI` の `gkill_fetch` を `protected` にして、出力用の派生が例外にする。
  メソッドを1本ずつ止める形に戻してはいけない —— 本体に API が増えたときに気づかないうちに止め忘れ、
  **オフラインの相手の手元でだけ正しく動かなくなる**（[ADR-0415](../adr/0415-exported-view-is-a-separate-flag.md)）。
- **読み取りは埋め込んだ JSON から返す。** 列は `query_id` で引く（サーバと通信しないので、
  列の条件は出力したときの文字列のまま使う）。
- **メディアは `resolve_media_url` が埋め込みの `data:` URI か同名フォルダの相対パスへ差し替える。**
  原寸のキーが埋め込まれていなければサムネイルのキーを代わりに使う（詳細とダイアログが原寸を引くため）。
- 唯一外へ出るのは地図で、地図そのものは Google から読み込む（閲覧者が自分の API キーを入れる導線がある）。

### 2.4 名前がずれる種類

表の ※ が基準。ここでは種類ごとに例を1つ2つだけ挙げる（全件の一覧は作らない。表とずれるので）。

- **パスとハンドラ・ファイル名**: `/api/add_user` → `HandleAddAccount`（handle_add_account.go）、`/api/get_tags_by_id` → `HandleGetTagsByTargetID`。
- **TS のメソッド名とフィールド名**: `get_text_history_by_text_id()` が `get_text_histories_by_text_id_address` を使う。`/api/add_user` の TS は `add_account()`。
- **usecase**: 1件の取得は `Get<型>Histories`（`/api/get_kmemo` → `UsecaseCtx.GetKmemoHistories`）。大文字小文字だけの違い（`HandleAddTimeis` → `UsecaseCtx.AddTimeIs`）。
- **型名**: TS の `CommitTXRequest` と Go の `CommitTxRequest`、TS の `AddTimeisRequest` と Go の `AddTimeIsRequest`。
- **要求/応答のファイルが対にならないもの**は §12。

## 3. ブラウザの中で GkillAPI を通らない経路

### 3.1 Service Worker

`src/client/serviceWorker.ts` は、画面の `fetch` を横取りしてキャッシュから返すほか、Web Share Target の受け取り先として自分で `/api` を呼び出す。
キャッシュのキーは Service Worker と画面側（delete-gkill-cache.ts）がそれぞれ文字列で組むので、片方だけ変えると古いキャッシュが返り続ける。

<!-- BOUNDARY-TABLE:service-worker:BEGIN -->
| パス | Service Worker の扱い | 備考 |
|---|---|---|
| `/api/get_kyou` `/api/get_kmemo` `/api/get_kc` `/api/get_urlog` `/api/get_nlog` `/api/get_timeis` `/api/get_mi` `/api/get_lantana` `/api/get_rekyou` `/api/get_mirekyou` `/api/get_git_commit_log` `/api/get_idf_kyou` `/api/get_tags_by_id` `/api/get_texts_by_id` `/api/get_gkill_notifications_by_id` | キャッシュ `gkill-post-kyou-cache`、キー `/cache/api/<型>/<id>`。`force_reget` ならキャッシュを見ずに取り直して入れ替える | 増やしたら delete-gkill-cache.ts の種類の一覧にも足す |
| `/api/get_plugin_content_html` | 同じキャッシュ、キー `/cache/api/plugin_content_html/<kyou_id>` | |
| `/api/get_all_rep_names` `/api/get_all_tag_names` `/api/get_mi_board_list` `/api/get_application_config` | キャッシュ `gkill-post-config-cache` | `/api/get_application_config` は share-target の保存でも自分で呼び出す |
| `/api/add_urlog` `/api/add_kmemo` | share-target（`/share-target` への POST）を受けて自分で `fetch` する。セッションは Cookie `gkill_session_id` | 保存後に `/saihate?...` へ 303。二重保存は share-target-dedup.ts の重複確認用の記録を見て、利用者への確認に切り替える |
<!-- BOUNDARY-TABLE:service-worker:END -->

### 3.2 /api 以外のサーバの経路

`src/server/gkill/api/gkill_server_api/serve.go` が `/api` の表とは別に登録する経路。画面のパスは vue-router（`src/client/router/index.ts`）と対になる。

<!-- BOUNDARY-TABLE:server-prefix:BEGIN -->
| プレフィックス | serve.go での登録 | 対になるもの |
|---|---|---|
| `/files/` | `HandleFileServe`（handle_file_serve.go。認証は Cookie `gkill_session_id` か共有 ID） | URL を組むのは Go の idf_file_url.go。画面の idf-kyou-view.vue の img / video / audio / a、MCP の `gkill_get_idf_file` |
| `/zip_cache/` | `HandleZipCacheFileServe`（handle_browse_zip_contents.go） | URL は `/api/browse_zip_contents` の応答に入る。browse-zip-contents-dialog.vue が使う |
| `/plugin_attachments/` | `HandlePluginAttachmentServe`（plugin_attachments.go。認証は Cookie `gkill_session_id` だけ） | GkillAPI の `get_plugin_attachment()`（plugin-html-view.vue が iframe へ渡す）、MCP の `gkill_get_plugin_attachment`、`generate_semantic_cache`（generate_semantic_prepare.go の `getPluginImage`） |
| `/resources/manual/` | 埋め込んだマニュアル（`embed/manual`） | use-help-dialog.ts / use-tutorial-dialog.ts の iframe |
| `/serviceWorker.js` | 定数 `serviceWorkerJSPath` | 登録は main.ts の `registerSW`（vite-plugin-pwa） |
| `/rykv` `/kftl` `/mi` `/kyou` `/dashboard` `/rudbeckia` `/simple_record_view` `/saihate` `/playing` `/mkfl` `/shared_page` `/shared_mi` | 埋め込んだ画面（`embed/html`）。admin のパスワードが未設定（初回起動直後）なら、同じマシンからの画面遷移に限り初回登録（`/register_first_account`）へ回す | vue-router の同名の path |
| `/shared_rykv` | 同上 | vue-router に無い古い入口（開くと画面側のルートが無い） |
| `/set_new_password` `/register_first_account` `/regist_first_account` | 埋め込んだ画面（初回登録へ回す検査なし） | vue-router の同名の path |
| `/` | 残り全部（`/manifest.webmanifest`、`/assets/*` を含む）。manifest は Cookie `use_dark_theme` でライトとダークを選ぶ（web_manifest_theme.go） | vue-router の `/` |
<!-- BOUNDARY-TABLE:server-prefix:END -->

### 3.3 そのほかの経路

- **マニュアル**: use-help-dialog.ts と use-tutorial-dialog.ts が `/resources/manual/<言語>/<ページ>.html` を組み、help-dialog.vue / tutorial-dialog.vue の iframe で開く。
- **ブックマークレット**: 設定画面（use-application-config-view.ts）が作るブックマークレットは GET `/api/urlog_bookmarklet_page` を開き、
  Go が返す HTML（handle_urlog_bookmarklet_page.go の定数）の中のスクリプトが `/api/urlog_bookmarklet` を呼び出す。どちらも TS のメソッドは無い。
- **Web Push の購読**: 各画面（use-kftl-page.ts・use-rykv-page.ts など6画面）が `pushManager.subscribe` の前後で
  `get_gkill_notification_public_key()` と `register_gkill_notification()` を呼ぶ。届いた通知は serviceWorker.ts の `push` が表示する
  （中身の形は §11 の Web Push の行）。

## 4. MCP サーバ → /api

`gkill_server mcp`（`src/server/gkill/mcp/`）は gkill_server の**外から** HTTP で `/api` を呼び出すクライアントで、`gkill/api` を import しない
（import_graph_test.go が禁止している）。パスも JSON のキーも文字列だけでつながる。呼び出す入口は gkill_client.go の `GkillClient.CallApi`
（`session_id` と `locale_name` を本文に足し、認証切れなら1回だけログインし直す）。

### 4.1 ツール

公開ツール47本。「載るサーバ」は `server_read.go` / `server_write.go` / `server_readwrite.go` の `composeTools(...)` から決まる。

<!-- BOUNDARY-TABLE:mcp-tools:BEGIN -->
| ツール | 載るサーバ | 呼び出す /api | 入口 |
|---|---|---|---|
| `gkill_status` | read write readwrite | `/api/get_application_config` `/api/get_skill_list` | read_handlers.go の `buildStatusPayload` |
| `gkill_get_mcp_help` | read write readwrite | —（help_topics.go の固定の文面を返す） | read_handlers.go |
| `gkill_get_kyous` | read readwrite | `/api/get_kyous_mcp`（`include_plugin_content` なら `/api/get_plugin_content_html` も） | read_handlers.go の `handleGetKyous` |
| `gkill_get_related_kyous` | read readwrite | `/api/get_related_kyous` | semantic_tools.go |
| `gkill_get_mi_board_list` | read write readwrite | `/api/get_mi_board_list` | read_handlers.go |
| `gkill_get_all_tag_names` | read write readwrite | `/api/get_all_tag_names` | read_handlers.go |
| `gkill_get_all_rep_names` | read write readwrite | `/api/get_all_rep_names` | read_handlers.go |
| `gkill_get_gps_log` | read readwrite | `/api/get_gps_log` | read_handlers.go |
| `gkill_get_application_config` | read write readwrite | `/api/get_application_config` | read_handlers.go |
| `gkill_get_rep_infos` | read readwrite | `/api/get_rep_infos_mcp` | read_handlers.go |
| `gkill_get_idf_file` | read readwrite | —（GET で gkill の `/files/` を読む。§4.4） | read_handlers.go |
| `gkill_get_plugin_attachment` | read readwrite | `/api/get_plugin_content_html`（一覧の確認。中身は GET で gkill の `/plugin_attachments/` を読む） | plugin_attachments.go |
| `gkill_get_kyou_history` | read write readwrite | §4.2 の取得 | read_handlers.go |
| `gkill_get_skill_list` | read write readwrite | `/api/get_skill_list` | skill_handlers.go |
| `gkill_get_skill` | read write readwrite | `/api/get_skill` | skill_handlers.go |
| `gkill_get_plugin_list` | read write readwrite | `/api/get_plugin_list` | plugin_tools.go |
| `gkill_add_kmemo` | write readwrite | `/api/add_kmemo` | write_handlers.go |
| `gkill_add_urlog` | write readwrite | `/api/add_urlog` | write_handlers.go |
| `gkill_add_nlog` | write readwrite | `/api/add_nlog` | write_handlers.go |
| `gkill_add_lantana` | write readwrite | `/api/add_lantana` | write_handlers.go |
| `gkill_add_timeis` | write readwrite | `/api/add_timeis` | write_handlers.go |
| `gkill_add_mi` | write readwrite | `/api/add_mi`（先に `/api/get_mi_board_list` か `/api/get_application_config` でボードを確かめる） | write_handlers.go |
| `gkill_add_kc` | write readwrite | `/api/add_kc` | write_handlers.go |
| `gkill_add_tag` | write readwrite | `/api/add_tag` | write_handlers.go |
| `gkill_add_text` | write readwrite | `/api/add_text` | write_handlers.go |
| `gkill_submit_kftl` | write readwrite | `/api/submit_kftl_text`（再送の重複を防ぐキー付き） | write_handlers.go |
| `gkill_delete_kyou` | write readwrite | 記録は `/api/delete_kyou_cascade`（デフォルトの連鎖削除。画面と同じ1実装）。`cascade:false` と付随データ（tag / text / notification）は §4.2 の取得 → 更新（`is_deleted` を true にする） | write_handlers.go |
| `gkill_update_kmemo` | write readwrite | §4.2 の取得 → 更新 | write_handlers.go の `runUpdate` |
| `gkill_update_urlog` | write readwrite | §4.2 の取得 → 更新 | write_handlers.go の `runUpdate` |
| `gkill_update_nlog` | write readwrite | §4.2 の取得 → 更新 | write_handlers.go の `runUpdate` |
| `gkill_update_lantana` | write readwrite | §4.2 の取得 → 更新 | write_handlers.go の `runUpdate` |
| `gkill_update_timeis` | write readwrite | §4.2 の取得 → 更新 | write_handlers.go の `runUpdate` |
| `gkill_update_mi` | write readwrite | §4.2 の取得 → 更新（先に `/api/get_mi_board_list`） | write_handlers.go の `runUpdate` |
| `gkill_update_kc` | write readwrite | §4.2 の取得 → 更新 | write_handlers.go の `runUpdate` |
| `gkill_update_tag` | write readwrite | §4.2 の取得 → 更新 | write_handlers.go の `runUpdate` |
| `gkill_update_text` | write readwrite | §4.2 の取得 → 更新 | write_handlers.go の `runUpdate` |
| `gkill_restore_kyou` | write readwrite | §4.2 の取得 → 更新（`is_deleted` を戻す） | write_handlers.go |
| `gkill_upload_files` | write readwrite | `/api/upload_files`（`target_rep_name` を省くと先に `/api/get_rep_infos_mcp` で書き込み先の file rep を選ぶ） | upload_files.go |
| `gkill_add_rekyou` | write readwrite | `/api/get_kyous_mcp`（`target_id` の実在を `count_only` で確かめる）→ `/api/add_rekyou` | write_handlers.go |
| `gkill_update_rekyou` | write readwrite | §4.2 の取得 → 更新 | write_handlers.go の `runUpdate` |
| `gkill_add_mirekyou` | write readwrite | `/api/get_kyous_mcp`（`target_id` の実在）→ `/api/add_mirekyou`（ボードは `gkill_add_mi` と同じく `/api/get_mi_board_list` か `/api/get_application_config`） | write_handlers.go |
| `gkill_update_mirekyou` | write readwrite | §4.2 の取得 → 更新（先に `/api/get_mi_board_list`） | write_handlers.go の `runUpdate` |
| `gkill_add_notification` | write readwrite | `/api/get_kyous_mcp`（`target_id` の実在）→ `/api/add_gkill_notification` | write_handlers.go |
| `gkill_update_notification` | write readwrite | §4.2 の取得 → 更新 | write_handlers.go の `runUpdate` |
| `gkill_update_idf` | write readwrite | §4.2 の取得 → 更新 | write_handlers.go の `runUpdate` |
| `gkill_add_skill` | write readwrite | `/api/write_skill_file` | skill_handlers.go |
| `gkill_update_skill` | write readwrite | `/api/write_skill_file` | skill_handlers.go |
非公開の `gkill_delete_skill`（skill_delete_tool.go）は `/api/delete_skill` を呼び出す実装があるが、どのサーバにも載っていない（write_handlers.go でコメントアウト）。
<!-- BOUNDARY-TABLE:mcp-tools:END -->

### 4.2 data_type と取得・更新の対応

履歴の取得・削除・復元・更新のツールは、data_type からこの表（constants.go の `EntityTargets`）で呼び出す先を選ぶ。

<!-- BOUNDARY-TABLE:mcp-entities:BEGIN -->
| data_type | 取得（get） | 更新（update） |
|---|---|---|
| `kmemo` | `/api/get_kmemo` | `/api/update_kmemo` |
| `urlog` | `/api/get_urlog` | `/api/update_urlog` |
| `nlog` | `/api/get_nlog` | `/api/update_nlog` |
| `lantana` | `/api/get_lantana` | `/api/update_lantana` |
| `timeis` | `/api/get_timeis` | `/api/update_timeis` |
| `mi` | `/api/get_mi` | `/api/update_mi` |
| `kc` | `/api/get_kc` | `/api/update_kc` |
| `tag` | `/api/get_tag_histories_by_tag_id` | `/api/update_tag` |
| `text` | `/api/get_text_histories_by_text_id` | `/api/update_text` |
| `rekyou` | `/api/get_rekyou` | `/api/update_rekyou` |
| `mirekyou` | `/api/get_mirekyou` | `/api/update_mirekyou` |
| `notification` | `/api/get_gkill_notification_histories_by_notification_id` | `/api/update_gkill_notification` |
| `idf` | `/api/get_idf_kyou` | `/api/update_idf_kyou` |
<!-- BOUNDARY-TABLE:mcp-entities:END -->

### 4.3 HTTP トランスポートの経路

`--transport http` のとき MCP サーバ自身が受ける経路（http_transport.go の `parseRoute`）。

<!-- BOUNDARY-TABLE:mcp-http:BEGIN -->
| 経路 | 役割 |
|---|---|
| `/.well-known/oauth-protected-resource` `/.well-known/oauth-protected-resource/mcp` | 保護リソースのメタデータ |
| `/.well-known/oauth-authorization-server` | 認可サーバのメタデータ（oauth_server.go の `GetMetadata`） |
| `/oauth/authorize` `/authorize` | 認可画面。パスワードはブラウザで SHA-256 にしてから送り、MCP サーバが gkill の `/api/login` を呼び出して確かめる |
| `/oauth/token` `/token` | トークン発行（認可コードとリフレッシュトークン） |
| `/oauth/register` `/register` | 動的クライアント登録 |
| `/mcp` | JSON-RPC（POST）と SSE（GET）。旧バージョン（`initialize` から始まる）と新しいバージョン（要求ごとに `_meta` でバージョンを伝える）の両方をここで受ける |
| `/files/` | ファイルリンク `/files/{token}` を解いて gkill の `/files/` を GET する（read と readwrite だけ） |
MCP 自身のログイン（stdio でも HTTP でも。gkill_client.go の `GkillClient.Login`）も `/api/login` を呼び出す。
<!-- BOUNDARY-TABLE:mcp-http:END -->

新しいバージョン（modern_protocol.go の `HandleModernMessage`。stdio でも同じ）では、ツールのほかに次のメソッドが `/api` を呼び出す（ADR-0640）。

| メソッド | 呼び出す /api | 入口 |
|---|---|---|
| `skills/list` `resources/list` | `/api/get_skill_list`（`include_manifest:true`） | skill_resources.go の `listServedSkills` |
| `skills/get` | `/api/get_skill`（`include_manifest:true`） | skill_resources.go の `getServedSkill` |
| `resources/read` | `/api/get_skill`（`path` と `max_bytes`） | skill_resources.go の `readSkillResource` |

URI は `skill://<スキル名>/<スキル内のパス>`。digest・size・frontmatter は gkill_server が返した値をそのままコピーする。

### 4.4 IDF（ファイル）の3つの渡し方

- **file_path**: gkill が `/api/get_kyous_mcp` の応答に入れるのはローカルからの要求のときだけ（handle_get_kyous_mcp.go の `isTrustedLocalRequest`）。
  MCP は HTTP のクライアントへ返す前に消す（payload.go の `StripFilePaths`）。
- **file_url**: HTTP で `include_file_urls` を付けたときだけ、file_link_store.go の `MintLink` が期限付きトークンの URL を作る。開くと §4.3 の `/files/` を通る。
- **base64**: `gkill_get_idf_file` が gkill の `/files/` から取って埋め込む（上限は `GKILL_MCP_MAX_FILE_BYTES`）。

## 5. Android APK ↔ 同梱の gkill_server

- APK（`src/android/`）は gkill_server を `jniLibs/arm64-v8a/libgkill_server.so` として同梱し、MainActivity.kt が子プロセスとして起動する。
  渡す引数は `--gkill_home_dir /sdcard/gkill --log debug` だけ（待受アドレスと TLS はサーバ設定に従う）。
- **URL は標準出力の1行から取る。** Go の close.go の `PrintStartedMessage` が出す `Access your record space at : ...` を、
  MainActivity.kt の `parseServerUrlLine` が読み取って WebView で開く（文字列の取り決めは §11）。
- **パスワードが未設定の利用者も標準出力から取る。** close.go の `printInitialSetupURLs` が出す一覧を `PasswordSetupLines.kt` が読み取り、
  選んだ利用者の `/set_new_password` を WebView で開く。URL の期限が切れていれば、同梱の `gkill_server reset_password` を実行して出し直す
  （[ADR-1106](../adr/1106-android-password-setup-dialog-from-server-output.md)）。
- Kotlin から `/api` を直接呼び出す箇所は無い。画面はすべて §2 の経路。
- WebView と JavaScript の橋渡し（`addJavascriptInterface`）は2つ。どちらもアプリがページへ注入したスクリプトだけが呼び、
  画面側のコード（`src/client/`）に Android 専用の呼び出しは無い。
  - `WebFileTransfer.kt`: `<a download>` のクリックを検出して、ダウンロードの中身を受け取る
  - `WebThemeColor.kt`: `src/client/classes/theme-color.ts` が書き換える `<meta name="theme-color">` を見て、
    通知バー（ステータスバー）を同じ色に、ナビゲーションバーの部分をページの背景色（`data-background`）に塗る
- 逆向き: Go 側が端末のタイムゾーンを `getprop persist.sys.timezone` で読む（fix_timezone.go）。

## 6. Wear OS

### 6.1 時計 ↔ スマホ（Wearable Data Layer）

パスは時計（watch_app の GkillWearClient.kt）とスマホ（phone_companion の WearRequestHandler.kt）に**同じ定数が2回**書いてある。
スマホ側は GkillWearableListenerService.kt が受け、WorkManager（WearRequestWorker.kt）経由で WearRequestHandler.kt が処理する。
KFTL 送信にはメッセージ1件ごとに再送の重複を防ぐキー（UUID）が付く。

<!-- BOUNDARY-TABLE:wear-datalayer:BEGIN -->
| パス | 向き | 時計側 | スマホ側 |
|---|---|---|---|
| `/gkill/get_templates` | 時計 → スマホ（本文なし） | `sendGetTemplatesRequest()` | `handleGetTemplates()` → `/gkill/templates` |
| `/gkill/templates` | スマホ → 時計（テンプレートのツリーの JSON） | 受信 | |
| `/gkill/submit` | 時計 → スマホ（KFTL テキスト） | `sendSubmitRequest(kftlText, force = false)` | `handleSubmit(force = false)` → `/gkill/submit_result` |
| `/gkill/submit_force` | 時計 → スマホ（重複確認のあとの明示的な再送） | `sendSubmitRequest(kftlText, force = true)` | `handleSubmit(force = true)` |
| `/gkill/submit_result` | スマホ → 時計（`OK` / `DUPLICATE` / `ERROR:` + コード） | 受信 | |
| `/gkill/get_playing_timeis` | 時計 → スマホ（本文なし） | 実行中一覧の取得 | `handleGetPlayingTimeis()` → `/gkill/playing_timeis` |
| `/gkill/playing_timeis` | スマホ → 時計（実行中の打刻の JSON 配列） | 受信 | |
| `/gkill/end_timeis` | 時計 → スマホ（`id` と `rep_name` を改行でつなぐ） | 終了の要求 | `handleEndTimeis()` → `/gkill/end_timeis_result` |
| `/gkill/end_timeis_result` | スマホ → 時計 | 受信 | |
<!-- BOUNDARY-TABLE:wear-datalayer:END -->

### 6.2 スマホ側 companion → /api

<!-- BOUNDARY-TABLE:wear-api:BEGIN -->
| パス | GkillApiClient.kt の関数 | 備考 |
|---|---|---|
| `/api/login` | `loginWithError()` `login()` | パスワードは SHA-256 の 64 桁 hex（§11） |
| `/api/get_application_config` | `getKftlTemplateStructJson()` | テンプレートのツリーを取り出す。セッションの生存確認にも使う |
| `/api/get_kyous` | `getPlayingTimeis()` | 検索条件は `playing_time`（現在時刻の1秒後）だけ |
| `/api/get_timeis` | `getPlayingTimeis()` `endTimeis()` | 履歴はサーバが新しい順に返すので先頭が最新版 |
| `/api/update_timeis` | `endTimeis()` | 最新版に `end_time` を付けて書き戻す |
| `/api/submit_kftl_text` | `submitKFTLText()` | `idempotency_key` と `create_app` を付ける（§11） |
<!-- BOUNDARY-TABLE:wear-api:END -->

## 7. CLI → 起動中のサーバ

`gkill_server` のサブコマンドのうち、次は**起動中のサーバの HTTP クライアント**として動く。接続先は common.go の `ResolveLocalServerEndpoint` が
`server_config.db` から組む。セッションは password_admin.go が `account_state.db` に直接書いて自己発行する（ファイル越しにサーバへ渡る）。

<!-- BOUNDARY-TABLE:cli-api:BEGIN -->
| パス | サブコマンド | 置き場所 |
|---|---|---|
| `/api/update_cache` | `update_cache` | common.go |
| `/api/get_semantic_pending_texts` | `generate_semantic_cache` | generate_semantic_cache.go |
| `/api/add_semantic_vectors` | `generate_semantic_cache` | generate_semantic_cache.go |
| `/api/get_semantic_pending_files` | `generate_semantic_cache` | generate_semantic_files.go |
| `/api/add_semantic_files` | `generate_semantic_cache` | generate_semantic_files.go |
| `/api/report_semantic_cache_run` | `generate_semantic_cache`（動いていることの報告と、「止める」の受け取り） | generate_semantic_report.go |
| `/api/get_plugin_content_html` | `generate_semantic_cache`（意味検索に使う本文。`no_cache` を付ける） | generate_semantic_prepare.go |
| `/api/get_all_rep_names` | `add_tag` | add_tag.go |
| `/api/get_kyous` | `add_tag`（ルールの検索条件で2回） | add_tag.go |
| `/api/add_tag` | `add_tag` | add_tag.go |
| `/api/set_new_password` | `setup`（初期状態の admin と、作った利用者のパスワード） | setup.go |
| `/api/add_user` | `setup`（利用者がいなければ作る） | setup.go |
| `/api/get_server_configs` | `setup`（作った利用者のリセットトークンを取る） | setup.go |
| `/api/update_account_passwordless_local_login` | `setup`（この実行で作ったアカウントに許可のフラグを付ける） | setup.go |
<!-- BOUNDARY-TABLE:cli-api:END -->

`generate_plugin_cache` は HTTP ではなく、プラグインを `--gkill-build-cache` 付きで直接起動する（§8）。

`install_tools` もサーバとは話さない。`$GKILL_HOME/tools/<名前>/installed.json`（今使うバージョンを記録したファイル。名前は ffmpeg・vips・semantic・semantic_image）を書き、サーバはサムネイルや動画、意味検索で使うたびにそれを読む（external_tools.go。ファイル越し）。
意味検索のモデルも同じで、`tools/semantic/installed.json` を書き、サーバは意味で検索するときに、`generate_semantic_cache` は始めるときに読む（semantic_model.go）。
`install_tools semantic` は、文を GPU で計算するための `llama-server` も `tools/llama_server/` に入れる。使うのは `generate_semantic_cache` だけで、サーバは読まない（semantic_image_model.go の `LookupLlamaServer`）。

**Windows のタスク → `gkill_launcher.exe` → `gkill_server.exe`**（autostart.go が登録する。ADR-1004・ADR-1007）。どちらも登録した後は gkill の外（タスクスケジューラ）が起動するので、呼び出しグラフには出ない。

| タスク（デフォルトの名前） | いつ | 動かすもの | ログ |
|---|---|---|---|
| `gkill` | ログオン時 | `gkill_launcher [--gkill_home_dir …] [--address …]` → gkill_server（待ち受け） | `logs/gkill_server_console.log` |
| `gkill_semantic_cache` | 毎日午前3時 | `gkill_launcher --background_job semantic_cache generate_semantic_cache all …` → gkill_server（計算して、上の表の2本の API で送る） | `logs/gkill_semantic_cache_console.log` |

**画面 → サーバ → 自分と同じ exe の `generate_semantic_cache`**（semantic_cache_process.go。ADR-0137）。設定画面の「意味検索の状態」で開始を押すと、サーバが
ログイン中の利用者1人の分を子プロセスとして起動する。子プロセスは、上の表の API で起動元のサーバと通信する。止めるのは `/api/report_semantic_cache_run` の応答で、
サーバが終われば一緒に終わる。ログは `logs/gkill_semantic_cache_screen_console.log`。

**Windows インストーラー（Inno Setup の Pascal）→ `gkill_server.exe` のサブコマンド**（ADR-1004・ADR-1005・ADR-1006・ADR-1007）。インストーラーは処理を持たず、次を呼ぶだけ。
呼び出しの形は `src/tools/__tests__/windows_installer.test.mjs` が検査する（サブコマンドをリネームすると、Inno のビルドは通るのにインストールの最中に初めて失敗するため）。

| いつ | 呼ぶもの | 置き場所 |
|---|---|---|
| 最初のページを出す直前（新規のインストールで、記録の保存先のフォルダがもうあるとき。`{tmp}` に取り出した exe） | `setup detect` | setup.go |
| AI 連携のページを出す直前（`ShouldSkipPage`。`{tmp}` に取り出した exe） | `ai_clients detect` | ai_clients.go |
| 追加ツールのページを出す直前（`ShouldSkipPage`。`{tmp}` に取り出した exe） | `install_tools --list`・`autostart status` | install_tools.go・autostart.go |
| ファイルをコピーする前（`PrepareToInstall`） | `autostart stop`、続けて `{tmp}` の exe で `ai_clients stop --exe <{app} の exe>` | autostart.go・ai_clients.go |
| ファイルをコピーした後（`ssPostInstall`） | `setup --account quick\|custom\|keep --components ... [--ai_clients <列> --ai_kind read\|readwrite]` | setup.go |
| `setup` が成功した後（追加ツールのページで選んだとき・無人の `/GKILLTOOLS` と `/GKILLSEMANTICTASK` だけ） | `install_tools <名前> --ignore_path` か `install_tools <名前> --remove`、`autostart register_semantic_cache` か `unregister_semantic_cache` | install_tools.go・autostart.go |
| アンインストール（`[UninstallRun]`） | `ai_clients stop`・`ai_clients remove --managed`・`autostart unregister`・`install_tools all --remove` | ai_clients.go・autostart.go・install_tools.go |

`setup` はその中で、既存の `/api/set_new_password`・`/api/add_user`・`/api/get_server_configs`・`/api/update_account_passwordless_local_login` を、
`issueLocalAdminSession` の自己発行セッションで呼び出す（初回登録画面と同じ API。DB は直接書かない）。
ログオン時タスクは `gkill_launcher.exe`（`main/gkill_launcher/`）を起動し、ランチャが同じフォルダの `gkill_server.exe` をウィンドウなしで起動する（引数はそのまま渡す）。

**`ai_clients` → AI アプリの設定ファイル**（ADR-1005）。プロセスをまたぐつながりで、呼び出しグラフには出ない。AI アプリは書かれた項から `gkill_server.exe --gkill_home_dir <ホーム> mcp --kind <種別>` を stdio で起動する。

| AI アプリ | 書く先 | 書き方 |
|---|---|---|
| Claude Desktop | `%APPDATA%\Claude\claude_desktop_config.json`（MSIX 版は `%LOCALAPPDATA%\Packages\Claude_*\LocalCache\Roaming\Claude\` と、新しいバージョンの `%LOCALAPPDATA%\Claude-Data\claude_*\` も） | JSON の `mcpServers.<名前>` を直接。起動中は書かない |
| Claude Code | `~/.claude.json`（利用者のスコープ） | `claude mcp add/remove --scope user` |
| ChatGPT・Codex | `~/.codex/config.toml`（`CODEX_HOME` があればそちら） | 目印のコメントで囲んだ `[mcp_servers.<名前>]` のブロックを直接 |
| Antigravity | `~/.gemini/config/mcp_config.json` | JSON の `mcpServers.<名前>` を直接 |

## 8. Go 本体 ↔ プラグイン（stdio の NDJSON）

本体（`src/server/gkill/dao/reps/plugin_repository_impl.go`）がプラグインのバイナリを子プロセスとして起動し、標準入出力に1行1つの JSON を送る。
プラグインは SDK（`src/server/gkill/plugin/sdk/`）の `Run` で受ける。**SDK は本体の型を import しない**ので、要求・応答は JSON のキーだけでつながる。

### 8.1 コマンド

すべて本体 → プラグインの要求で、応答は `id` で対にする。

<!-- BOUNDARY-TABLE:plugin-commands:BEGIN -->
| コマンド | 本体側（plugin_repository_impl.go） | SDK 側（sdk.go の dispatch → Handler） |
|---|---|---|
| `find_kyous` | `findPluginKyous` | `FindKyous` |
| `get_kyou` | `GetKyou` | `GetKyou`（無ければ `FindKyous`） |
| `get_rep_name` | `fetchRepNames` | `RepName` / `RepNames` |
| `get_gps_logs` | `GetPluginGPSLogs`（ページ分け） | `GetGPSLogs` |
| `get_content_html` | `GetContent`（本文と添付の一覧） | `GetContent`（無ければ `GetContentHTML`） |
| `get_attachment` | `GetAttachmentChunk`（4MiB ずつ。ADR-0328） | `OpenAttachment`（SDK の attachment.go が範囲を切り出す） |
| `get_config_html` | `GetConfigHTML` | `GetConfigHTML` |
| `post_config` | `PostConfig` | `PostConfig`（そのあと config.json へ保存し、`ConfigSaved` を呼ぶ） |
| `ping` | `IsAlive` | 即答 |
| `close` | `Close` | 終了 |
<!-- BOUNDARY-TABLE:plugin-commands:END -->

### 8.2 起動フラグとファイル

<!-- BOUNDARY-TABLE:plugin-flags:BEGIN -->
| フラグ | 意味 | 渡す側 |
|---|---|---|
| `--gkill-plugin-dir` | プラグインのフォルダ（manifest.json と config.json がある） | 本体・generate_plugin_cache |
| `--gkill-user-id` | 利用者 ID | 本体・generate_plugin_cache |
| `--gkill-protocol-version` | プロトコルのバージョン | 本体・generate_plugin_cache |
| `--gkill-build-cache` | キャッシュを同期で作って終了する（stdio のループに入らない） | generate_plugin_cache だけ |
| `--gkill-init-config` | config.json が無ければ雛形を作って終了する（stdio のループに入らない） | setup だけ（`--plugin_language` を渡されたとき） |
| `--gkill-prepare-data-folder` | 取り込み元のデフォルトのフォルダを無ければ作り、データの入れ方の説明を JSON で出して終了する（stdio のループに入らない） | setup だけ（アカウントを作った後） |
| `--gkill-language` | `--gkill-init-config` で作る雛形の説明（`_comment` など）と、`--gkill-prepare-data-folder` の説明を書く言語。無ければ、前者は OS の言語、後者は config.json の言語 | setup だけ（その2つに添える） |
<!-- BOUNDARY-TABLE:plugin-flags:END -->

- 結果行: `--gkill-build-cache` のときプラグインは標準出力に `built` か `no_cache` を1行出し、generate_plugin_cache.go がそれで成否を決める（§11）。`--gkill-init-config` のときは `config_ready` を1行出し、setup_plugin_language.go がそれで成否を決める（ADR-0323）。`--gkill-prepare-data-folder` のときは `name`・`folder`・`guide` を持つ JSON を1つ出し、setup_plugin_data_folder.go が読む（ADR-0327）。
- 個別のプラグインは `--gkill-print-manifest` / `--gkill-print-config` を自分で見る（SDK の外）。setup は `--plugin_archive_sources` を渡されたとき、`--gkill-print-config` の出力に `archive_sources` があるプラグインにだけ書く（setup_plugin_archive.go。ADR-0324）。
- 環境変数: `GKILL_HOME`（キャッシュの保存先を決める。cache_path.go）、`GKILL_LOG_LEVEL`・`GKILL_LOG_ROTATE_MAX_BYTES`・`GKILL_LOG_ROTATE_KEEP`（ログ）、`GKILL_USER_DATA`（その利用者のデータのフォルダ。取り込み元のデフォルトが使う。本体の環境変数には無く、プラグインを起動するときだけ足す。plugin_process_env.go と SDK の user_data.go。ADR-0327）。
- ファイル: `$GKILL_HOME/plugins/<利用者>/<プラグイン>/manifest.json`（項目は plugin_manifest.go）と `config.json`、
  `$GKILL_HOME/caches/plugin_cache/<利用者>/<プラグイン>/cache.db`（本体の `clear_cache` と、使われなくなったキャッシュの整理（`dao/unused_cache_remover.go`）も同じ場所を組む）。

## 9. iframe と postMessage

プラグインの本文と設定画面は iframe（`sandbox="allow-scripts allow-forms"`）に入れる。親の画面とのやりとりは postMessage のキーだけでつながる。
親側は plugin-html-view.vue・plugin-config-dialog.vue・use-plugin-config-dialog.ts、プラグイン側は SDK の `plugin/sdk/chatview`（AI チャット系6本と Twitter の本文。head とスクリプトは `head.go` の1か所）と `plugin/sdk/configview`（同梱12本の設定画面。head は `head.go`、保存スクリプトは `form.go` の1か所）、および各プラグインの render.go / html.go がそこへ渡すモデル。

<!-- BOUNDARY-TABLE:post-message:BEGIN -->
| キー | 向き | 送る側 → 受ける側 |
|---|---|---|
| `gkill_plugin_loader_ready` | iframe → 親 | 読み込み用の小さな HTML → plugin-html-view.vue |
| `gkill_plugin_html` | 親 → iframe | plugin-html-view.vue → 読み込み用 HTML（本文を挿入する） |
| `gkill_iframe_dblclick` | iframe → 親 | 挿入したスクリプト → plugin-html-view.vue |
| `gkill_iframe_size` | iframe → 親 | プラグインの HTML → plugin-html-view.vue（高さの調整） |
| `gkill_theme` | 親 → iframe | plugin-html-view.vue / use-plugin-config-dialog.ts → プラグインの HTML |
| `gkill_attachment_request` | iframe → 親 | 挿入したスクリプト（plugin-attachment.ts）→ plugin-html-view.vue（添付のキーだけを渡す） |
| `gkill_attachment` | 親 → iframe | plugin-html-view.vue → 挿入したスクリプト（写真・動画の Blob か、取れなかったときの文） |
| `gkill_plugin_config` | iframe → 親 | 設定画面の HTML → use-plugin-config-dialog.ts（親が `/api/post_plugin_config` を呼び出す） |
| `gkill_plugin_config_result` | 親 → iframe | use-plugin-config-dialog.ts → 設定画面の HTML |
<!-- BOUNDARY-TABLE:post-message:END -->

## 10. 子プロセス

- **サーバが起動する外部コマンド**: サムネイルと動画は ffmpeg / ffprobe / vips（idf_thumb_file_server.go、idf_video_file_server.go。場所は external_tools が決める: `$GKILL_HOME/tools/` → PATH）、
  ファイル・フォルダを開くのはサーバ設定のコマンド（handle_open_file.go、handle_open_directory.go）、Android の `getprop`（§5）。

## 11. 両言語で同じ内容に保つ取り決め

呼び出しではないが、両側が同じ値を持っていないとエラーも出ずに正しく動かなくなるもの。**1列目に文字列がある行は、検査が置き場所の全ファイルにその文字列があるかを見る**
（置き場所はパスの末尾）。文字列で確認できない取り決めは `—` にし、確かめているテストがあれば4列目に書く。

<!-- BOUNDARY-TABLE:contracts:BEGIN -->
| 文字列 | 取り決め | 置き場所 | 確かめるもの |
|---|---|---|---|
| `Access your record space at :` | Android が WebView で開く URL を読み取る起動時の行 | `gkill_server_api/close.go` `mt3hr/gkill/MainActivity.kt` | MainActivityUnitTest.kt（Kotlin 側）・print_started_message_test.go（Go 側） |
| `パスワードが未設定のアカウントがあります。` `/set_new_password` | Android がパスワードを決め直す利用者を読み取る、起動時の一覧の見出しと URL | `gkill_server_api/close.go` `mt3hr/gkill/PasswordSetupLines.kt` | PasswordSetupLinesUnitTest.kt（Kotlin 側）・print_started_message_test.go（Go 側） |
| `ERR000002` `ERR000013` `ERR000238` `ERR000373` | 認証切れのエラーコード（再ログインの合図） | `message/error_codes.go` `api/gkill-api.ts` `mcp/gkill_client.go` | — |
| `gkill_session_id` | `/files/` の認証に使う Cookie 名 | `gkill_server_api/handle_file_serve.go` `api/gkill-api.ts` `client/serviceWorker.ts` `mcp/gkill_client.go` | — |
| `use_dark_theme` | 画面のテーマを覚える Cookie 名。サーバが PWA の manifest の色（画面の一番下の色）を選ぶ | `gkill_server_api/web_manifest_theme.go` `api/gkill-api.ts` | theme-color.test.ts・web_manifest_theme_test.go |
| `password_sha256` | ログイン要求のキー（パスワードの SHA-256、64 桁 hex） | `req_res/login_request.go` `req_res/login-request.ts` `companion/GkillApiClient.kt` `mcp/gkill_client.go` | — |
| `idempotency_key` `create_app` | KFTL 送信の任意項目（再送の重複を防ぐキーと記録元アプリ） | `req_res/submit_kftl_text_request.go` `companion/GkillApiClient.kt` | handle_submit_kftl_text_test.go |
| `time_zone` | KFTL の解析と送信の任意項目（書いた日時を読む時間帯の名前。Web だけが送る。ADR-0512） | `req_res/submit_kftl_text_request.go` `req_res/parse_kftl_text_request.go` `req_res/submit-kftl-text-request.ts` `req_res/parse-kftl-text-request.ts` | handle_submit_kftl_text_test.go |
| `/mood` | 気分記録の ASCII プレフィックス（時計が組む KFTL テキスト） | `kftl/kftl_factory.go` `kftl/kftl-prefixes.ts` `data/LantanaKftl.kt` | kftl_statement_test.go（Go が同じ文字列を読めること） |
| `/share-target` | Web Share Target の受け取り先 | `vite.config.ts` `classes/share-target-dedup.ts` | — |
| `thumb=400x400` | HTML 出力が埋め込むメディアのキー（画面がサムネイルを引くときの問い合わせと同じ形）。外れるとキーが食い違い、**出力したファイルがその画像を取りに通信する** | `gkill_server_api/export_media.go` `classes/use-idf-kyou-view.ts` | export_media_test.go |
| `/gkill/` | スマホ側が受ける Data Layer のプレフィックス | `phone_companion/src/main/AndroidManifest.xml` `companion/WearRequestHandler.kt` | — |
| `built` `no_cache` | generate_plugin_cache の結果行 | `plugin/sdk/sdk.go` `common/generate_plugin_cache.go` | — |
| — | i18n の文言。`src/locales/*.json` を TS は import し、Go は `copy_i18n_to_app_embed` で埋め込みへコピーして読む（embed.go） | i18n.ts / embed.go | i18n-completeness.test.ts（ロケール間のキーの一致だけ。Go が使う ID の実在は未検査） |
| — | エラーコードの番号の範囲。サーバは `ERR000xxx`、クライアント専用は `ERR9xxxxx` | error_codes.go / gkill_error.ts | — |
| — | error_kind（誰の問題か）と reason（何が起きたか）に使う値の一覧 | error_kind.go・error_reason.go / error-hints.ts | error-hints.test.ts（Go の定数を読んで比較する） |
| — | 検索条件 FindQuery の JSON（null は未使用、`[]` は0件指定） | find_query.go / find-kyou-query.ts / MCP の constants.go / CLI の add_tag.go / companion は `playing_time` だけ | 比較するテストは無い |
| — | 旧形式（`use_*`）の検索条件の移行を3実装で揃える | find_query_legacy_json.go / normalize-legacy-find-kyou-query-json.ts / MCP の constants.go | 各テストが自前のキー一覧を持つ（互いには読まない） |
| — | KFTL の日本語のプレフィックス（`ーー` など）は i18n の `KFTL_*` と同じ値を Go が持つ | kftl_factory.go / src/locales | — |
| — | data_type の文字列（`kmemo`、`mirekyou_create` など） | Go の各 rep・MCP の constants.go / kyou.ts ほか | 比較するテストは無い |
| — | `create_app` の値（`gkill_kftl`・`gkill_wear`・`gkill_share`・`gkill_add_tag`・`gkill_mcp_*`） | handle_submit_kftl_text.go / GkillApiClient.kt / serviceWorker.ts / add_tag.go / MCP | — |
| — | KFTL テンプレートの木。Go は中身を解釈せず保存し、形の定義元は TS | application_config.go / kftl-template-element-data.ts / TemplateNode.kt | — |
| — | パスワードを SHA-256 の 64 桁 hex にする処理（3実装） | use-login-view.ts / companion の MainActivity.kt / oauth_html.go | — |
| — | Web Push の中身（通知と更新通知の2つの形） | gkill_notificater.go・web_push.go / serviceWorker.ts の `push` | — |
| — | サーバ設定の JSON のキー | server_config.go / server-config.ts | gkill-api.test.ts |
<!-- BOUNDARY-TABLE:contracts:END -->

## 12. 要求/応答のファイル名が対にならない組

§2 の型はふつう `get_kyous_request.go` ↔ `get-kyous-request.ts` のように名前で対になる。対にならないものと理由。

<!-- BOUNDARY-TABLE:req-res-files:BEGIN -->
| ファイル | 側 | 相手・理由 |
|---|---|---|
| `account.go` | Go だけ | 他の要求に埋め込む構造体 |
| `add_kyou_info_request.go` | Go だけ | どのハンドラも使っていない（エラーコードの定数名にだけ名前が残る） |
| `add_kyou_info_response.go` | Go だけ | 同上 |
| `add_semantic_files_request.go` | Go だけ | CLI 専用 |
| `add_semantic_files_response.go` | Go だけ | CLI 専用 |
| `add_semantic_vectors_request.go` | Go だけ | CLI 専用 |
| `add_semantic_vectors_response.go` | Go だけ | CLI 専用 |
| `add_share_kyou_list_info_request.go` | Go だけ | TS は add-share-kyou-list-infos-request.ts（複数形） |
| `add_time_is_request.go` | Go だけ | TS は add-timeis-request.ts（型名も `AddTimeis` と `AddTimeIs` で違う） |
| `add_time_is_response.go` | Go だけ | TS は add-timeis-response.ts |
| `delete_share_kyou_list_info_request.go` | Go だけ | TS は delete-share-kyou-list-infos-request.ts（複数形） |
| `file_data.go` | Go だけ | アップロードの要求に埋め込む構造体 |
| `get_notification_history_by_text_id_response.go` | Go だけ | 中の型は `GetTextHistoryByTextIDResponse`。get_text_history_by_text_id_response.go と中身が入れ替わっている |
| `get_notifications_history_by_text_id_request.go` | Go だけ | 中の型は `GetNotificationHistoryByNotificationIDRequest`。TS は get-notification-history-by-notification-id-request.ts |
| `get_related_kyous_request.go` | Go だけ | MCP 専用 |
| `get_related_kyous_response.go` | Go だけ | MCP 専用 |
| `get_rep_infos_mcp_request.go` | Go だけ | MCP 専用 |
| `get_rep_infos_mcp_response.go` | Go だけ | MCP 専用 |
| `get_semantic_pending_files_request.go` | Go だけ | CLI 専用 |
| `get_semantic_pending_files_response.go` | Go だけ | CLI 専用 |
| `get_semantic_pending_texts_request.go` | Go だけ | CLI 専用 |
| `get_semantic_pending_texts_response.go` | Go だけ | CLI 専用 |
| `reload_repositoriers_request.go` | Go だけ | ファイル名の綴り誤り。TS は reload-repositories-request.ts |
| `report_semantic_cache_run_request.go` | Go だけ | CLI 専用 |
| `report_semantic_cache_run_response.go` | Go だけ | CLI 専用 |
| `share_kyou_list_info.go` | Go だけ | 共有リストの要求に埋め込む構造体 |
| `skill_types.go` | Go だけ | スキルの部品の型をまとめたもの（TS は各応答のファイルに持つ） |
| `update_cache_request.go` | Go だけ | CLI 専用 |
| `update_cache_response.go` | Go だけ | CLI 専用 |
| `update_server_config_request.go` | Go だけ | TS は update-server-configs-request.ts（複数形） |
| `update_server_config_response.go` | Go だけ | TS は update-server-configs-response.ts |
| `update_share_kyou_list_infos_response.go` | Go だけ | どのハンドラも使っていない（ハンドラは `UpdateShareKyouListInfoResponse` を使う） |
| `urlog_bookmarklet_request.go` | Go だけ | ブックマークレット（Go が配る HTML）専用 |
| `write_skill_file_request.go` | Go だけ | MCP 専用 |
| `write_skill_file_response.go` | Go だけ | MCP 専用 |
| `add-share-kyou-list-infos-request.ts` | TS だけ | Go は add_share_kyou_list_info_request.go |
| `add-timeis-request.ts` | TS だけ | Go は add_time_is_request.go |
| `add-timeis-response.ts` | TS だけ | Go は add_time_is_response.go |
| `delete-share-kyou-list-infos-request.ts` | TS だけ | Go は delete_share_kyou_list_info_request.go |
| `get-notification-history-by-notification-id-request.ts` | TS だけ | Go は get_notifications_history_by_text_id_request.go |
| `get-notification-history-by-notification-id-response.ts` | TS だけ | Go で同じ型を定義しているのは get_text_history_by_text_id_response.go（ファイル名が入れ替わっている） |
| `reload-repositories-request.ts` | TS だけ | Go は reload_repositoriers_request.go |
| `update-server-configs-request.ts` | TS だけ | Go は update_server_config_request.go |
| `update-server-configs-response.ts` | TS だけ | Go は update_server_config_response.go |
<!-- BOUNDARY-TABLE:req-res-files:END -->
