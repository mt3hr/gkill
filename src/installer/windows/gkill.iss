; gkill の Windows インストーラー（Inno Setup 6）。
;
; このスクリプトが持つのは画面と、gkill_server.exe のサブコマンドの呼び出しだけ。処理（移行・自動起動・プラグイン・アカウント）は
; すべて `gkill_server setup` / `autostart` 側にあり、テストで固めてある。ここに分岐や処理が増えていたら ADR-1004 に反している。
; documents/adr/1004-windows-installer-is-inno-setup-over-subcommands.md
;
; ビルドは `npm run build_windows_installer`（src/tools/build_windows_installer.mjs）。手動で ISCC を実行するときは
;   ISCC.exe /DAppVersion=<バージョン> /DBuildDir=<build/installer の絶対パス> src\installer\windows\gkill.iss
;
; 試験用の隠し引数（この PC の本番と衝突させずに試すため。利用者向けの画面には出さない）:
;   /GKILLHOME=<ホーム>  /GKILLADDRESS=<127.0.0.1:ポート>  /GKILLTASK=<タスク名>  /GKILLACCOUNTFILE=<無人でカスタムを試す入力>
;   /GKILLMAINT=plugins|ai（2回目以降の無人実行で「プラグインを追加・削除する」「AI 連携の設定を変える」を選ぶ）
;   /GKILLAI=<AI アプリのカンマ区切り>（無人実行で AI 連携を選ぶ。画面を出さないときだけ有効）
;   /GKILLTOOLS=ffmpeg|vips|semantic|semantic_image|all|none（all は全部。ダウンロードは約 1.3 GB。none は全部外す）（無人実行で追加ツールをインストール・削除する。書かなければ追加ツールに触らない。画面を出さないときだけ有効）
;   /GKILLSEMANTICTASK=on|off（無人実行で、意味検索用のデータを毎日作るタスクを登録する・消す。書かなければ触らない。画面を出さないときだけ有効）
;
; もうアカウントがあるときに出すページは、`gkill_server setup detect` の結果を見せるだけ。そのまま使うと決めるのは setup。
; AI 連携（MCP）のページは、`gkill_server ai_clients detect` の結果（入っている AI アプリ）を並べるだけ。登録と解除は setup が行う（ADR-1005）。
; 追加ツールのページは、`gkill_server install_tools --list` の結果を並べるだけ。インストールと削除は setup が終わった後の install_tools が行う（ADR-1006）。
; 意味検索用のデータを毎日作るタスクも同じページに出し、登録と解除は `gkill_server autostart` が行う（ADR-1007）。
; 入れたプラグインのデータの入れ方は、setup が --plugin_guide_file に書いた文をそのまま最後のページに出す。文も置く場所もプラグインが持つ（ADR-0327）。
; ほかに Inno 標準の /DIR= /TYPE=quick|custom /COMPONENTS= /VERYSILENT /SUPPRESSMSGBOXES /LOG=

#ifndef AppVersion
  #define AppVersion "0.0.0-dev"
#endif
#ifndef BuildDir
  #error BuildDir を /DBuildDir=<build/installer の絶対パス> で渡してください
#endif
#define AppIdGuid "{6F2C5B1E-8D4A-4C7B-9E3F-2A1D5C8B7E40}"

