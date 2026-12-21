package message

const (
	LoginSuccessMessage                     = "MSG000001"
	LogoutSuccessMessage                    = "MSG000002"
	PasswordResetSuccessMessage             = "MSG000003"
	SetNewPasswordSuccessMessage            = "MSG000004"
	AddTagSuccessMessage                    = "MSG000005"
	AddTextSuccessMessage                   = "MSG000006"
	AddKmemoSuccessMessage                  = "MSG000007"
	AddURLogSuccessMessage                  = "MSG000008"
	AddNlogSuccessMessage                   = "MSG000009"
	AddTimeIsSuccessMessage                 = "MSG000010"
	AddLantanaSuccessMessage                = "MSG000011"
	AddKyouInfoSuccessMessage               = "MSG000012"
	AddReKyouSuccessMessage                 = "MSG000013"
	UpdateTagSuccessMessage                 = "MSG000014"
	UpdateTextSuccessMessage                = "MSG000015"
	UpdateKmemoSuccessMessage               = "MSG000016"
	UpdateURLogSuccessMessage               = "MSG000017"
	UpdateNlogSuccessMessage                = "MSG000018"
	UpdateTimeIsSuccessMessage              = "MSG000019"
	UpdateLantanaSuccessMessage             = "MSG000020"
	AddMiSuccessMessage                     = "MSG000021"
	UpdateMiSuccessMessage                  = "MSG000022"
	UpdateKyouInfoSuccessMessage            = "MSG000023"
	UpdateReKyouSuccessMessage              = "MSG000024"
	GetKyousSuccessMessage                  = "MSG000025"
	GetKyouSuccessMessage                   = "MSG000026"
	GetKmemoSuccessMessage                  = "MSG000027"
	GetURLogSuccessMessage                  = "MSG000084"
	GetNlogSuccessMessage                   = "MSG000028"
	GetTimeIsSuccessMessage                 = "MSG000029"
	GetMiSuccessMessage                     = "MSG000030"
	GetLantanaSuccessMessage                = "MSG000031"
	GetReKyouSuccessMessage                 = "MSG000032"
	GetGitCommitLogSuccessMessage           = "MSG000033"
	GetMiBoardNamesSuccessMessage           = "MSG000035"
	GetAllTagNamesSuccessMessage            = "MSG000036"
	GetTagsByTargetIDSuccessMessage         = "MSG000037"
	GetTagHistoriesByTagIDSuccessMessage    = "MSG000038"
	GetTextHistoriesByTextIDSuccessMessage  = "MSG000039"
	GetTextsByTargetIDSuccessMessage        = "MSG000040"
	GetApplicationConfigSuccessMessage      = "MSG000041"
	GetServerConfigSuccessMessage           = "MSG000042"
	UploadFilesSuccessMessage               = "MSG000043"
	UploadGPSLogFilesSuccessMessage         = "MSG000044"
	UpdateAccountStatusSuccessMessage       = "MSG000048"
	UpdateRepositoriesSuccessMessage        = "MSG000049"
	AddAccountSuccessMessage                = "MSG000050"
	GetGPSLogSuccessMessage                 = "MSG000051"
	GetShareKyouListInfosSuccessMessage     = "MSG000053"
	DeleteShareKyouListInfosSuccessMessage  = "MSG000054"
	GetMiSharedTasksSuccessMessage          = "MSG000055"
	AddShareKyouListInfoSuccessMessage      = "MSG000056"
	UpdateApplicationConfigSuccessMessage   = "MSG000057"
	UpdateServerConfigSuccessMessage        = "MSG000059"
	GetRepositoriesSuccessMessage           = "MSG000060"
	GetAllRepNamesSuccessMessage            = "MSG000061"
	GetIDFKyouSuccessMessage                = "MSG000062"
	UpdateIDFKyouSuccessMessage             = "MSG000063"
	UpdateShareKyouListInfoSuccessMessage   = "MSG000064"
	GetPlayingTimeIsSuccessMessage          = "MSG000065"
	AddNotificationSuccessMessage           = "MSG000066"
	OpenDirectorySuccessMessage             = "MSG000067"
	OpenFileSuccessMessage                  = "MSG000068"
	ReloadRepositoriesSuccessMessage        = "MSG000069"
	RebootingMessage                        = "MSG000070"
	TLSFileCreateSuccessMessage             = "MSG000071"
	AddKCSuccessMessage                     = "MSG000072"
	UpdateKCSuccessMessage                  = "MSG000073"
	GetKCSuccessMessage                     = "MSG000074"
	CommitTxSuccessMessage                  = "MSG000075"
	SubmitKFTLTextSuccessMessage            = "MSG000076"
	GetKyousMCPSuccessMessage               = "MSG000077"
	UpdateCacheSuccessMessage               = "MSG000078"
	RegisterGkillNotificationSuccessMessage = "MSG000079"
	BrowseZipContentsSuccessMessage         = "MSG000080"
	AddMiReKyouSuccessMessage               = "MSG000081"
	UpdateMiReKyouSuccessMessage            = "MSG000082"
	GetMiReKyouSuccessMessage               = "MSG000083"
	GetReKyousByTargetIDSuccessMessage      = "MSG000086"
	GetMiReKyousByTargetIDSuccessMessage    = "MSG000087"
	FindKyousPluginWarningMessage           = "MSG000088"
	GetRepInfosMCPSuccessMessage            = "MSG000089"
	// FindKyousRepLoadWarningMessage は「読み込めなかったrepがある」ことの警告。
	// errorsではなくmessagesへ載せる。errorsに載せるとクライアントが検索結果ごと捨てる
	FindKyousRepLoadWarningMessage = "MSG000090"
	// UploadSkillSuccessMessage はスキルを zip で置き換えた（新規に作った）ときのものです。
	UploadSkillSuccessMessage = "MSG000091"
	// WriteSkillFileSuccessMessage はスキル内ファイルを書いたときのものです（MCP の書き込み）。
	WriteSkillFileSuccessMessage = "MSG000092"
	// DeleteSkillSuccessMessage はスキル（またはスキル内ファイル）を消したときのものです。
	DeleteSkillSuccessMessage = "MSG000093"
	// DeleteKyouCascadeSuccessMessage は記録を連鎖して削除した（付随データと参照元を含めて全部消えた）ときのものです。
	DeleteKyouCascadeSuccessMessage = "MSG000094"
	// ExportKyouHTMLSuccessMessage は画面（rykv・タスク）を HTML へ出力できたときのものです。
	ExportKyouHTMLSuccessMessage = "MSG000095"
	// ExportKyouHTMLPartialWarningMessage は出力できたが一部（合計サイズの上限を超えるメディア・読めなかったファイル・
	// プラグインの本文）を含められなかったときの警告です。Level は warning。
	ExportKyouHTMLPartialWarningMessage = "MSG000096"
	// UpdateAccountPasswordlessLocalLoginSuccessMessage は「同じ PC ならパスワード不要」のフラグを付け外しできたときのものです（ADR-0715）。
	UpdateAccountPasswordlessLocalLoginSuccessMessage = "MSG000097"
	// GetSemanticPendingTextsSuccessMessage は意味検索用のデータが未作成の文を返せたときのものです。
	GetSemanticPendingTextsSuccessMessage = "MSG000098"
	// AddSemanticVectorsSuccessMessage は計算したベクトルを受け取れたときのものです。
	AddSemanticVectorsSuccessMessage = "MSG000099"
	// FindKyousSemanticUnavailableWarningMessage は、意味検索のモデルが無い・読めないので探せなかったことの警告です。
	// errors に載せるとクライアントが検索結果ごと捨てるので messages に載せます。
	FindKyousSemanticUnavailableWarningMessage = "MSG000100"
	// FindKyousSemanticDisabledWarningMessage は、意味検索を使わない設定なので探さなかったことの警告です。
	FindKyousSemanticDisabledWarningMessage = "MSG000101"
	// SemanticOperationSuccessMessage は、意味検索の様子・関連する記録・ファイルの API が成功したときのものです。
	SemanticOperationSuccessMessage = "MSG000102"
	// FindKyousSimilarKyouNotFoundWarningMessage は、似た記録を探す元の記録が見つからないので探せなかったことの警告です。
	FindKyousSimilarKyouNotFoundWarningMessage = "MSG000103"
	// FindKyousSimilarKyouNotIndexedWarningMessage は、元の記録の意味検索用のデータがまだ無いので探せなかったことの警告です。
	FindKyousSimilarKyouNotIndexedWarningMessage = "MSG000104"
	// FindKyousSimilarKyouNotSearchableWarningMessage は、元の記録に比べられる文や画像が無いので探せなかったことの警告です。
	FindKyousSimilarKyouNotSearchableWarningMessage = "MSG000105"
	// URLogPageNotFetchedWarningMessage は、ブックマークは保存したが、ページを取得できず題名・説明・画像を埋められなかったことの警告です。
	URLogPageNotFetchedWarningMessage = "MSG000106"
)
