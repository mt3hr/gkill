export enum GkillMessageCodes {
    copied_notification_id = "MSG900001",
    copied_tag_id = "MSG900002",
    copied_text_id = "MSG900003",
    copied_timeis_id = "MSG900004",
    copied_git_commit_log_id = "MSG900005",
    copied_idf_kyou_id = "MSG900006",
    saved_kftls = "MSG900007",
    copied_kmemo_id = "MSG900008",
    copied_lantana_id = "MSG900009",
    copied_mi_id = "MSG900010",
    copied_nlog_id = "MSG900011",
    copied_rekyou_id = "MSG900012",
    set_admin_password_request = "MSG900013",
    copied_lan_set_password_link = "MSG900014",
    copied_over_lan_set_password_link = "MSG900015",
    copied_urlog_id = "MSG900016",
    added_account = "MSG900017",
    copied_kc_id = "MSG900018",
    saved_shared_data = "MSG900019",
    do_reload = "MSG900020",
    requested_reload = "MSG9000021",
    start_export_kyous = "MSG9000022",
    finish_export_kyous = "MSG9000023",
    copied_kyou_content = "MSG9000024",
    skipped_duplicated_shared_data = "MSG9000025",
    // エラー表示の「詳細をコピー」が成功したとき
    copied_error_detail = "MSG9000026",
    // 付随データ（テキスト・通知）の右クリックメニューの「内容コピー」
    copied_text_content = "MSG9000027",
    copied_notification_content = "MSG9000028",
    // 追加した記録を、開いている一覧へその場で挿入できなかったとき（再読込を促す。ADR-0424）
    reload_needed_for_added_kyou = "MSG9000029",
    tag_is_already_attached = "MSG9000030",
    // ログイン・アカウント登録ができてから、最初の画面へ移るまでのあいだ
    now_preparing = "MSG9000031",
    // GPSLog の欄に GPX ではないファイルを入れたとき
    skipped_not_gpx_files = "MSG9000032",
    // メモ帳の保存は成功したが、1件も書かれなかったとき（同じ繰り返しをもう一度保存したなど）
    kftl_no_record_added = "MSG9000033"
}