[Setup]
AppId={{#AppIdGuid}
AppName=gkill
AppVersion={#AppVersion}
AppVerName=gkill {#AppVersion}
AppPublisher=gkill
DefaultDirName={localappdata}\Programs\gkill
DisableDirPage=auto
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir={#BuildDir}\out
OutputBaseFilename=gkill_setup_{#AppVersion}
SetupIconFile=..\..\..\public\favicon.ico
UninstallDisplayIcon={app}\gkill_server.exe
UninstallDisplayName=gkill
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
WizardSizePercent=120
CloseApplications=no
RestartApplications=no
; 言語の選択のデフォルトは Windows の表示言語（完全一致が無ければ主言語で合わせる。zh-TW なら zh）。7言語のどれにも
; 当たらないときは [Languages] の先頭が選ばれるので、先頭は英語にしておく（画面の choose-ui-locale.ts と同じ決め方）
LanguageDetectionMethod=uilanguage

[Languages]
Name: "en"; MessagesFile: "compiler:Default.isl"
Name: "ja"; MessagesFile: "compiler:Languages\Japanese.isl"
; 中国語（簡体）は Inno Setup に同梱されていないので、元リポジトリの非公式訳を languages/ に置いている（取得元はそのファイルの先頭）
Name: "zh"; MessagesFile: "languages\ChineseSimplified.isl"
Name: "ko"; MessagesFile: "compiler:Languages\Korean.isl"
Name: "es"; MessagesFile: "compiler:Languages\Spanish.isl"
Name: "fr"; MessagesFile: "compiler:Languages\French.isl"
Name: "de"; MessagesFile: "compiler:Languages\German.isl"

[CustomMessages]
ja.TypeQuick=クイックインストール（おすすめ。この PC からパスワードなしで使う）
en.TypeQuick=Quick install (recommended: use from this PC without a password)
zh.TypeQuick=快速安装（推荐：在这台电脑上无需密码即可使用）
ko.TypeQuick=빠른 설치(권장: 이 PC에서 비밀번호 없이 사용)
es.TypeQuick=Instalación rápida (recomendada: usar desde este PC sin contraseña)
fr.TypeQuick=Installation rapide (recommandée : utiliser depuis ce PC sans mot de passe)
de.TypeQuick=Schnellinstallation (empfohlen: auf diesem PC ohne Passwort verwenden)
ja.TypeCustom=カスタム（アカウントとプラグインを決める）
en.TypeCustom=Custom (choose the account and plugins)
zh.TypeCustom=自定义（选择账户和插件）
ko.TypeCustom=사용자 지정(계정과 플러그인 선택)
es.TypeCustom=Personalizada (elegir la cuenta y los complementos)
fr.TypeCustom=Personnalisée (choisir le compte et les plugins)
de.TypeCustom=Benutzerdefiniert (Konto und Plugins auswählen)
ja.ComponentMain=gkill 本体
en.ComponentMain=gkill
zh.ComponentMain=gkill
ko.ComponentMain=gkill
es.ComponentMain=gkill
fr.ComponentMain=gkill
de.ComponentMain=gkill
ja.ComponentPlugins=プラグイン（ほかのアプリの記録を gkill に並べる。設定は gkill の画面で行う）
en.ComponentPlugins=Plugins (show records from other apps in gkill; configure them in gkill)
zh.ComponentPlugins=插件（在 gkill 中显示其他应用的记录；在 gkill 的界面中设置）
ko.ComponentPlugins=플러그인(다른 앱의 기록을 gkill에 표시. 설정은 gkill 화면에서)
es.ComponentPlugins=Complementos (muestran en gkill los registros de otras aplicaciones; se configuran en gkill)
fr.ComponentPlugins=Plugins (affichent dans gkill les enregistrements d'autres applications ; à configurer dans gkill)
de.ComponentPlugins=Plugins (zeigen Einträge anderer Apps in gkill an; Einstellungen in gkill)
ja.TaskArchiveSources=ログを読むプラグインに、取り込み元のログをプラグインのフォルダへ保管させる（元のアプリが古いログを消しても gkill の記録が残る。そのぶんディスクを使う）
en.TaskArchiveSources=Let the log-reading plugins keep their source logs in the plugin folder (records stay in gkill even if the original app deletes old logs; uses disk space)
zh.TaskArchiveSources=让读取日志的插件把来源日志保存到插件文件夹中（即使原应用删除了旧日志，gkill 中的记录也会保留；会占用磁盘空间）
ko.TaskArchiveSources=로그를 읽는 플러그인이 원본 로그를 플러그인 폴더에 보관하게 합니다(원래 앱이 오래된 로그를 지워도 gkill의 기록이 남습니다. 그만큼 디스크를 사용합니다)
es.TaskArchiveSources=Hacer que los complementos que leen registros guarden los registros de origen en su carpeta (los datos siguen en gkill aunque la aplicación original borre los registros antiguos; usa espacio en disco)
fr.TaskArchiveSources=Faire conserver par les plugins qui lisent des journaux les journaux sources dans leur dossier (les enregistrements restent dans gkill même si l'application d'origine supprime les anciens journaux ; utilise de l'espace disque)
de.TaskArchiveSources=Plugins, die Protokolle lesen, die Quellprotokolle im Plugin-Ordner aufbewahren lassen (Einträge bleiben in gkill, auch wenn die ursprüngliche App alte Protokolle löscht; belegt Speicherplatz)
ja.AccountTitle=アカウント
en.AccountTitle=Account
zh.AccountTitle=账户
ko.AccountTitle=계정
es.AccountTitle=Cuenta
fr.AccountTitle=Compte
de.AccountTitle=Konto
ja.AccountDescription=gkill で使う利用者と、管理者のパスワードを決めてください。この PC からパスワードなしで入るなら、パスワードは空欄でかまいません。
en.AccountDescription=Choose your user and the administrator password for gkill. If you sign in from this PC without a password, you can leave the passwords blank.
zh.AccountDescription=请设置在 gkill 中使用的用户和管理员密码。如果从这台电脑无需密码即可登录，密码可以留空。
ko.AccountDescription=gkill에서 사용할 사용자와 관리자 비밀번호를 정하세요. 이 PC에서 비밀번호 없이 로그인한다면 비밀번호는 비워 두어도 됩니다.
es.AccountDescription=Elija su usuario y la contraseña del administrador de gkill. Si inicia sesión desde este PC sin contraseña, puede dejar las contraseñas en blanco.
fr.AccountDescription=Choisissez votre utilisateur et le mot de passe de l'administrateur de gkill. Si vous vous connectez depuis ce PC sans mot de passe, vous pouvez laisser les mots de passe vides.
de.AccountDescription=Legen Sie Ihren Benutzer und das Administratorpasswort für gkill fest. Wenn Sie sich von diesem PC ohne Passwort anmelden, können Sie die Passwörter leer lassen.
ja.AccountUserID=利用者 ID（英数字と _ . -）:
en.AccountUserID=User ID (letters, digits, _ . -):
zh.AccountUserID=用户 ID（字母、数字和 _ . -）：
ko.AccountUserID=사용자 ID(영문자, 숫자, _ . -):
es.AccountUserID=ID de usuario (letras, números, _ . -):
fr.AccountUserID=Identifiant (lettres, chiffres, _ . -) :
de.AccountUserID=Benutzer-ID (Buchstaben, Ziffern, _ . -):
ja.AccountPassword=パスワード:
en.AccountPassword=Password:
zh.AccountPassword=密码：
ko.AccountPassword=비밀번호:
es.AccountPassword=Contraseña:
fr.AccountPassword=Mot de passe :
de.AccountPassword=Passwort:
ja.AccountPasswordRetype=パスワード（もう一度）:
en.AccountPasswordRetype=Password (again):
zh.AccountPasswordRetype=密码（再次输入）：
ko.AccountPasswordRetype=비밀번호(한 번 더):
es.AccountPasswordRetype=Contraseña (otra vez):
fr.AccountPasswordRetype=Mot de passe (confirmation) :
de.AccountPasswordRetype=Passwort (wiederholen):
ja.AccountAdminPassword=管理者 admin のパスワード:
en.AccountAdminPassword=Password of the administrator "admin":
zh.AccountAdminPassword=管理员 admin 的密码：
ko.AccountAdminPassword=관리자 admin의 비밀번호:
es.AccountAdminPassword=Contraseña del administrador "admin":
fr.AccountAdminPassword=Mot de passe de l'administrateur « admin » :
de.AccountAdminPassword=Passwort des Administrators "admin":
ja.AccountAdminPasswordRetype=管理者 admin のパスワード（もう一度）:
en.AccountAdminPasswordRetype=Password of the administrator "admin" (again):
zh.AccountAdminPasswordRetype=管理员 admin 的密码（再次输入）：
ko.AccountAdminPasswordRetype=관리자 admin의 비밀번호(한 번 더):
es.AccountAdminPasswordRetype=Contraseña del administrador "admin" (otra vez):
fr.AccountAdminPasswordRetype=Mot de passe de l'administrateur « admin » (confirmation) :
de.AccountAdminPasswordRetype=Passwort des Administrators "admin" (wiederholen):
ja.AccountPasswordless=この PC からはパスワードなしで入る
en.AccountPasswordless=Sign in from this PC without a password
zh.AccountPasswordless=从这台电脑登录时无需密码
ko.AccountPasswordless=이 PC에서는 비밀번호 없이 로그인
es.AccountPasswordless=Iniciar sesión desde este PC sin contraseña
fr.AccountPasswordless=Se connecter depuis ce PC sans mot de passe
de.AccountPasswordless=Von diesem PC ohne Passwort anmelden
ja.AccountErrorUserID=利用者 ID を入れてください。
en.AccountErrorUserID=Enter a user ID.
zh.AccountErrorUserID=请输入用户 ID。
ko.AccountErrorUserID=사용자 ID를 입력하세요.
es.AccountErrorUserID=Introduzca un ID de usuario.
fr.AccountErrorUserID=Saisissez un identifiant.
de.AccountErrorUserID=Geben Sie eine Benutzer-ID ein.
ja.AccountErrorPassword=パスワードを入れるか、「この PC からはパスワードなしで入る」にチェックを入れてください。
en.AccountErrorPassword=Enter a password, or check "Sign in from this PC without a password".
zh.AccountErrorPassword=请输入密码，或勾选“从这台电脑登录时无需密码”。
ko.AccountErrorPassword=비밀번호를 입력하거나 「이 PC에서는 비밀번호 없이 로그인」을 선택하세요.
es.AccountErrorPassword=Introduzca una contraseña o marque «Iniciar sesión desde este PC sin contraseña».
fr.AccountErrorPassword=Saisissez un mot de passe ou cochez « Se connecter depuis ce PC sans mot de passe ».
de.AccountErrorPassword=Geben Sie ein Passwort ein oder aktivieren Sie „Von diesem PC ohne Passwort anmelden“.
ja.AccountErrorPasswordMismatch=パスワードが一致しません。
en.AccountErrorPasswordMismatch=The passwords do not match.
zh.AccountErrorPasswordMismatch=两次输入的密码不一致。
ko.AccountErrorPasswordMismatch=비밀번호가 일치하지 않습니다.
es.AccountErrorPasswordMismatch=Las contraseñas no coinciden.
fr.AccountErrorPasswordMismatch=Les mots de passe ne correspondent pas.
de.AccountErrorPasswordMismatch=Die Passwörter stimmen nicht überein.
ja.AccountErrorAdminPasswordMismatch=管理者のパスワードが一致しません。
en.AccountErrorAdminPasswordMismatch=The administrator passwords do not match.
zh.AccountErrorAdminPasswordMismatch=两次输入的管理员密码不一致。
ko.AccountErrorAdminPasswordMismatch=관리자 비밀번호가 일치하지 않습니다.
es.AccountErrorAdminPasswordMismatch=Las contraseñas del administrador no coinciden.
fr.AccountErrorAdminPasswordMismatch=Les mots de passe de l'administrateur ne correspondent pas.
de.AccountErrorAdminPasswordMismatch=Die Administratorpasswörter stimmen nicht überein.
ja.AccountErrorPasswordTooShort=パスワードは 8 文字以上にしてください。
en.AccountErrorPasswordTooShort=Use at least 8 characters for the passwords.
zh.AccountErrorPasswordTooShort=密码请至少使用 8 个字符。
ko.AccountErrorPasswordTooShort=비밀번호는 8자 이상으로 해 주세요.
es.AccountErrorPasswordTooShort=Use al menos 8 caracteres para las contraseñas.
fr.AccountErrorPasswordTooShort=Utilisez au moins 8 caractères pour les mots de passe.
de.AccountErrorPasswordTooShort=Verwenden Sie für die Passwörter mindestens 8 Zeichen.
ja.MaintTitle=gkill はインストール済みです
en.MaintTitle=gkill is already installed
zh.MaintTitle=gkill 已安装
ko.MaintTitle=gkill이 이미 설치되어 있습니다
es.MaintTitle=gkill ya está instalado
fr.MaintTitle=gkill est déjà installé
de.MaintTitle=gkill ist bereits installiert
ja.MaintDescription=インストール済みのバージョン: %1%nこのインストーラーのバージョン: %2%n%n何をしますか？
en.MaintDescription=Installed version: %1%nThis installer: %2%n%nWhat do you want to do?
zh.MaintDescription=已安装的版本：%1%n此安装程序的版本：%2%n%n要做什么？
ko.MaintDescription=설치된 버전: %1%n이 설치 프로그램의 버전: %2%n%n무엇을 하시겠습니까?
es.MaintDescription=Versión instalada: %1%nVersión de este instalador: %2%n%n¿Qué desea hacer?
fr.MaintDescription=Version installée : %1%nVersion de ce programme d'installation : %2%n%nQue voulez-vous faire ?
de.MaintDescription=Installierte Version: %1%nVersion dieses Installationsprogramms: %2%n%nWas möchten Sie tun?
ja.MaintRepair=修復する（同じバージョンを再インストールする。記録とアカウントはそのまま）
en.MaintRepair=Repair (reinstall the same version; records and accounts are kept)
zh.MaintRepair=修复（重新安装同一版本；记录和账户保持不变）
ko.MaintRepair=복구(같은 버전을 다시 설치. 기록과 계정은 그대로)
es.MaintRepair=Reparar (reinstalar la misma versión; se conservan los registros y las cuentas)
fr.MaintRepair=Réparer (réinstaller la même version ; les enregistrements et les comptes sont conservés)
de.MaintRepair=Reparieren (dieselbe Version neu installieren; Einträge und Konten bleiben erhalten)
ja.MaintUpdate=バージョン %1 に更新する（記録とアカウントはそのまま。データの形式は自動で移行する）
en.MaintUpdate=Update to version %1 (records and accounts are kept; data is migrated)
zh.MaintUpdate=更新到版本 %1（记录和账户保持不变；数据格式会自动迁移）
ko.MaintUpdate=버전 %1(으)로 업데이트(기록과 계정은 그대로. 데이터 형식은 자동으로 이전)
es.MaintUpdate=Actualizar a la versión %1 (se conservan los registros y las cuentas; los datos se migran)
fr.MaintUpdate=Mettre à jour vers la version %1 (les enregistrements et les comptes sont conservés ; les données sont migrées)
de.MaintUpdate=Auf Version %1 aktualisieren (Einträge und Konten bleiben erhalten; die Daten werden migriert)
ja.MaintPlugins=プラグインを追加・削除する
en.MaintPlugins=Add or remove plugins
zh.MaintPlugins=添加或移除插件
ko.MaintPlugins=플러그인 추가·제거
es.MaintPlugins=Añadir o quitar complementos
fr.MaintPlugins=Ajouter ou retirer des plugins
de.MaintPlugins=Plugins hinzufügen oder entfernen
ja.MaintAI=AI 連携の設定を変える
en.MaintAI=Change the AI connection settings
zh.MaintAI=更改 AI 连接设置
ko.MaintAI=AI 연결 설정 변경
es.MaintAI=Cambiar la conexión con IA
fr.MaintAI=Modifier la connexion à l'IA
de.MaintAI=KI-Verbindung ändern
ja.MaintTools=追加ツールをインストール・削除する（動画に使う ffmpeg、意味検索のモデル）
en.MaintTools=Add or remove extra tools (ffmpeg for videos, the meaning search model)
zh.MaintTools=添加或移除附加工具（用于视频的 ffmpeg、语义搜索模型）
ko.MaintTools=추가 도구 설치·제거(동영상에 쓰는 ffmpeg, 의미 검색 모델)
es.MaintTools=Añadir o quitar herramientas adicionales (ffmpeg para los vídeos, el modelo de búsqueda por significado)
fr.MaintTools=Ajouter ou retirer des outils supplémentaires (ffmpeg pour les vidéos, le modèle de recherche par le sens)
de.MaintTools=Zusätzliche Werkzeuge hinzufügen oder entfernen (ffmpeg für Videos, das Modell für die Bedeutungssuche)
ja.AITitle=AI 連携（MCP）
en.AITitle=AI connection (MCP)
zh.AITitle=AI 连接（MCP）
ko.AITitle=AI 연결(MCP)
es.AITitle=Conexión con IA (MCP)
fr.AITitle=Connexion à l'IA (MCP)
de.AITitle=KI-Verbindung (MCP)
ja.AIDescription=AI アプリから gkill の記録を探して読めるようにします。あとからこのインストーラーで変えられます。
en.AIDescription=Let AI apps search and read your gkill records. You can change this later with this installer.
zh.AIDescription=让 AI 应用可以搜索和读取 gkill 的记录。之后可以用此安装程序更改。
ko.AIDescription=AI 앱에서 gkill의 기록을 찾아 읽을 수 있게 합니다. 나중에 이 설치 프로그램으로 바꿀 수 있습니다.
es.AIDescription=Permite que las aplicaciones de IA busquen y lean sus registros de gkill. Puede cambiarlo más tarde con este instalador.
fr.AIDescription=Permet aux applications d'IA de rechercher et de lire vos enregistrements gkill. Vous pourrez le modifier plus tard avec ce programme d'installation.
de.AIDescription=KI-Apps können Ihre gkill-Einträge durchsuchen und lesen. Sie können das später mit diesem Installationsprogramm ändern.
ja.AISubCaption=連携する AI アプリを選んでください（この PC にインストール済みのものだけ表示しています）。何も選ばなければ、連携せずに進みます。Claude Desktop を選ぶときは、Claude Desktop を終了してから進んでください。つないだ後は、AI アプリを開き直してください。
en.AISubCaption=Choose the AI apps to connect (only apps installed on this PC are listed). If you choose none, nothing is connected. If you choose Claude Desktop, quit Claude Desktop before you continue. After connecting, restart the AI apps.
zh.AISubCaption=请选择要连接的 AI 应用（只列出这台电脑上已安装的应用）。如果都不选，则不连接。选择 Claude Desktop 时，请先退出 Claude Desktop 再继续。连接后请重新打开 AI 应用。
ko.AISubCaption=연결할 AI 앱을 선택하세요(이 PC에 설치된 앱만 표시됩니다). 아무것도 선택하지 않으면 연결하지 않습니다. Claude Desktop을 선택할 때는 Claude Desktop을 종료한 뒤 진행하세요. 연결한 뒤에는 AI 앱을 다시 여세요.
es.AISubCaption=Elija las aplicaciones de IA que desea conectar (solo aparecen las instaladas en este PC). Si no elige ninguna, no se conecta nada. Si elige Claude Desktop, ciérrelo antes de continuar. Después de conectar, vuelva a abrir las aplicaciones de IA.
fr.AISubCaption=Choisissez les applications d'IA à connecter (seules celles installées sur ce PC sont listées). Si vous n'en choisissez aucune, rien n'est connecté. Si vous choisissez Claude Desktop, quittez-le avant de continuer. Après la connexion, relancez les applications d'IA.
de.AISubCaption=Wählen Sie die KI-Apps aus, die verbunden werden sollen (nur auf diesem PC installierte Apps werden angezeigt). Wenn Sie keine auswählen, wird nichts verbunden. Wenn Sie Claude Desktop auswählen, beenden Sie Claude Desktop, bevor Sie fortfahren. Starten Sie die KI-Apps nach dem Verbinden neu.
ja.AIClientCodex=ChatGPT・Codex（同じ設定ファイルを読むので、まとめて連携します）
en.AIClientCodex=ChatGPT / Codex (both read the same settings file, so they are connected together)
zh.AIClientCodex=ChatGPT / Codex（两者读取同一个设置文件，因此一起连接）
ko.AIClientCodex=ChatGPT / Codex(같은 설정 파일을 읽으므로 함께 연결합니다)
es.AIClientCodex=ChatGPT / Codex (leen el mismo archivo de configuración, así que se conectan juntos)
fr.AIClientCodex=ChatGPT / Codex (ils lisent le même fichier de réglages et sont donc connectés ensemble)
de.AIClientCodex=ChatGPT / Codex (beide lesen dieselbe Einstellungsdatei und werden daher gemeinsam verbunden)
ja.AIKindGroup=AI に許す操作
en.AIKindGroup=What the AI may do
zh.AIKindGroup=允许 AI 执行的操作
ko.AIKindGroup=AI에 허용할 작업
es.AIKindGroup=Qué puede hacer la IA
fr.AIKindGroup=Ce que l'IA peut faire
de.AIKindGroup=Was die KI darf
ja.AIKindRead=読み取りだけ（おすすめ。記録を探して読む）
en.AIKindRead=Read only (recommended: search and read records)
zh.AIKindRead=仅读取（推荐：搜索并读取记录）
ko.AIKindRead=읽기만(권장: 기록을 찾아 읽기)
es.AIKindRead=Solo lectura (recomendado: buscar y leer registros)
fr.AIKindRead=Lecture seule (recommandé : rechercher et lire les enregistrements)
de.AIKindRead=Nur lesen (empfohlen: Einträge suchen und lesen)
ja.AIKindReadWrite=読み書き（記録の追加・編集・削除もできる）
en.AIKindReadWrite=Read and write (can also add, edit and delete records)
zh.AIKindReadWrite=读写（还可以添加、编辑和删除记录）
ko.AIKindReadWrite=읽기·쓰기(기록 추가·편집·삭제도 가능)
es.AIKindReadWrite=Lectura y escritura (también puede añadir, editar y eliminar registros)
fr.AIKindReadWrite=Lecture et écriture (peut aussi ajouter, modifier et supprimer des enregistrements)
de.AIKindReadWrite=Lesen und schreiben (kann Einträge auch hinzufügen, bearbeiten und löschen)
ja.AIMemoTitle=AI 連携:
en.AIMemoTitle=AI connection:
zh.AIMemoTitle=AI 连接：
ko.AIMemoTitle=AI 연결:
es.AIMemoTitle=Conexión con IA:
fr.AIMemoTitle=Connexion à l'IA :
de.AIMemoTitle=KI-Verbindung:
ja.AIMemoNone=どの AI アプリとも連携しない
en.AIMemoNone=Do not connect any AI app
zh.AIMemoNone=不连接任何 AI 应用
ko.AIMemoNone=어떤 AI 앱과도 연결하지 않음
es.AIMemoNone=No conectar ninguna aplicación de IA
fr.AIMemoNone=Ne connecter aucune application d'IA
de.AIMemoNone=Keine KI-App verbinden
ja.ToolsTitle=追加ツール
en.ToolsTitle=Extra tools
zh.ToolsTitle=附加工具
ko.ToolsTitle=추가 도구
es.ToolsTitle=Herramientas adicionales
fr.ToolsTitle=Outils supplémentaires
de.ToolsTitle=Zusätzliche Werkzeuge
ja.ToolsDescription=gkill が使うほかのプログラムやデータを、いっしょにインストールできます。あとからこのインストーラーで追加・削除できます。
en.ToolsDescription=You can also install other programs and data that gkill uses. You can add or remove them later with this installer.
zh.ToolsDescription=可以一并安装 gkill 使用的其他程序和数据。之后可以用此安装程序添加或移除。
ko.ToolsDescription=gkill이 사용하는 다른 프로그램과 데이터를 함께 설치할 수 있습니다. 나중에 이 설치 프로그램으로 추가하거나 제거할 수 있습니다.
es.ToolsDescription=También puede instalar otros programas y datos que usa gkill. Puede añadirlos o quitarlos más tarde con este instalador.
fr.ToolsDescription=Vous pouvez aussi installer d'autres programmes et données utilisés par gkill. Vous pourrez les ajouter ou les retirer plus tard avec ce programme d'installation.
de.ToolsDescription=Sie können auch andere Programme und Daten installieren, die gkill verwendet. Sie können sie später mit diesem Installationsprogramm hinzufügen oder entfernen.
ja.ToolsSubCaption=インストールするものを選んでください。選んだものは、インストールのときに配布元のサイトからダウンロードします。選ばなくても gkill は使えます。
en.ToolsSubCaption=Choose what to install. Anything you choose is downloaded from its distributor's site during installation. gkill also works without it.
zh.ToolsSubCaption=请选择要安装的内容。所选内容会在安装时从其发布网站下载。不选择也可以使用 gkill。
ko.ToolsSubCaption=설치할 항목을 선택하세요. 선택한 항목은 설치할 때 배포처 사이트에서 다운로드합니다. 선택하지 않아도 gkill을 사용할 수 있습니다.
es.ToolsSubCaption=Elija lo que desea instalar. Lo que elija se descarga del sitio de su distribuidor durante la instalación. gkill también funciona sin ello.
fr.ToolsSubCaption=Choisissez ce que vous voulez installer. Ce que vous choisissez est téléchargé depuis le site de son distributeur pendant l'installation. gkill fonctionne aussi sans cela.
de.ToolsSubCaption=Wählen Sie aus, was installiert werden soll. Das Ausgewählte wird während der Installation von der Website des Anbieters heruntergeladen. gkill funktioniert auch ohne diese Programme.
ja.ToolFFmpeg=ffmpeg（動画のサムネイルを出し、ブラウザで再生できない動画を見られるようにする。ダウンロードは約 %1 MB、配布元は GitHub の GyanD/codexffmpeg）
en.ToolFFmpeg=ffmpeg (shows video thumbnails and lets you watch videos that browsers cannot play; about %1 MB to download, from GyanD/codexffmpeg on GitHub)
zh.ToolFFmpeg=ffmpeg（显示视频缩略图，并让浏览器无法播放的视频可以观看；下载约 %1 MB，来自 GitHub 上的 GyanD/codexffmpeg）
ko.ToolFFmpeg=ffmpeg(동영상의 썸네일을 표시하고, 브라우저에서 재생할 수 없는 동영상을 볼 수 있게 합니다. 다운로드 약 %1 MB, 배포처는 GitHub의 GyanD/codexffmpeg)
es.ToolFFmpeg=ffmpeg (muestra miniaturas de los vídeos y permite ver los que el navegador no puede reproducir; descarga de unos %1 MB desde GyanD/codexffmpeg en GitHub)
fr.ToolFFmpeg=ffmpeg (affiche les miniatures des vidéos et permet de voir celles que le navigateur ne peut pas lire ; environ %1 Mo à télécharger depuis GyanD/codexffmpeg sur GitHub)
de.ToolFFmpeg=ffmpeg (zeigt Vorschaubilder von Videos und macht Videos sichtbar, die der Browser nicht abspielen kann; etwa %1 MB Download von GyanD/codexffmpeg auf GitHub)
ja.ToolFFmpegInstalled=ffmpeg %1（インストール済みです。チェックを外すと削除します）
en.ToolFFmpegInstalled=ffmpeg %1 (installed; uncheck to remove it)
zh.ToolFFmpegInstalled=ffmpeg %1（已安装；取消勾选即移除）
ko.ToolFFmpegInstalled=ffmpeg %1(설치되어 있습니다. 선택을 해제하면 제거합니다)
es.ToolFFmpegInstalled=ffmpeg %1 (instalado; desmárquelo para quitarlo)
fr.ToolFFmpegInstalled=ffmpeg %1 (installé ; décochez pour le retirer)
de.ToolFFmpegInstalled=ffmpeg %1 (installiert; zum Entfernen abwählen)
ja.ToolFFmpegSystem=ffmpeg（この PC にインストール済みのものを使っています。選ぶと gkill 専用のものを別にインストールします。ダウンロードは約 %1 MB）
en.ToolFFmpegSystem=ffmpeg (gkill is using the one already on this PC; check to install a separate copy for gkill, about %1 MB to download)
zh.ToolFFmpegSystem=ffmpeg（正在使用这台电脑上已有的版本；勾选后会另外安装 gkill 专用的版本，下载约 %1 MB）
ko.ToolFFmpegSystem=ffmpeg(이 PC에 있는 것을 사용하고 있습니다. 선택하면 gkill 전용으로 따로 설치합니다. 다운로드 약 %1 MB)
es.ToolFFmpegSystem=ffmpeg (gkill usa el que ya está en este PC; márquelo para instalar una copia aparte para gkill, descarga de unos %1 MB)
fr.ToolFFmpegSystem=ffmpeg (gkill utilise celui qui est déjà sur ce PC ; cochez pour installer une copie séparée pour gkill, environ %1 Mo à télécharger)
de.ToolFFmpegSystem=ffmpeg (gkill verwendet das bereits auf diesem PC vorhandene; auswählen, um eine eigene Kopie für gkill zu installieren, etwa %1 MB Download)
ja.ToolVips=vips（大きい写真などのサムネイルを速く作る。無くてもサムネイルは作れる。ダウンロードは約 %1 MB、配布元は GitHub の libvips/build-win64-mxe）
en.ToolVips=vips (creates thumbnails of large photos faster; thumbnails also work without it; about %1 MB to download, from libvips/build-win64-mxe on GitHub)
zh.ToolVips=vips（更快地生成大尺寸照片等的缩略图；没有它也能生成缩略图；下载约 %1 MB，来自 GitHub 上的 libvips/build-win64-mxe）
ko.ToolVips=vips(큰 사진 등의 썸네일을 빠르게 만듭니다. 없어도 썸네일은 만들 수 있습니다. 다운로드 약 %1 MB, 배포처는 GitHub의 libvips/build-win64-mxe)
es.ToolVips=vips (crea más rápido las miniaturas de fotos grandes; sin él también se crean miniaturas; descarga de unos %1 MB desde libvips/build-win64-mxe en GitHub)
fr.ToolVips=vips (crée plus vite les miniatures des grandes photos ; les miniatures fonctionnent aussi sans lui ; environ %1 Mo à télécharger depuis libvips/build-win64-mxe sur GitHub)
de.ToolVips=vips (erstellt Vorschaubilder großer Fotos schneller; Vorschaubilder funktionieren auch ohne; etwa %1 MB Download von libvips/build-win64-mxe auf GitHub)
ja.ToolVipsInstalled=vips %1（インストール済みです。チェックを外すと削除します）
en.ToolVipsInstalled=vips %1 (installed; uncheck to remove it)
zh.ToolVipsInstalled=vips %1（已安装；取消勾选即移除）
ko.ToolVipsInstalled=vips %1(설치되어 있습니다. 선택을 해제하면 제거합니다)
es.ToolVipsInstalled=vips %1 (instalado; desmárquelo para quitarlo)
fr.ToolVipsInstalled=vips %1 (installé ; décochez pour le retirer)
de.ToolVipsInstalled=vips %1 (installiert; zum Entfernen abwählen)
ja.ToolVipsSystem=vips（この PC にインストール済みのものを使っています。選ぶと gkill 専用のものを別にインストールします。ダウンロードは約 %1 MB）
en.ToolVipsSystem=vips (gkill is using the one already on this PC; check to install a separate copy for gkill, about %1 MB to download)
zh.ToolVipsSystem=vips（正在使用这台电脑上已有的版本；勾选后会另外安装 gkill 专用的版本，下载约 %1 MB）
ko.ToolVipsSystem=vips(이 PC에 있는 것을 사용하고 있습니다. 선택하면 gkill 전용으로 따로 설치합니다. 다운로드 약 %1 MB)
es.ToolVipsSystem=vips (gkill usa el que ya está en este PC; márquelo para instalar una copia aparte para gkill, descarga de unos %1 MB)
fr.ToolVipsSystem=vips (gkill utilise celui qui est déjà sur ce PC ; cochez pour installer une copie séparée pour gkill, environ %1 Mo à télécharger)
de.ToolVipsSystem=vips (gkill verwendet das bereits auf diesem PC vorhandene; auswählen, um eine eigene Kopie für gkill zu installieren, etwa %1 MB Download)
ja.ToolVipsName=vips（写真のサムネイル）
en.ToolVipsName=vips (photo thumbnails)
zh.ToolVipsName=vips（照片缩略图）
ko.ToolVipsName=vips(사진 썸네일)
es.ToolVipsName=vips (miniaturas de fotos)
fr.ToolVipsName=vips (miniatures des photos)
de.ToolVipsName=vips (Vorschaubilder von Fotos)
ja.ToolSemantic=意味検索のモデル（言葉が一致しなくても、意味の近い記録を探せるようにする。日本語の記録向け。計算はこの PC の中だけで行い、記録を外へ送らない。ダウンロードは約 %1 MB、配布元は Hugging Face の cl-nagoya/ruri-v3-70m。画像検索のモデルを入れないときは、GPU を使うためのプログラムも GitHub の ggml-org/llama.cpp から約 30 MB 取る）
en.ToolSemantic=Meaning search model (finds records that are close in meaning even when the words differ; made for records written in Japanese; everything is computed on this PC and no records are sent out; about %1 MB to download, from cl-nagoya/ruri-v3-70m on Hugging Face; without the image search model, a program for using a GPU is also downloaded, about 30 MB from ggml-org/llama.cpp on GitHub)
zh.ToolSemantic=语义搜索模型（即使词语不一致，也能找到意思相近的记录；适用于日语记录；计算只在这台电脑上进行，不会向外发送记录；下载约 %1 MB，来自 Hugging Face 上的 cl-nagoya/ruri-v3-70m；不安装图片搜索模型时，还会从 GitHub 上的 ggml-org/llama.cpp 下载约 30 MB 的 GPU 用程序）
ko.ToolSemantic=의미 검색 모델(단어가 일치하지 않아도 의미가 가까운 기록을 찾을 수 있게 합니다. 일본어 기록용. 계산은 이 PC 안에서만 하고 기록을 밖으로 보내지 않습니다. 다운로드 약 %1 MB, 배포처는 Hugging Face의 cl-nagoya/ruri-v3-70m. 이미지 검색 모델을 설치하지 않을 때는 GPU를 쓰기 위한 프로그램도 GitHub의 ggml-org/llama.cpp에서 약 30 MB 받습니다)
es.ToolSemantic=Modelo de búsqueda por significado (encuentra registros de significado parecido aunque no coincidan las palabras; pensado para registros en japonés; todo se calcula en este PC y no se envía ningún registro; descarga de unos %1 MB desde cl-nagoya/ruri-v3-70m en Hugging Face; sin el modelo de búsqueda de imágenes, también se descarga un programa para usar la GPU, unos 30 MB desde ggml-org/llama.cpp en GitHub)
fr.ToolSemantic=Modèle de recherche par le sens (trouve les enregistrements de sens proche même si les mots diffèrent ; conçu pour les enregistrements en japonais ; tout est calculé sur ce PC et aucun enregistrement n'est envoyé ; environ %1 Mo à télécharger depuis cl-nagoya/ruri-v3-70m sur Hugging Face ; sans le modèle de recherche d'images, un programme pour utiliser le GPU est aussi téléchargé, environ 30 Mo depuis ggml-org/llama.cpp sur GitHub)
de.ToolSemantic=Modell für die Bedeutungssuche (findet Einträge mit ähnlicher Bedeutung, auch wenn die Wörter nicht übereinstimmen; für japanische Einträge gedacht; alles wird auf diesem PC berechnet, es werden keine Einträge verschickt; etwa %1 MB Download von cl-nagoya/ruri-v3-70m auf Hugging Face; ohne das Modell für die Bildersuche wird auch ein Programm zur Nutzung der GPU geladen, etwa 30 MB von ggml-org/llama.cpp auf GitHub)
ja.ToolSemanticInstalled=意味検索のモデル %1（インストール済みです。チェックを外すと削除します）
en.ToolSemanticInstalled=Meaning search model %1 (installed; uncheck to remove it)
zh.ToolSemanticInstalled=语义搜索模型 %1（已安装；取消勾选即移除）
ko.ToolSemanticInstalled=의미 검색 모델 %1(설치되어 있습니다. 선택을 해제하면 제거합니다)
es.ToolSemanticInstalled=Modelo de búsqueda por significado %1 (instalado; desmárquelo para quitarlo)
fr.ToolSemanticInstalled=Modèle de recherche par le sens %1 (installé ; décochez pour le retirer)
de.ToolSemanticInstalled=Modell für die Bedeutungssuche %1 (installiert; zum Entfernen abwählen)
ja.ToolSemanticName=意味検索のモデル
en.ToolSemanticName=the meaning search model
zh.ToolSemanticName=语义搜索模型
ko.ToolSemanticName=의미 검색 모델
es.ToolSemanticName=el modelo de búsqueda por significado
fr.ToolSemanticName=le modèle de recherche par le sens
de.ToolSemanticName=Das Modell für die Bedeutungssuche
ja.ToolSemanticImage=画像検索のモデル（写真・動画・録音を、写っているものや聞こえることの文で探せるようにする。計算はこの PC の中だけで行い、記録を外へ送らない。データを作る間は約 1 GB のメモリを使う。GPU があれば自動で使い、無ければ画像1枚に数秒かかる。ダウンロードは約 %1 MB、配布元は Hugging Face の ggml-org/embeddinggemma-2-GGUF と GitHub の ggml-org/llama.cpp）
en.ToolSemanticImage=Image search model (finds photos, videos and recordings from a sentence describing what is seen or heard; everything is computed on this PC and no records are sent out; preparing the data uses about 1 GB of memory; a GPU is used automatically if there is one, otherwise it takes a few seconds per image; about %1 MB to download, from ggml-org/embeddinggemma-2-GGUF on Hugging Face and ggml-org/llama.cpp on GitHub)
zh.ToolSemanticImage=图片搜索模型（用描述画面或声音的句子查找照片、视频和录音；计算只在这台电脑上进行，不会向外发送记录；生成数据时约使用 1 GB 内存；如有 GPU 会自动使用，否则每张图片需要几秒；下载约 %1 MB，来自 Hugging Face 上的 ggml-org/embeddinggemma-2-GGUF 和 GitHub 上的 ggml-org/llama.cpp）
ko.ToolSemanticImage=이미지 검색 모델(보이는 것이나 들리는 것을 문장으로 써서 사진・동영상・녹음을 찾을 수 있게 합니다. 계산은 이 PC 안에서만 하고 기록을 밖으로 보내지 않습니다. 데이터를 만드는 동안 메모리를 약 1 GB 씁니다. GPU가 있으면 자동으로 쓰고, 없으면 이미지 한 장에 몇 초가 걸립니다. 다운로드는 약 %1 MB, 배포처는 Hugging Face의 ggml-org/embeddinggemma-2-GGUF와 GitHub의 ggml-org/llama.cpp)
es.ToolSemanticImage=Modelo de búsqueda de imágenes (encuentra fotos, vídeos y grabaciones con una frase que describa lo que se ve o se oye; todo se calcula en este PC y no se envía ningún registro; preparar los datos usa cerca de 1 GB de memoria; si hay una GPU se usa automáticamente, y si no, tarda unos segundos por imagen; descarga de unos %1 MB, desde ggml-org/embeddinggemma-2-GGUF en Hugging Face y ggml-org/llama.cpp en GitHub)
fr.ToolSemanticImage=Modèle de recherche d'images (trouve photos, vidéos et enregistrements audio à partir d'une phrase décrivant ce que l'on voit ou entend ; tout est calculé sur ce PC et aucun enregistrement n'est envoyé ; la préparation utilise environ 1 Go de mémoire ; un GPU est utilisé automatiquement s'il y en a un, sinon il faut quelques secondes par image ; environ %1 Mo à télécharger, depuis ggml-org/embeddinggemma-2-GGUF sur Hugging Face et ggml-org/llama.cpp sur GitHub)
de.ToolSemanticImage=Modell für die Bildersuche (findet Fotos, Videos und Aufnahmen anhand eines Satzes, der beschreibt, was zu sehen oder zu hören ist; alles wird auf diesem PC berechnet, es werden keine Einträge verschickt; das Vorbereiten braucht etwa 1 GB Arbeitsspeicher; eine GPU wird automatisch genutzt, ohne GPU dauert es einige Sekunden je Bild; etwa %1 MB Download, von ggml-org/embeddinggemma-2-GGUF auf Hugging Face und ggml-org/llama.cpp auf GitHub)
ja.ToolSemanticImageInstalled=画像検索のモデル（入っています。チェックを外すと消します）
en.ToolSemanticImageInstalled=Image search model (installed; uncheck to remove it)
zh.ToolSemanticImageInstalled=图片搜索模型（已安装；取消勾选即移除）
ko.ToolSemanticImageInstalled=이미지 검색 모델(설치되어 있습니다. 선택을 해제하면 제거합니다)
es.ToolSemanticImageInstalled=Modelo de búsqueda de imágenes (instalado; desmárquelo para quitarlo)
fr.ToolSemanticImageInstalled=Modèle de recherche d'images (installé ; décochez pour le retirer)
de.ToolSemanticImageInstalled=Modell für die Bildersuche (installiert; zum Entfernen abwählen)
ja.ToolSemanticImageName=画像検索のモデル
en.ToolSemanticImageName=the image search model
zh.ToolSemanticImageName=图片搜索模型
ko.ToolSemanticImageName=이미지 검색 모델
es.ToolSemanticImageName=el modelo de búsqueda de imágenes
fr.ToolSemanticImageName=le modèle de recherche d'images
de.ToolSemanticImageName=Das Modell für die Bildersuche
ja.SemanticTask=意味検索用のデータを毎日作る（午前3時。PC が動いていなければ、次に使い始めたとき。電池で動いているときは作らない）
en.SemanticTask=Prepare the data for meaning search every day (at 3 a.m., or the next time you use the PC if it was off; not while running on battery)
zh.SemanticTask=每天准备语义搜索用的数据（凌晨 3 点；如果当时电脑没有开机，则在下次使用时；使用电池时不进行）
ko.SemanticTask=의미 검색용 데이터를 매일 만들기(오전 3시. PC가 꺼져 있었으면 다음에 사용할 때. 배터리로 동작할 때는 만들지 않음)
es.SemanticTask=Preparar cada día los datos para la búsqueda por significado (a las 3:00, o la próxima vez que use el PC si estaba apagado; no mientras funcione con batería)
fr.SemanticTask=Préparer chaque jour les données pour la recherche par le sens (à 3 h, ou à la prochaine utilisation du PC s'il était éteint ; pas sur batterie)
de.SemanticTask=Die Daten für die Bedeutungssuche täglich vorbereiten (um 3 Uhr, oder bei der nächsten Nutzung, wenn der PC aus war; nicht im Akkubetrieb)
ja.SemanticTaskName=意味検索用のデータを毎日作る
en.SemanticTaskName=Prepare the data for meaning search every day
zh.SemanticTaskName=每天准备语义搜索用的数据
ko.SemanticTaskName=의미 검색용 데이터를 매일 만들기
es.SemanticTaskName=Preparar cada día los datos para la búsqueda por significado
fr.SemanticTaskName=Préparer chaque jour les données pour la recherche par le sens
de.SemanticTaskName=Die Daten für die Bedeutungssuche täglich vorbereiten
ja.SettingSemanticTask=毎日のタスクを設定しています...
en.SettingSemanticTask=Setting up the daily task...
zh.SettingSemanticTask=正在设置每日任务...
ko.SettingSemanticTask=매일 실행할 작업을 설정하는 중...
es.SettingSemanticTask=Configurando la tarea diaria...
fr.SettingSemanticTask=Configuration de la tâche quotidienne...
de.SettingSemanticTask=Die tägliche Aufgabe wird eingerichtet...
ja.ToolsMemoTitle=追加ツール:
en.ToolsMemoTitle=Extra tools:
zh.ToolsMemoTitle=附加工具：
ko.ToolsMemoTitle=추가 도구:
es.ToolsMemoTitle=Herramientas adicionales:
fr.ToolsMemoTitle=Outils supplémentaires :
de.ToolsMemoTitle=Zusätzliche Werkzeuge:
ja.ToolsMemoNone=なし
en.ToolsMemoNone=None
zh.ToolsMemoNone=无
ko.ToolsMemoNone=없음
es.ToolsMemoNone=Ninguna
fr.ToolsMemoNone=Aucun
de.ToolsMemoNone=Keine
ja.InstallingTool=%1 をインストールしています（ダウンロードに時間がかかることがあります）...
en.InstallingTool=Installing %1 (the download may take a while)...
zh.InstallingTool=正在安装 %1（下载可能需要一些时间）...
ko.InstallingTool=%1 설치 중(다운로드에 시간이 걸릴 수 있습니다)...
es.InstallingTool=Instalando %1 (la descarga puede tardar)...
fr.InstallingTool=Installation de %1 (le téléchargement peut prendre un certain temps)...
de.InstallingTool=%1 wird installiert (der Download kann eine Weile dauern)...
ja.RemovingTool=%1 を削除しています...
en.RemovingTool=Removing %1...
zh.RemovingTool=正在移除 %1...
ko.RemovingTool=%1 제거 중...
es.RemovingTool=Quitando %1...
fr.RemovingTool=Suppression de %1...
de.RemovingTool=%1 wird entfernt...
ja.ToolsFailed=gkill は使えますが、追加ツールのインストールまたは削除に失敗しました。やり直すには、このインストーラーをもう一度開いて「追加ツールをインストール・削除する」を選んでください。%n%n%1
en.ToolsFailed=gkill is ready to use. Only the extra tools failed. To try again, open this installer again and choose "Add or remove extra tools".%n%n%1
zh.ToolsFailed=gkill 可以使用，只有附加工具失败了。要重试，请再次打开此安装程序并选择“添加或移除附加工具”。%n%n%1
ko.ToolsFailed=gkill은 사용할 수 있습니다. 추가 도구만 실패했습니다. 다시 시도하려면 이 설치 프로그램을 다시 열고 「추가 도구 설치·제거」를 선택하세요.%n%n%1
es.ToolsFailed=gkill ya se puede usar. Solo han fallado las herramientas adicionales. Para volver a intentarlo, abra de nuevo este instalador y elija «Añadir o quitar herramientas adicionales».%n%n%1
fr.ToolsFailed=gkill est utilisable. Seuls les outils supplémentaires ont échoué. Pour réessayer, rouvrez ce programme d'installation et choisissez « Ajouter ou retirer des outils supplémentaires ».%n%n%1
de.ToolsFailed=gkill ist einsatzbereit. Nur die zusätzlichen Werkzeuge sind fehlgeschlagen. Öffnen Sie zum Wiederholen dieses Installationsprogramm erneut und wählen Sie „Zusätzliche Werkzeuge hinzufügen oder entfernen“.%n%n%1
ja.MaintUninstall=アンインストールする
en.MaintUninstall=Uninstall
zh.MaintUninstall=卸载
ko.MaintUninstall=제거
es.MaintUninstall=Desinstalar
fr.MaintUninstall=Désinstaller
de.MaintUninstall=Deinstallieren
ja.StopFailed=動いている gkill を止められませんでした。gkill を閉じてから、もう一度実行してください。
en.StopFailed=Could not stop the running gkill. Close gkill and run the installer again.
zh.StopFailed=无法停止正在运行的 gkill。请关闭 gkill 后再次运行安装程序。
ko.StopFailed=실행 중인 gkill을 멈출 수 없었습니다. gkill을 닫은 뒤 다시 실행하세요.
es.StopFailed=No se pudo detener gkill en ejecución. Cierre gkill y vuelva a ejecutar el instalador.
fr.StopFailed=Impossible d'arrêter gkill en cours d'exécution. Fermez gkill et relancez le programme d'installation.
de.StopFailed=Das laufende gkill konnte nicht beendet werden. Schließen Sie gkill und starten Sie das Installationsprogramm erneut.
ja.AIStopFailed=AI アプリが起動した gkill を止められませんでした。AI アプリ（Claude Desktop・ChatGPT・Antigravity など）を閉じてから、もう一度実行してください。
en.AIStopFailed=Could not stop the gkill started by your AI apps. Close the AI apps (Claude Desktop, ChatGPT, Antigravity, etc.) and run the installer again.
zh.AIStopFailed=无法停止 AI 应用启动的 gkill。请关闭 AI 应用（Claude Desktop、ChatGPT、Antigravity 等）后再次运行安装程序。
ko.AIStopFailed=AI 앱이 실행한 gkill을 멈출 수 없었습니다. AI 앱(Claude Desktop, ChatGPT, Antigravity 등)을 닫은 뒤 다시 실행하세요.
es.AIStopFailed=No se pudo detener el gkill iniciado por sus aplicaciones de IA. Cierre las aplicaciones de IA (Claude Desktop, ChatGPT, Antigravity, etc.) y vuelva a ejecutar el instalador.
fr.AIStopFailed=Impossible d'arrêter le gkill lancé par vos applications d'IA. Fermez les applications d'IA (Claude Desktop, ChatGPT, Antigravity, etc.) et relancez le programme d'installation.
de.AIStopFailed=Das von Ihren KI-Apps gestartete gkill konnte nicht beendet werden. Schließen Sie die KI-Apps (Claude Desktop, ChatGPT, Antigravity usw.) und starten Sie das Installationsprogramm erneut.
ja.AIAppsRestart=AI アプリが起動した gkill を、更新のためにいったん止めました。gkill のツールを使うには、AI アプリを開き直してください。
en.AIAppsRestart=The gkill used by your AI apps was stopped for the update. Restart your AI apps to use the gkill tools again.
zh.AIAppsRestart=为了更新，已暂时停止 AI 应用使用的 gkill。要继续使用 gkill 的工具，请重新打开 AI 应用。
ko.AIAppsRestart=업데이트를 위해 AI 앱이 사용하던 gkill을 잠시 멈췄습니다. gkill 도구를 다시 쓰려면 AI 앱을 다시 여세요.
es.AIAppsRestart=Se detuvo el gkill que usaban sus aplicaciones de IA para actualizarlo. Vuelva a abrir las aplicaciones de IA para usar de nuevo las herramientas de gkill.
fr.AIAppsRestart=Le gkill utilisé par vos applications d'IA a été arrêté pour la mise à jour. Rouvrez vos applications d'IA pour utiliser à nouveau les outils gkill.
de.AIAppsRestart=Das von Ihren KI-Apps verwendete gkill wurde für die Aktualisierung beendet. Öffnen Sie Ihre KI-Apps erneut, um die gkill-Werkzeuge wieder zu verwenden.
ja.RunningSetup=gkill を設定しています（データの移行・自動起動・アカウント）...
en.RunningSetup=Setting up gkill (data migration, autostart, accounts)...
zh.RunningSetup=正在设置 gkill（数据迁移、自动启动、账户）...
ko.RunningSetup=gkill을 설정하는 중(데이터 이전, 자동 시작, 계정)...
es.RunningSetup=Configurando gkill (migración de datos, inicio automático, cuentas)...
fr.RunningSetup=Configuration de gkill (migration des données, démarrage automatique, comptes)...
de.RunningSetup=gkill wird eingerichtet (Datenmigration, Autostart, Konten)...
ja.SetupFailed=gkill の設定に失敗しました。%n%n%1
en.SetupFailed=Setting up gkill failed.%n%n%1
zh.SetupFailed=gkill 设置失败。%n%n%1
ko.SetupFailed=gkill 설정에 실패했습니다.%n%n%1
es.SetupFailed=No se pudo configurar gkill.%n%n%1
fr.SetupFailed=La configuration de gkill a échoué.%n%n%1
de.SetupFailed=Die Einrichtung von gkill ist fehlgeschlagen.%n%n%1
ja.OpenGkill=gkill を開く
en.OpenGkill=Open gkill
zh.OpenGkill=打开 gkill
ko.OpenGkill=gkill 열기
es.OpenGkill=Abrir gkill
fr.OpenGkill=Ouvrir gkill
de.OpenGkill=gkill öffnen
ja.DeleteDataConfirm=記録データ（%1）も消しますか？%n%n「いいえ」なら残します。消すと元に戻せません。
en.DeleteDataConfirm=Also delete your records (%1)?%n%nChoose No to keep them. Deleting cannot be undone.
zh.DeleteDataConfirm=是否同时删除记录数据（%1）？%n%n选择“否”将保留数据。删除后无法恢复。
ko.DeleteDataConfirm=기록 데이터(%1)도 삭제하시겠습니까?%n%n"아니요"를 선택하면 남겨 둡니다. 삭제하면 되돌릴 수 없습니다.
es.DeleteDataConfirm=¿Eliminar también sus registros (%1)?%n%nElija No para conservarlos. La eliminación no se puede deshacer.
fr.DeleteDataConfirm=Supprimer aussi vos enregistrements (%1) ?%n%nChoisissez Non pour les conserver. La suppression est irréversible.
de.DeleteDataConfirm=Auch Ihre Einträge (%1) löschen?%n%nWählen Sie Nein, um sie zu behalten. Das Löschen kann nicht rückgängig gemacht werden.
ja.GuideTitle=データの入れ方
en.GuideTitle=How to add your data
zh.GuideTitle=如何放入数据
ko.GuideTitle=데이터를 넣는 방법
es.GuideTitle=Cómo añadir sus datos
fr.GuideTitle=Comment ajouter vos données
de.GuideTitle=So fügen Sie Ihre Daten hinzu
ja.GuideDescription=選んだプラグインは、次の手順でデータを置くと gkill に記録が並びます
en.GuideDescription=The plugins you chose show records in gkill once you put your data in place as follows
zh.GuideDescription=按以下步骤放入数据后，所选插件的记录就会显示在 gkill 中
ko.GuideDescription=선택한 플러그인은 다음 순서로 데이터를 넣으면 gkill에 기록이 표시됩니다
es.GuideDescription=Los complementos elegidos mostrarán registros en gkill cuando coloque los datos de esta forma
fr.GuideDescription=Les plugins choisis afficheront des enregistrements dans gkill une fois vos données placées comme suit
de.GuideDescription=Die gewählten Plugins zeigen Einträge in gkill an, sobald Sie Ihre Daten wie folgt ablegen
ja.GuideSubCaption=フォルダは作ってあります。急がなくてもかまいません（置くと、次の検索から取り込みます）。読む場所を変えるには、gkill に管理者で入り、「サーバ設定」→「アカウント管理」→ 利用者の行の「プラグイン設定」を開いてください。
en.GuideSubCaption=The folders have already been created. There is no hurry: data is imported from the next search after you put it there. To change where data is read from, sign in to gkill as the administrator and open "Server Settings" > "Account Management" > "Plugin Settings" in the row of the user.
zh.GuideSubCaption=文件夹已经创建好。不必着急（放入后，从下一次搜索开始导入）。要更改读取位置，请以管理员身份登录 gkill，打开“服务器设置”→“账户管理”→ 用户所在行的“插件设置”。
ko.GuideSubCaption=폴더는 만들어 두었습니다. 서두르지 않아도 됩니다(넣으면 다음 검색부터 가져옵니다). 읽는 위치를 바꾸려면 gkill에 관리자로 로그인해 "서버 설정" → "계정 관리" → 사용자 행의 "플러그인 설정"을 여세요.
es.GuideSubCaption=Las carpetas ya están creadas. No hay prisa: los datos se importan a partir de la siguiente búsqueda. Para cambiar de dónde se leen, entre en gkill como administrador y abra «Configuración del servidor» > «Gestión de cuentas» > «Configuración del complemento» en la fila del usuario.
fr.GuideSubCaption=Les dossiers sont déjà créés. Rien ne presse : les données sont importées dès la recherche suivante. Pour changer l'emplacement lu, connectez-vous à gkill en tant qu'administrateur et ouvrez « Paramètres du serveur » > « Gestion des comptes » > « Paramètres de l’extension » sur la ligne de l'utilisateur.
de.GuideSubCaption=Die Ordner sind bereits angelegt. Es eilt nicht: Die Daten werden ab der nächsten Suche importiert. Um den Speicherort zu ändern, melden Sie sich bei gkill als Administrator an und öffnen Sie „Servereinstellungen“ > „Kontoverwaltung“ > „Erweiterungseinstellungen“ in der Zeile des Benutzers.
ja.ExistingTitle=今のアカウントをそのまま使います
en.ExistingTitle=Your current account will be used
zh.ExistingTitle=将继续使用现有账户
ko.ExistingTitle=지금 쓰는 계정을 그대로 사용합니다
es.ExistingTitle=Se usará su cuenta actual
fr.ExistingTitle=Votre compte actuel sera utilisé
de.ExistingTitle=Ihr vorhandenes Konto wird verwendet
ja.ExistingDescription=この PC には、もう gkill のアカウントがあります
en.ExistingDescription=This PC already has a gkill account
zh.ExistingDescription=这台电脑上已有 gkill 账户
ko.ExistingDescription=이 PC에는 이미 gkill 계정이 있습니다
es.ExistingDescription=Este PC ya tiene una cuenta de gkill
fr.ExistingDescription=Ce PC a déjà un compte gkill
de.ExistingDescription=Auf diesem PC gibt es bereits ein gkill-Konto
ja.ExistingMessage=アカウント: %1%n%n「クイックインストール」では、このアカウントをそのまま使います。新しいアカウントは作りません。記録・パスワード・ログインのしかたも変わりません。%n%n「カスタム」でこれと違う利用者 ID を入れると、新しいアカウントを作ります。
en.ExistingMessage=Account: %1%n%n"Quick install" keeps using this account. No new account is created, and your records, password and way of logging in stay the same.%n%nIf you choose "Custom" and enter a different user ID, a new account is created.
zh.ExistingMessage=账户：%1%n%n选择“快速安装”时，将继续使用此账户，不会创建新账户。记录、密码和登录方式也不会改变。%n%n选择“自定义”并输入不同的用户 ID 时，会创建新账户。
ko.ExistingMessage=계정: %1%n%n"빠른 설치"에서는 이 계정을 그대로 사용합니다. 새 계정은 만들지 않습니다. 기록, 비밀번호, 로그인 방법도 바뀌지 않습니다.%n%n"사용자 지정"에서 이와 다른 사용자 ID를 입력하면 새 계정을 만듭니다.
es.ExistingMessage=Cuenta: %1%n%nCon «Instalación rápida» se sigue usando esta cuenta. No se crea ninguna cuenta nueva, y sus registros, su contraseña y la forma de iniciar sesión no cambian.%n%nSi elige «Personalizada» y escribe otro ID de usuario, se crea una cuenta nueva.
fr.ExistingMessage=Compte : %1%n%nAvec « Installation rapide », ce compte continue d'être utilisé. Aucun nouveau compte n'est créé ; vos enregistrements, votre mot de passe et la façon de vous connecter ne changent pas.%n%nSi vous choisissez « Personnalisée » et saisissez un autre identifiant, un nouveau compte est créé.
de.ExistingMessage=Konto: %1%n%nBei der „Schnellinstallation“ wird dieses Konto weiter verwendet. Es wird kein neues Konto angelegt; Einträge, Passwort und Anmeldung bleiben unverändert.%n%nWenn Sie „Benutzerdefiniert“ wählen und eine andere Benutzer-ID eingeben, wird ein neues Konto angelegt.
ja.ExistingMemo=アカウント: 今のものをそのまま使う（%1）
en.ExistingMemo=Account: keep using the current one (%1)
zh.ExistingMemo=账户：继续使用现有账户（%1）
ko.ExistingMemo=계정: 지금 쓰는 계정을 그대로 사용(%1)
es.ExistingMemo=Cuenta: seguir usando la actual (%1)
fr.ExistingMemo=Compte : continuer avec le compte actuel (%1)
de.ExistingMemo=Konto: vorhandenes weiter verwenden (%1)

[Types]
Name: "quick"; Description: "{cm:TypeQuick}"
Name: "custom"; Description: "{cm:TypeCustom}"; Flags: iscustom

[Components]
Name: "main"; Description: "{cm:ComponentMain}"; Types: quick custom; Flags: fixed
#include AddBackslash(BuildDir) + "plugins.generated.iss"

[Files]
Source: "{#BuildDir}\gkill_server.exe"; DestDir: "{app}"; Flags: ignoreversion; Components: main
Source: "{#BuildDir}\gkill_launcher.exe"; DestDir: "{app}"; Flags: ignoreversion; Components: main

[INI]
Filename: "{app}\gkill.url"; Section: "InternetShortcut"; Key: "URL"; String: "{code:GetGkillURL}"

[Icons]
Name: "{autoprograms}\gkill"; Filename: "{app}\gkill.url"; IconFilename: "{app}\gkill_server.exe"

[Registry]
Root: HKCU; Subkey: "Software\gkill\installer"; ValueType: string; ValueName: "GkillHomeDir"; ValueData: "{code:GetGkillHomeDir}"; Flags: uninsdeletekey

[Run]
Filename: "{code:GetGkillURL}"; Description: "{cm:OpenGkill}"; Flags: postinstall shellexec nowait skipifsilent

[UninstallRun]
; AI アプリが起動した gkill（MCP サーバ）を止める。開いたままだと exe が使用中で消せない
Filename: "{app}\gkill_server.exe"; Parameters: "ai_clients stop{code:GetHomeArgs}"; WorkingDir: "{app}"; Flags: runhidden waituntilterminated; RunOnceId: "StopAIClients"
; gkill が書いたままの AI 連携の設定項目だけを削除する（書き換えられた項目は残す。ADR-1005）
Filename: "{app}\gkill_server.exe"; Parameters: "ai_clients remove --managed{code:GetHomeArgs}"; WorkingDir: "{app}"; Flags: runhidden waituntilterminated; RunOnceId: "RemoveAIClients"
Filename: "{app}\gkill_server.exe"; Parameters: "autostart unregister{code:GetServerArgs}"; WorkingDir: "{app}"; Flags: runhidden waituntilterminated; RunOnceId: "UnregisterAutostart"
; install_tools が置いたもの（ffmpeg など）は、記録を残すときも消す。サーバを止めた後に行う（動いている間は変換の途中の ffmpeg を消せない）
Filename: "{app}\gkill_server.exe"; Parameters: "install_tools all --remove{code:GetHomeArgs}"; WorkingDir: "{app}"; Flags: runhidden waituntilterminated; RunOnceId: "RemoveTools"

[UninstallDelete]
Type: files; Name: "{app}\gkill.url"

[Code]
const
  UninstallKey = 'Software\Microsoft\Windows\CurrentVersion\Uninstall\{#AppIdGuid}_is1';
  InstallerKey = 'Software\gkill\installer';
  // 保守ページの選択肢の並び
  MaintIndexPlugins = 1;
  MaintIndexAI = 2;
  MaintIndexTools = 3;
  MaintIndexUninstall = 4;

var
  AccountPage: TInputQueryWizardPage;
  PasswordlessCheck: TNewCheckBox;
  MaintenancePage: TInputOptionWizardPage;
  InstalledVersion: String;
  IsMaintenance: Boolean;
  LaunchedUninstaller: Boolean;
  UninstallHomeDir: String;
  // もうアカウントがあるときに、それをそのまま使うと知らせるページ
  ExistingPage: TOutputMsgMemoWizardPage;
  // 今ある有効な一般の利用者の ID を「, 」でつないだもの（無ければ空）と、その人数
  ExistingUsers: String;
  ExistingUserCount: Integer;
  ExistingDetected: Boolean;
  AIPage: TInputOptionWizardPage;
  // AIPage の項目の並びと同じ順の、AI アプリの識別子（ai_clients の --clients に渡す名前）
  AIClientIDs: TArrayOfString;
  AIReadWriteIndex: Integer;
  AIDetected: Boolean;
  AIPageShown: Boolean;
  ToolsPage: TInputOptionWizardPage;
  // ToolsPage の項目の並びと同じ順の、追加ツールの名前（install_tools に渡す名前）と、install_tools が入れたものが今あるか
  ToolIDs: TArrayOfString;
  ToolInstalled: array of Boolean;
  ToolsDetected: Boolean;
  ToolsPageShown: Boolean;
  // 「意味検索用のデータを毎日作る」のチェックの位置（出していなければ -1）と、そのタスクが今登録されているか。
  // 位置は ToolIDs と同じ並びに入れ、そこの名前は空にする（install_tools に渡さない）
  SemanticTaskIndex: Integer;
  SemanticTaskRegistered: Boolean;
  // install_tools・autostart が出した失敗の理由
  ToolsError: String;
  // 「ログを保管する」のチェック（[Tasks] の archivesources。plugins.generated.iss）を利用者に見せたか
  ArchiveTaskShown: Boolean;
  // 上書きの前に、AI アプリが動かしていた gkill を止めたか（終わりの画面で AI アプリを開き直すよう案内する）
  AIProcessesStopped: Boolean;
  // 入れたプラグインのデータの入れ方を出すページ（終わりの画面の前）と、出す文があるか
  GuidePage: TOutputMsgMemoWizardPage;
  GuideLoaded: Boolean;

function TestParam(const Name: String): String;
begin
  Result := ExpandConstant('{param:' + Name + '|}');
end;

// gkill_server へ渡す、試験用の引数（無ければ空）。本番のインストールでは何も付かない。
// ai_clients と install_tools にはこちらを渡す（--task_name に対応していないので、GetServerArgs を渡すと失敗する）
function GetHomeArgs(Param: String): String;
begin
  Result := '';
  if TestParam('GKILLHOME') <> '' then
    Result := ' --gkill_home_dir ' + AddQuotes(TestParam('GKILLHOME'));
end;

// setup と autostart へ渡す、試験用の引数（無ければ空）
function GetServerArgs(Param: String): String;
begin
  Result := GetHomeArgs('');
  if TestParam('GKILLADDRESS') <> '' then
    Result := Result + ' --address ' + AddQuotes(TestParam('GKILLADDRESS'));
  if TestParam('GKILLTASK') <> '' then
    Result := Result + ' --task_name ' + AddQuotes(TestParam('GKILLTASK'));
end;

function GetGkillURL(Param: String): String;
begin
  if TestParam('GKILLADDRESS') <> '' then
    Result := 'http://' + TestParam('GKILLADDRESS') + '/'
  else
    Result := 'http://localhost:9999/';
end;

function GetGkillHomeDir(Param: String): String;
begin
  if TestParam('GKILLHOME') <> '' then
    Result := TestParam('GKILLHOME')
  else
    Result := ExpandConstant('{%USERPROFILE}') + '\gkill';
end;

function InitializeSetup(): Boolean;
begin
  IsMaintenance := RegQueryStringValue(HKCU, UninstallKey, 'DisplayVersion', InstalledVersion);
  Result := True;
end;

procedure InitializeWizard();
begin
  if IsMaintenance then
  begin
    MaintenancePage := CreateInputOptionPage(wpWelcome, CustomMessage('MaintTitle'),
      FmtMessage(CustomMessage('MaintDescription'), [InstalledVersion, '{#AppVersion}']), '', True, False);
    if InstalledVersion = '{#AppVersion}' then
      MaintenancePage.Add(CustomMessage('MaintRepair'))
    else
      MaintenancePage.Add(FmtMessage(CustomMessage('MaintUpdate'), ['{#AppVersion}']));
    MaintenancePage.Add(CustomMessage('MaintPlugins'));
    MaintenancePage.Add(CustomMessage('MaintAI'));
    MaintenancePage.Add(CustomMessage('MaintTools'));
    MaintenancePage.Add(CustomMessage('MaintUninstall'));
    MaintenancePage.SelectedValueIndex := 0;
    // 無人の試験で「プラグインを追加・削除する」「AI 連携の設定を変える」を選ぶため（/GKILLMAINT=plugins|ai）
    if TestParam('GKILLMAINT') = 'plugins' then
      MaintenancePage.SelectedValueIndex := MaintIndexPlugins
    else if TestParam('GKILLMAINT') = 'ai' then
      MaintenancePage.SelectedValueIndex := MaintIndexAI;
  end;

  // 中身（今あるアカウント）は、ページを出す直前に setup detect で埋める
  ExistingPage := CreateOutputMsgMemoPage(wpWelcome, CustomMessage('ExistingTitle'), CustomMessage('ExistingDescription'), '', '');

  AccountPage := CreateInputQueryPage(wpSelectComponents, CustomMessage('AccountTitle'), CustomMessage('AccountDescription'), '');
  AccountPage.Add(CustomMessage('AccountUserID'), False);
  AccountPage.Add(CustomMessage('AccountPassword'), True);
  AccountPage.Add(CustomMessage('AccountPasswordRetype'), True);
  AccountPage.Add(CustomMessage('AccountAdminPassword'), True);
  AccountPage.Add(CustomMessage('AccountAdminPasswordRetype'), True);
  AccountPage.Values[0] := Lowercase(GetUserNameString());
  PasswordlessCheck := TNewCheckBox.Create(AccountPage);
  PasswordlessCheck.Parent := AccountPage.Surface;
  PasswordlessCheck.Top := AccountPage.Edits[4].Top + AccountPage.Edits[4].Height + ScaleY(10);
  PasswordlessCheck.Width := AccountPage.SurfaceWidth;
  PasswordlessCheck.Caption := CustomMessage('AccountPasswordless');
  PasswordlessCheck.Checked := True;

  // 中身（入っている AI アプリ）は、ページを出す直前に detect で埋める
  AIPage := CreateInputOptionPage(AccountPage.ID, CustomMessage('AITitle'), CustomMessage('AIDescription'),
    CustomMessage('AISubCaption'), False, False);
  // 中身（入れられるもの）は、ページを出す直前に install_tools --list で埋める
  ToolsPage := CreateInputOptionPage(AIPage.ID, CustomMessage('ToolsTitle'), CustomMessage('ToolsDescription'),
    CustomMessage('ToolsSubCaption'), False, False);

  // 中身は setup が終わった後に LoadPluginGuide で埋める
  GuidePage := CreateOutputMsgMemoPage(wpInfoAfter, CustomMessage('GuideTitle'), CustomMessage('GuideDescription'), CustomMessage('GuideSubCaption'), '');
end;

// detect の1行（client=… installed=1 … kind=…）から、名前の値を取り出す
function DetectField(Line, Name: String): String;
var
  P: Integer;
begin
  Result := '';
  Line := ' ' + Line + ' ';
  P := Pos(' ' + Name + '=', Line);
  if P = 0 then
    exit;
  Result := Copy(Line, P + Length(Name) + 2, Length(Line));
  Result := Copy(Result, 1, Pos(' ', Result) - 1);
end;

function AIClientLabel(ID: String): String;
begin
  if ID = 'claude_desktop' then
    Result := 'Claude Desktop'
  else if ID = 'claude_code' then
    Result := 'Claude Code'
  else if ID = 'codex' then
    Result := CustomMessage('AIClientCodex')
  else if ID = 'antigravity' then
    Result := 'Antigravity'
  else
    Result := ID;
end;

// これから入れるバージョンの gkill_server.exe を {tmp} に出す（調べるためだけに使う）
function ExtractServer(): Boolean;
begin
  Result := FileExists(ExpandConstant('{tmp}\gkill_server.exe'));
  if Result then
    exit;
  try
    ExtractTemporaryFile('gkill_server.exe');
    Result := True;
  except
    Log('gkill_server.exe を取り出せません: ' + GetExceptionMessage);
  end;
end;

// 今あるアカウントを、これから入れるバージョンの gkill_server（{tmp} に出す）の setup detect で調べる。1回だけ行う。
// クイックで作るか・そのまま使うかを決めるのは setup で、ここは知らせることと、カスタムの入力欄に今の ID を入れておくことだけ
procedure DetectExistingUsers();
var
  Output: TExecOutput;
  ResultCode: Integer;
  I: Integer;
  Line: String;
begin
  if ExistingDetected then
    exit;
  ExistingDetected := True;
  // 記録の保存先がまだ無い PC では、exe を取り出して調べるまでもない
  if (not DirExists(GetGkillHomeDir(''))) or (not ExtractServer()) then
    exit;
  if (not ExecAndCaptureOutput(ExpandConstant('{tmp}\gkill_server.exe'), 'setup detect' + GetHomeArgs(''),
      ExpandConstant('{tmp}'), SW_HIDE, ewWaitUntilTerminated, ResultCode, Output)) or (ResultCode <> 0) then
  begin
    Log('setup detect に失敗しました');
    exit;
  end;
  for I := 0 to GetArrayLength(Output.StdOut) - 1 do
  begin
    Line := Output.StdOut[I];
    if Pos('user_id=', Line) <> 1 then
      continue;
    Line := Copy(Line, Length('user_id=') + 1, Length(Line));
    if ExistingUserCount > 0 then
      ExistingUsers := ExistingUsers + ', ';
    ExistingUsers := ExistingUsers + Line;
    ExistingUserCount := ExistingUserCount + 1;
  end;
  if ExistingUserCount = 0 then
    exit;
  ExistingPage.RichEditViewer.Lines.Text := FmtMessage(CustomMessage('ExistingMessage'), [ExistingUsers]);
  if ExistingUserCount = 1 then
    AccountPage.Values[0] := ExistingUsers;
end;

// 入っている AI アプリを、これから入れるバージョンの gkill_server（{tmp} に出す）の detect で調べ、AIPage に並べる。
// 判定（入っているか・gkill が書いたままか）は detect が持ち、ここは並べるだけ。1回だけ行う
procedure DetectAIClients();
var
  Output: TExecOutput;
  ResultCode: Integer;
  I: Integer;
  Index: Integer;
  Line: String;
  Kind: String;
begin
  if AIDetected then
    exit;
  AIDetected := True;
  SetArrayLength(AIClientIDs, 0);
  if not ExtractServer() then
    exit;
  if (not ExecAndCaptureOutput(ExpandConstant('{tmp}\gkill_server.exe'), 'ai_clients detect' + GetHomeArgs(''),
      ExpandConstant('{tmp}'), SW_HIDE, ewWaitUntilTerminated, ResultCode, Output)) or (ResultCode <> 0) then
  begin
    Log('ai_clients detect に失敗しました');
    exit;
  end;
  Kind := '';
  for I := 0 to GetArrayLength(Output.StdOut) - 1 do
  begin
    Line := Output.StdOut[I];
    Log(Line);
    if DetectField(Line, 'installed') <> '1' then
      continue;
    Index := AIPage.Add(AIClientLabel(DetectField(Line, 'client')));
    SetArrayLength(AIClientIDs, Index + 1);
    AIClientIDs[Index] := DetectField(Line, 'client');
    // いまつないでいるもの（gkill が書いたまま）にはチェックを入れておく
    if DetectField(Line, 'registered') = 'managed' then
    begin
      AIPage.Values[Index] := True;
      if DetectField(Line, 'kind') <> '' then
        Kind := DetectField(Line, 'kind');
    end;
  end;
  if GetArrayLength(AIClientIDs) = 0 then
    exit;
  AIPage.CheckListBox.AddGroup(CustomMessage('AIKindGroup'), '', 0, nil);
  AIPage.CheckListBox.AddRadioButton(CustomMessage('AIKindRead'), '', 1, Kind <> 'readwrite', True, nil);
  AIReadWriteIndex := AIPage.CheckListBox.AddRadioButton(CustomMessage('AIKindReadWrite'), '', 1, Kind = 'readwrite', True, nil);
end;

// 追加ツールのチェックの文言。大きさとバージョンは install_tools --list の値を出す
function ToolLabel(ID, Line: String): String;
var
  Megabytes: String;
begin
  Megabytes := IntToStr((StrToIntDef(DetectField(Line, 'download_bytes'), 0) + 500000) div 1000000);
  if ID = 'semantic' then
  begin
    if (DetectField(Line, 'source') = 'gkill') and (DetectField(Line, 'update') <> '1') then
      Result := FmtMessage(CustomMessage('ToolSemanticInstalled'), [DetectField(Line, 'version')])
    else
      Result := FmtMessage(CustomMessage('ToolSemantic'), [Megabytes]);
  end
  else if ID = 'semantic_image' then
  begin
    if (DetectField(Line, 'source') = 'gkill') and (DetectField(Line, 'update') <> '1') then
      Result := CustomMessage('ToolSemanticImageInstalled')
    else
      Result := FmtMessage(CustomMessage('ToolSemanticImage'), [Megabytes]);
  end
  else if ID = 'vips' then
  begin
    if (DetectField(Line, 'source') = 'gkill') and (DetectField(Line, 'update') <> '1') then
      Result := FmtMessage(CustomMessage('ToolVipsInstalled'), [DetectField(Line, 'version')])
    else if DetectField(Line, 'source') = 'system' then
      Result := FmtMessage(CustomMessage('ToolVipsSystem'), [Megabytes])
    else
      Result := FmtMessage(CustomMessage('ToolVips'), [Megabytes]);
  end
  else if ID <> 'ffmpeg' then
    Result := ID
  else if (DetectField(Line, 'source') = 'gkill') and (DetectField(Line, 'update') <> '1') then
    Result := FmtMessage(CustomMessage('ToolFFmpegInstalled'), [DetectField(Line, 'version')])
  else if DetectField(Line, 'source') = 'system' then
    Result := FmtMessage(CustomMessage('ToolFFmpegSystem'), [Megabytes])
  else
    Result := FmtMessage(CustomMessage('ToolFFmpeg'), [Megabytes]);
end;

// 追加ツールの短い名前（「インストール準備完了」の一覧と、進み具合の表示に使う）
function ToolName(ID: String): String;
begin
  if ID = 'semantic' then
    Result := CustomMessage('ToolSemanticName')
  else if ID = 'semantic_image' then
    Result := CustomMessage('ToolSemanticImageName')
  else if ID = 'vips' then
    Result := CustomMessage('ToolVipsName')
  else
    Result := ID;
end;

// 意味検索用のデータを毎日作るタスクが、今登録されているかを調べる
procedure DetectSemanticTask();
var
  Output: TExecOutput;
  ResultCode: Integer;
  I: Integer;
begin
  SemanticTaskRegistered := False;
  if (not ExecAndCaptureOutput(ExpandConstant('{tmp}\gkill_server.exe'), 'autostart status' + GetServerArgs(''),
      ExpandConstant('{tmp}'), SW_HIDE, ewWaitUntilTerminated, ResultCode, Output)) or (ResultCode <> 0) then
  begin
    Log('autostart status に失敗しました');
    exit;
  end;
  for I := 0 to GetArrayLength(Output.StdOut) - 1 do
  begin
    Log(Output.StdOut[I]);
    if DetectField(Output.StdOut[I], 'task') = 'semantic_cache' then
      SemanticTaskRegistered := DetectField(Output.StdOut[I], 'registered') = '1';
  end;
end;

// 追加ツールの状態を、これから入れるバージョンの gkill_server（{tmp} に出す）の install_tools --list で調べ、ToolsPage に並べる。
// 判定（入っているか・入れられるか）は install_tools が持ち、ここは並べるだけ。1回だけ行う
procedure DetectTools();
var
  Output: TExecOutput;
  ResultCode: Integer;
  I: Integer;
  Index: Integer;
  Line: String;
  Installed: Boolean;
begin
  if ToolsDetected then
    exit;
  ToolsDetected := True;
  SetArrayLength(ToolIDs, 0);
  SemanticTaskIndex := -1;
  if not ExtractServer() then
    exit;
  if (not ExecAndCaptureOutput(ExpandConstant('{tmp}\gkill_server.exe'), 'install_tools --list' + GetHomeArgs(''),
      ExpandConstant('{tmp}'), SW_HIDE, ewWaitUntilTerminated, ResultCode, Output)) or (ResultCode <> 0) then
  begin
    Log('install_tools --list に失敗しました');
    exit;
  end;
  for I := 0 to GetArrayLength(Output.StdOut) - 1 do
  begin
    Line := Output.StdOut[I];
    Log(Line);
    if DetectField(Line, 'tool') = '' then
      continue;
    // install_tools が入れたものだけを「入っている」と見る（PATH にあるものは、ここからは外せない）
    Installed := DetectField(Line, 'source') = 'gkill';
    if (not Installed) and (DetectField(Line, 'installable') <> '1') then
      continue;
    // 初めて入れるときは、もうこの PC で使えるものを聞かない（モデルは、下の「毎日作る」を選べるように出す）
    if (not IsMaintenance) and (DetectField(Line, 'installed') = '1') and (DetectField(Line, 'tool') <> 'semantic') then
      continue;
    // AHasInternalChildren（後ろから3つ目）を True にすると、子（毎日作る）のチェックを外しても親のチェックが残る
    Index := ToolsPage.CheckListBox.AddCheckBox(ToolLabel(DetectField(Line, 'tool'), Line), '', 0, Installed, True, True, True, nil);
    SetArrayLength(ToolIDs, Index + 1);
    SetArrayLength(ToolInstalled, Index + 1);
    ToolIDs[Index] := DetectField(Line, 'tool');
    ToolInstalled[Index] := Installed;
    if ToolIDs[Index] <> 'semantic' then
      continue;
    // モデルの子として置く。モデルを選ぶと一緒にオンになり、モデルを外すと一緒に外れる（モデルだけを選ぶこともできる）
    DetectSemanticTask();
    SemanticTaskIndex := ToolsPage.CheckListBox.AddCheckBox(CustomMessage('SemanticTask'), '', 1,
      Installed and SemanticTaskRegistered, True, False, True, nil);
    SetArrayLength(ToolIDs, SemanticTaskIndex + 1);
    SetArrayLength(ToolInstalled, SemanticTaskIndex + 1);
    ToolIDs[SemanticTaskIndex] := '';
    ToolInstalled[SemanticTaskIndex] := False;
  end;
end;

function ShouldSkipPage(PageID: Integer): Boolean;
begin
  Result := False;
  if PageID = ExistingPage.ID then
  begin
    // 保守はいつも今のアカウントのまま。無人実行では見る人がいない
    if IsMaintenance or WizardSilent then
      Result := True
    else
    begin
      DetectExistingUsers();
      Result := ExistingUserCount = 0;
    end;
  end
  else if PageID = GuidePage.ID then
    // プラグインを入れなかったとき・更新と修復（setup が文を書かない）と、見る人のいない無人実行では出さない
    Result := WizardSilent or (not GuideLoaded)
  else if PageID = AIPage.ID then
  begin
    // 保守では「AI 連携の設定を変える」を選んだときだけ。入っている AI アプリが無ければ出さない
    if IsMaintenance and (MaintenancePage.SelectedValueIndex <> MaintIndexAI) then
      Result := True
    else
    begin
      DetectAIClients();
      Result := GetArrayLength(AIClientIDs) = 0;
    end;
  end
  else if PageID = ToolsPage.ID then
  begin
    // 保守では「追加ツールをインストール・削除する」を選んだときだけ。更新・修復と無人実行では触らない。出すものが無ければ出さない
    if WizardSilent or (IsMaintenance and (MaintenancePage.SelectedValueIndex <> MaintIndexTools)) then
      Result := True
    else
    begin
      DetectTools();
      Result := GetArrayLength(ToolIDs) = 0;
    end;
  end
  else if IsMaintenance then
  begin
    // 保守では「プラグインを追加・削除する」を選んだときだけ、プラグインの選択と「ログを保管する」のチェックを出す
    // （更新・修復のたびに出すと、利用者がプラグインの設定画面で変えた値を、前回のチェックで上書きしてしまう）
    if (PageID = wpSelectComponents) or (PageID = wpSelectTasks) then
      Result := MaintenancePage.SelectedValueIndex <> MaintIndexPlugins
    else if PageID = AccountPage.ID then
      Result := True;
  end
  else if PageID = AccountPage.ID then
    // 試験用の入力ファイルを渡されたら、この画面の入力は使わない
    Result := (WizardSetupType(False) <> 'custom') or (TestParam('GKILLACCOUNTFILE') <> '');
end;

// 入力欄の確認だけ（形の検査そのものは gkill_server setup が行う）
function NextButtonClick(CurPageID: Integer): Boolean;
var
  UninstallString: String;
  ResultCode: Integer;
begin
  Result := True;
  if IsMaintenance and (CurPageID = MaintenancePage.ID) and (MaintenancePage.SelectedValueIndex = MaintIndexUninstall) then
  begin
    if RegQueryStringValue(HKCU, UninstallKey, 'UninstallString', UninstallString) then
      ShellExec('', RemoveQuotes(UninstallString), '', '', SW_SHOWNORMAL, ewNoWait, ResultCode);
    LaunchedUninstaller := True;
    WizardForm.Close;
    Result := False;
  end
  else if (not IsMaintenance) and (CurPageID = AccountPage.ID) then
  begin
    if Trim(AccountPage.Values[0]) = '' then
    begin
      SuppressibleMsgBox(CustomMessage('AccountErrorUserID'), mbError, MB_OK, IDOK);
      Result := False;
    end
    // パスワードなしのチェックを入れるなら空欄でよい（setup がクイックと同じく乱数のパスワードを設定して捨てる。ADR-1004）
    else if (AccountPage.Values[1] = '') and (not PasswordlessCheck.Checked) then
    begin
      SuppressibleMsgBox(CustomMessage('AccountErrorPassword'), mbError, MB_OK, IDOK);
      Result := False;
    end
    else if AccountPage.Values[1] <> AccountPage.Values[2] then
    begin
      SuppressibleMsgBox(CustomMessage('AccountErrorPasswordMismatch'), mbError, MB_OK, IDOK);
      Result := False;
    end
    else if AccountPage.Values[3] <> AccountPage.Values[4] then
    begin
      SuppressibleMsgBox(CustomMessage('AccountErrorAdminPasswordMismatch'), mbError, MB_OK, IDOK);
      Result := False;
    end
    // 決めるパスワードは 8 文字以上（画面の MIN_PASSWORD_LENGTH・setup の setupMinPasswordLength と同じ）。空欄は上のとおり
    else if ((AccountPage.Values[1] <> '') and (Length(AccountPage.Values[1]) < 8)) or ((AccountPage.Values[3] <> '') and (Length(AccountPage.Values[3]) < 8)) then
    begin
      SuppressibleMsgBox(CustomMessage('AccountErrorPasswordTooShort'), mbError, MB_OK, IDOK);
      Result := False;
    end;
  end;
end;

procedure CancelButtonClick(CurPageID: Integer; var Cancel, Confirm: Boolean);
begin
  if LaunchedUninstaller then
    Confirm := False;
end;

// ファイルをコピーする前に、動いている gkill を止める（動いたままだと exe を上書きできない）。
// ログオン時タスクのサーバに加えて、AI アプリが起動した gkill（MCP サーバ）も止める。AI アプリを開いたままだと、
// それが exe を使用中にしていて、上書きが「使用中」で止まる（無人実行なら中止で終わる）。
// 止めるのは、これから入れるバージョン（{tmp} に出す）の ai_clients stop に {app} の exe を渡して行う（前のバージョンには stop が無い）
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  ResultCode: Integer;
  Output: TExecOutput;
  I: Integer;
begin
  Result := '';
  if FileExists(ExpandConstant('{app}\gkill_server.exe')) then
  begin
    if (not Exec(ExpandConstant('{app}\gkill_server.exe'), 'autostart stop' + GetServerArgs(''), ExpandConstant('{app}'),
        SW_HIDE, ewWaitUntilTerminated, ResultCode)) or (ResultCode <> 0) then
    begin
      Result := CustomMessage('StopFailed');
      exit;
    end;
    if not FileExists(ExpandConstant('{tmp}\gkill_server.exe')) then
      ExtractTemporaryFile('gkill_server.exe');
    if (not ExecAndCaptureOutput(ExpandConstant('{tmp}\gkill_server.exe'), 'ai_clients stop --exe ' + AddQuotes(ExpandConstant('{app}\gkill_server.exe')) + GetHomeArgs(''),
        ExpandConstant('{tmp}'), SW_HIDE, ewWaitUntilTerminated, ResultCode, Output)) or (ResultCode <> 0) then
    begin
      Result := CustomMessage('AIStopFailed');
      exit;
    end;
    for I := 0 to GetArrayLength(Output.StdOut) - 1 do
    begin
      Log(Output.StdOut[I]);
      if Pos('stopped ', Output.StdOut[I]) = 1 then
        AIProcessesStopped := True;
    end;
  end;
end;

procedure CurPageChanged(CurPageID: Integer);
begin
  if CurPageID = AIPage.ID then
    AIPageShown := True;
  if CurPageID = ToolsPage.ID then
    ToolsPageShown := True;
  // 無人実行（/VERYSILENT）でもページは通るので、画面を出したときだけフラグを立てる（無人では config.json に触らない）
  if (CurPageID = wpSelectTasks) and (not WizardSilent) then
    ArchiveTaskShown := True;
  if (CurPageID = wpFinished) and AIProcessesStopped then
    WizardForm.FinishedLabel.Caption := WizardForm.FinishedLabel.Caption + #13#10#13#10 + CustomMessage('AIAppsRestart');
end;

// AI 連携のページで選ばれたことを setup の引数にする。ページを出さなかったら何も渡さない（setup は AI 連携に触らない）。
// 無人実行（/VERYSILENT）でも Inno は画面を出さずにページを通り CurPageChanged を呼ぶので、AIPageShown が立ち、
// 何もチェックしていない選択（＝全部外す）になる。無人実行で /GKILLAI があればそちらを先に見る
function AIClientsParams(): String;
var
  I: Integer;
  List: String;
begin
  Result := '';
  if WizardSilent and (TestParam('GKILLAI') <> '') then
    Result := ' --ai_clients "' + TestParam('GKILLAI') + '" --ai_kind read'
  else if AIPageShown then
  begin
    List := '';
    for I := 0 to GetArrayLength(AIClientIDs) - 1 do
      if AIPage.Values[I] then
      begin
        if List <> '' then
          List := List + ',';
        List := List + AIClientIDs[I];
      end;
    // 空でも引用符で渡す（空のまま並べると、次の --ai_kind が値として扱われてしまう）。空は「全部解除する」
    Result := ' --ai_clients "' + List + '"';
    if AIPage.CheckListBox.Checked[AIReadWriteIndex] then
      Result := Result + ' --ai_kind readwrite'
    else
      Result := Result + ' --ai_kind read';
  end;
end;

// 「インストール準備完了」の一覧に出す、AI 連携のページで選んだもの（つなぐアプリと許す操作）。
// ページを出さなかったら（AI アプリが無い・保守で別のことを選んだ）空
function AIMemo(Space, NewLine: String): String;
var
  I: Integer;
  AIInfo: String;
begin
  Result := '';
  if not AIPageShown then
    exit;
  AIInfo := '';
  for I := 0 to GetArrayLength(AIClientIDs) - 1 do
    if AIPage.Values[I] then
      AIInfo := AIInfo + Space + AIClientLabel(AIClientIDs[I]) + NewLine;
  if AIInfo = '' then
    AIInfo := Space + CustomMessage('AIMemoNone') + NewLine
  else if AIPage.CheckListBox.Checked[AIReadWriteIndex] then
    AIInfo := AIInfo + Space + CustomMessage('AIKindGroup') + ': ' + CustomMessage('AIKindReadWrite') + NewLine
  else
    AIInfo := AIInfo + Space + CustomMessage('AIKindGroup') + ': ' + CustomMessage('AIKindRead') + NewLine;
  Result := CustomMessage('AIMemoTitle') + NewLine + AIInfo + NewLine;
end;

// 同じ一覧に出す、追加ツールのページで選んだもの。ページを出さなかったら空
function ToolsMemo(Space, NewLine: String): String;
var
  I: Integer;
  ToolsInfo: String;
begin
  Result := '';
  if not ToolsPageShown then
    exit;
  ToolsInfo := '';
  for I := 0 to GetArrayLength(ToolIDs) - 1 do
    if ToolsPage.Values[I] then
    begin
      if I = SemanticTaskIndex then
        ToolsInfo := ToolsInfo + Space + CustomMessage('SemanticTaskName') + NewLine
      else
        ToolsInfo := ToolsInfo + Space + ToolName(ToolIDs[I]) + NewLine;
    end;
  if ToolsInfo = '' then
    ToolsInfo := Space + CustomMessage('ToolsMemoNone') + NewLine;
  Result := CustomMessage('ToolsMemoTitle') + NewLine + ToolsInfo;
end;

// 「インストール準備完了」の一覧。デフォルトの内容に、AI 連携と追加ツールで選んだものを足す
function UpdateReadyMemo(Space, NewLine, MemoUserInfoInfo, MemoDirInfo, MemoTypeInfo,
  MemoComponentsInfo, MemoGroupInfo, MemoTasksInfo: String): String;
begin
  Result := '';
  if MemoUserInfoInfo <> '' then
    Result := Result + MemoUserInfoInfo + NewLine + NewLine;
  if MemoDirInfo <> '' then
    Result := Result + MemoDirInfo + NewLine + NewLine;
  if MemoTypeInfo <> '' then
    Result := Result + MemoTypeInfo + NewLine + NewLine;
  if (ExistingUserCount > 0) and (WizardSetupType(False) <> 'custom') and (TestParam('GKILLACCOUNTFILE') = '') then
    Result := Result + FmtMessage(CustomMessage('ExistingMemo'), [ExistingUsers]) + NewLine + NewLine;
  if MemoComponentsInfo <> '' then
    Result := Result + MemoComponentsInfo + NewLine + NewLine;
  if MemoGroupInfo <> '' then
    Result := Result + MemoGroupInfo + NewLine + NewLine;
  if MemoTasksInfo <> '' then
    Result := Result + MemoTasksInfo + NewLine + NewLine;
  Result := Result + AIMemo(Space, NewLine) + ToolsMemo(Space, NewLine);
end;

// 「ログを保管する」のチェックを setup の引数にする（ADR-0324）。チェックを見せなかったら何も渡さない
// （setup はプラグインの config.json の archive_sources に触らない。雛形のデフォルトはオン）
function ArchiveSourcesParams(): String;
begin
  Result := '';
  if not ArchiveTaskShown then
    exit;
  if WizardIsTaskSelected('archivesources') then
    Result := ' --plugin_archive_sources on'
  else
    Result := ' --plugin_archive_sources off';
end;

// setup にデータの入れ方を書かせるファイル
function GuideFile(): String;
begin
  Result := ExpandConstant('{tmp}\gkill_plugin_guide.txt');
end;

// 画面で選ばれたことを、gkill_server setup の引数にする
function SetupParams(): String;
var
  AccountFile: String;
  Lines: TArrayOfString;
begin
  Result := 'setup' + GetServerArgs('') +
    ' --launcher ' + AddQuotes(ExpandConstant('{app}\gkill_launcher.exe')) +
    ' --plugins_from ' + AddQuotes(ExpandConstant('{app}\plugins')) +
    // 同梱プラグインの表示の言語はインストーラーの言語に合わせる（[Languages] の名前がそのまま言語コード）。
    // setup は config.json に language が無いときだけ書くので、再インストールで利用者の選択を戻さない
    ' --plugin_language ' + ActiveLanguage +
    ' --plugin_guide_file ' + AddQuotes(GuideFile());
  if IsMaintenance then
  begin
    Result := Result + ' --account keep';
    if MaintenancePage.SelectedValueIndex = MaintIndexPlugins then
      Result := Result + ' --components ' + AddQuotes(WizardSelectedComponents(False))
    else
      Result := Result + ' --plugins keep';
    Result := Result + AIClientsParams() + ArchiveSourcesParams();
    exit;
  end;

  AccountFile := TestParam('GKILLACCOUNTFILE');
  if (AccountFile = '') and (WizardSetupType(False) = 'custom') then
  begin
    // パスワードはコマンドラインに載せない（プロセスの一覧から見える）。{tmp} に書き、setup が読んだら消す
    AccountFile := ExpandConstant('{tmp}\gkill_account.txt');
    SetArrayLength(Lines, 4);
    Lines[0] := 'user_id=' + Trim(AccountPage.Values[0]);
    Lines[1] := 'password=' + AccountPage.Values[1];
    Lines[2] := 'admin_password=' + AccountPage.Values[3];
    if PasswordlessCheck.Checked then
      Lines[3] := 'passwordless_local_login=true'
    else
      Lines[3] := 'passwordless_local_login=false';
    SaveStringsToUTF8File(AccountFile, Lines, False);
  end;
  if AccountFile <> '' then
    Result := Result + ' --account custom --account_file ' + AddQuotes(AccountFile)
  else
    Result := Result + ' --account quick';
  Result := Result + ' --components ' + AddQuotes(WizardSelectedComponents(False)) + AIClientsParams() + ArchiveSourcesParams();
end;

function RunGkillSetup(): Boolean;
var
  Output: TExecOutput;
  ResultCode: Integer;
  I: Integer;
  Text: String;
begin
  WizardForm.StatusLabel.Caption := CustomMessage('RunningSetup');
  if not ExecAndCaptureOutput(ExpandConstant('{app}\gkill_server.exe'), SetupParams(), ExpandConstant('{app}'),
      SW_HIDE, ewWaitUntilTerminated, ResultCode, Output) then
    ResultCode := -1;
  for I := 0 to GetArrayLength(Output.StdOut) - 1 do
    Log(Output.StdOut[I]);
  for I := 0 to GetArrayLength(Output.StdErr) - 1 do
    Log(Output.StdErr[I]);
  if ResultCode <> 0 then
  begin
    Text := '';
    for I := 0 to GetArrayLength(Output.StdErr) - 1 do
      Text := Text + Output.StdErr[I] + #13#10;
    SuppressibleMsgBox(FmtMessage(CustomMessage('SetupFailed'), [Text]), mbError, MB_OK, IDOK);
  end;
  Result := ResultCode = 0;
end;

// setup が書いたデータの入れ方（UTF-8）をページに入れる。ファイルが無ければページを出さない
procedure LoadPluginGuide();
var
  Text: AnsiString;
begin
  if (not FileExists(GuideFile())) or (not LoadStringFromFile(GuideFile(), Text)) then
    exit;
  GuidePage.RichEditViewer.Lines.Text := UTF8Decode(Text);
  GuideLoaded := True;
end;

// install_tools・autostart の出力を1行ずつ受け取り、画面に表示する（ダウンロードが長いので、止まって見えないようにする）。
// 標準エラーの行も同じように届く（Error は、出力を読めなくなったことを示すフラグ）。失敗の理由は「install_tools …」「autostart …」で始まる1行に出る
procedure ShowToolOutput(const S: String; const Error, FirstLine: Boolean);
begin
  Log(S);
  if Error or (Pos('install_tools ', S) = 1) or (Pos('autostart ', S) = 1) then
    ToolsError := Trim(S)
  else if Trim(S) <> '' then
    WizardForm.FilenameLabel.Caption := Trim(S);
end;

// 追加ツールのためのサブコマンドを1つ動かす。失敗しても gkill のインストールは成功のまま。入れ直し方を伝える
function RunToolCommand(Params, StatusText: String): Boolean;
var
  ResultCode: Integer;
begin
  WizardForm.StatusLabel.Caption := StatusText;
  WizardForm.ProgressGauge.Style := npbstMarquee;
  ToolsError := '';
  try
    if not ExecAndLogOutput(ExpandConstant('{app}\gkill_server.exe'), Params,
        ExpandConstant('{app}'), SW_HIDE, ewWaitUntilTerminated, ResultCode, @ShowToolOutput) then
      ResultCode := -1;
  except
    ToolsError := GetExceptionMessage;
    ResultCode := -1;
  end;
  WizardForm.ProgressGauge.Style := npbstNormal;
  WizardForm.FilenameLabel.Caption := '';
  Result := ResultCode = 0;
  if not Result then
  begin
    Log('追加ツールの処理に失敗しました: ' + Params);
    SuppressibleMsgBox(FmtMessage(CustomMessage('ToolsFailed'), [ToolsError]), mbError, MB_OK, IDOK);
  end;
end;

function RunInstallTools(Name, Option, StatusMessage: String): Boolean;
begin
  Result := RunToolCommand('install_tools ' + Name + Option + GetHomeArgs(''), FmtMessage(CustomMessage(StatusMessage), [ToolName(Name)]));
end;

// 意味検索用のデータを毎日作るタスクを登録する（Action = register）・消す（unregister）
procedure RunSemanticTask(Action: String);
begin
  RunToolCommand('autostart ' + Action + '_semantic_cache' + GetServerArgs(''), CustomMessage('SettingSemanticTask'));
end;

// 追加ツールのページで選ばれたとおりにインストール・削除する。ページを出さなかったら何もしない。
// 選んだときは --ignore_path を付ける（PATH のものを使っている PC で選んだら、gkill 専用のものを入れるという意味なので）。
// 毎日作るタスクは、消すならモデルを消す前に（動いている間はモデルのファイルを使用中にしている）、登録するならモデルが入った後に行う
procedure ApplyTools();
var
  I: Integer;
  ModelReady: Boolean;
begin
  if WizardSilent then
  begin
    if TestParam('GKILLSEMANTICTASK') = 'off' then
      RunSemanticTask('unregister');
    ModelReady := True;
    if TestParam('GKILLTOOLS') = 'none' then
      RunInstallTools('all', ' --remove', 'RemovingTool')
    else if TestParam('GKILLTOOLS') <> '' then
      ModelReady := RunInstallTools(TestParam('GKILLTOOLS'), ' --ignore_path', 'InstallingTool');
    if ModelReady and (TestParam('GKILLSEMANTICTASK') = 'on') then
      RunSemanticTask('register');
  end
  else if ToolsPageShown then
  begin
    if SemanticTaskRegistered and ((SemanticTaskIndex < 0) or (not ToolsPage.Values[SemanticTaskIndex])) then
      RunSemanticTask('unregister');
    ModelReady := False;
    for I := 0 to GetArrayLength(ToolIDs) - 1 do
      if I = SemanticTaskIndex then
      begin
        if ModelReady and ToolsPage.Values[I] then
          RunSemanticTask('register');
      end
      else if ToolsPage.Values[I] then
        ModelReady := RunInstallTools(ToolIDs[I], ' --ignore_path', 'InstallingTool')
      else if ToolInstalled[I] then
        RunInstallTools(ToolIDs[I], ' --remove', 'RemovingTool');
  end;
end;

// 追加ツールは setup（gkill の起動まで）が終わってから入れる。先に入れると、ダウンロードの間 gkill が止まったままになる
procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then
    if RunGkillSetup() then
    begin
      LoadPluginGuide();
      ApplyTools();
    end;
end;

// 記録データを消すかは利用者に聞く（デフォルトは残す。無人のアンインストールでも残す）
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
  begin
    if not RegQueryStringValue(HKCU, InstallerKey, 'GkillHomeDir', UninstallHomeDir) then
      UninstallHomeDir := '';
  end
  else if (CurUninstallStep = usPostUninstall) and (UninstallHomeDir <> '') and DirExists(UninstallHomeDir) then
  begin
    if SuppressibleMsgBox(FmtMessage(CustomMessage('DeleteDataConfirm'), [UninstallHomeDir]),
        mbConfirmation, MB_YESNO or MB_DEFBUTTON2, IDNO) = IDYES then
      DelTree(UninstallHomeDir, True, True, True);
  end;
end;
