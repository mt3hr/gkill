

import { restore_reserved_struct_names } from '@/classes/datas/config/reserved-struct-names'
import { ApplicationConfig } from "../datas/config/application-config"
import { ServerConfig } from "../datas/config/server-config"
import { FOLDABLE_STRUCT_ROOT_KEY } from "@/pages/views/foldable-struct-model"
import type { AddAccountRequest } from "./req_res/add-account-request"
import type { AddAccountResponse } from "./req_res/add-account-response"
import type { AddKmemoRequest } from "./req_res/add-kmemo-request"
import type { AddKmemoResponse } from "./req_res/add-kmemo-response"
import type { AddKCRequest } from "./req_res/add-kc-request"
import type { AddKCResponse } from "./req_res/add-kc-response"
import type { AddLantanaRequest } from "./req_res/add-lantana-request"
import type { AddLantanaResponse } from "./req_res/add-lantana-response"
import type { AddMiRequest } from "./req_res/add-mi-request"
import type { AddMiResponse } from "./req_res/add-mi-response"
import type { AddNlogRequest } from "./req_res/add-nlog-request"
import type { AddNlogResponse } from "./req_res/add-nlog-response"
import type { AddReKyouRequest } from "./req_res/add-re-kyou-request"
import type { AddReKyouResponse } from "./req_res/add-re-kyou-response"
import type { AddMiReKyouRequest } from "./req_res/add-mi-re-kyou-request"
import type { AddMiReKyouResponse } from "./req_res/add-mi-re-kyou-response"
import type { AddShareKyouListInfoRequest } from "./req_res/add-share-kyou-list-infos-request"
import { AddShareKyouListInfoResponse } from "./req_res/add-share-kyou-list-info-response"
import type { AddTagRequest } from "./req_res/add-tag-request"
import type { AddTagResponse } from "./req_res/add-tag-response"
import type { AddTextRequest } from "./req_res/add-text-request"
import type { AddTextResponse } from "./req_res/add-text-response"
import type { AddTimeisRequest } from "./req_res/add-timeis-request"
import type { AddTimeisResponse } from "./req_res/add-timeis-response"
import type { AddURLogRequest } from "./req_res/add-ur-log-request"
import type { AddURLogResponse } from "./req_res/add-ur-log-response"
import type { DeleteShareKyouListInfosRequest } from "./req_res/delete-share-kyou-list-infos-request"
import { DeleteShareKyouListInfosResponse } from "./req_res/delete-share-kyou-list-infos-response"
import type { GenerateTLSFileRequest } from "./req_res/generate-tls-file-request"
import type { GenerateTLSFileResponse } from "./req_res/generate-tls-file-response"
import type { GetAllTagNamesRequest } from "./req_res/get-all-tag-names-request"
import { GetAllTagNamesResponse } from "./req_res/get-all-tag-names-response"
import { GetApplicationConfigRequest } from "./req_res/get-application-config-request"
import { GetApplicationConfigResponse } from "./req_res/get-application-config-response"
import type { GetGitCommitLogRequest } from "./req_res/get-git-commit-log-request"
import { GetGitCommitLogResponse } from "./req_res/get-git-commit-log-response"
import type { GetGPSLogRequest } from "./req_res/get-gps-log-request"
import { GetGPSLogResponse } from "./req_res/get-gps-log-response"
import type { GetKmemoRequest } from "./req_res/get-kmemo-request"
import { GetKmemoResponse } from "./req_res/get-kmemo-response"
import type { GetKCRequest } from "./req_res/get-kc-request"
import { GetKCResponse } from "./req_res/get-kc-response"
import type { GetKyouRequest } from "./req_res/get-kyou-request"
import { GetKyouResponse } from "./req_res/get-kyou-response"
import type { GetKyousRequest } from "./req_res/get-kyous-request"
import { GetKyousResponse } from "./req_res/get-kyous-response"
import type { GetSemanticStatusRequest } from './req_res/get-semantic-status-request'
import { GetSemanticStatusResponse } from './req_res/get-semantic-status-response'
import type { StartSemanticCacheRequest } from './req_res/start-semantic-cache-request'
import { StartSemanticCacheResponse } from './req_res/start-semantic-cache-response'
import type { StopSemanticCacheRequest } from './req_res/stop-semantic-cache-request'
import { StopSemanticCacheResponse } from './req_res/stop-semantic-cache-response'
import { GetKyousMCPRequest } from "./req_res/get-kyous-mcp-request"
import { GetKyousMCPResponse } from "./req_res/get-kyous-mcp-response"
import { kyou_mcp_dto_from_typed_kyou, type KyouMCPDTO } from "./req_res/kyou-mcp-dto"
import type { GetLantanaRequest } from "./req_res/get-lantana-request"
import { GetLantanaResponse } from "./req_res/get-lantana-response"
import type { GetMiBoardRequest } from "./req_res/get-mi-board-request"
// 出力用 API（GkillAPIForExportedKyou）が埋め込み済みのボード名から組み立てるので値として要る
import { GetMiBoardResponse } from "./req_res/get-mi-board-response"
import type { GetMiRequest } from "./req_res/get-mi-request"
import { GetMiResponse } from "./req_res/get-mi-response"
import type { GetNlogRequest } from "./req_res/get-nlog-request"
import { GetNlogResponse } from "./req_res/get-nlog-response"
import type { GetReKyouRequest } from "./req_res/get-re-kyou-request"
import { GetReKyouResponse } from "./req_res/get-re-kyou-response"
import type { GetMiReKyouRequest } from "./req_res/get-mi-re-kyou-request"
import { GetMiReKyouResponse } from "./req_res/get-mi-re-kyou-response"
import type { GetShareKyouListInfosRequest } from "./req_res/get-share-kyou-list-infos-request"
import type { GetSharedKyousRequest } from "./req_res/get-shared-kyous-request"
import type { ExportKyouHTMLRequest } from "./req_res/export-kyou-html-request"
import { ExportKyouHTMLResponse } from "./req_res/export-kyou-html-response"
import { GetSharedKyousResponse } from "./req_res/get-shared-kyous-response"
import type { GetTagHistoryByTagIDRequest } from "./req_res/get-tag-history-by-tag-id-request"
import { GetTagHistoryByTagIDResponse } from "./req_res/get-tag-history-by-tag-id-response"
import type { GetTagsByTargetIDRequest } from "./req_res/get-tags-by-target-id-request"
import { GetTagsByTargetIDResponse } from "./req_res/get-tags-by-target-id-response"
import type { GetTextHistoryByTextIDRequest } from "./req_res/get-text-history-by-text-id-request"
import { GetTextHistoryByTextIDResponse } from "./req_res/get-text-history-by-text-id-response"
import type { GetTextsByTargetIDRequest } from "./req_res/get-texts-by-target-id-request"
import { GetTextsByTargetIDResponse } from "./req_res/get-texts-by-target-id-response"
import { GetTimeisRequest } from "./req_res/get-timeis-request"
import { GetTimeisResponse } from "./req_res/get-timeis-response"
import type { GetURLogRequest } from "./req_res/get-ur-log-request"
import { GetURLogResponse } from "./req_res/get-ur-log-response"
import type { LoginRequest } from "./req_res/login-request"
import type { LoginResponse } from "./req_res/login-response"
import type { LocalAutoLoginRequest } from "./req_res/local-auto-login-request"
import type { LocalAutoLoginResponse } from "./req_res/local-auto-login-response"
import { EXPLICIT_LOGOUT_MARK_KEY } from "@/classes/explicit-logout-mark"
import type { LogoutRequest } from "./req_res/logout-request"
import type { LogoutResponse } from "./req_res/logout-response"
import type { ResetPasswordRequest } from "./req_res/reset-password-request"
import type { ResetPasswordResponse } from "./req_res/reset-password-response"
import type { SetNewPasswordRequest } from "./req_res/set-new-password-request"
import type { SetNewPasswordResponse } from "./req_res/set-new-password-response"
import type { UpdateAccountStatusRequest } from "./req_res/update-account-status-request"
import type { UpdateAccountStatusResponse } from "./req_res/update-account-status-response"
import type { UpdateAccountPasswordlessLocalLoginRequest } from "./req_res/update-account-passwordless-local-login-request"
import type { UpdateAccountPasswordlessLocalLoginResponse } from "./req_res/update-account-passwordless-local-login-response"
import type { UpdateApplicationConfigRequest } from "./req_res/update-application-config-request"
import type { UpdateApplicationConfigResponse } from "./req_res/update-application-config-response"
import type { UpdateKmemoRequest } from "./req_res/update-kmemo-request"
import type { UpdateKmemoResponse } from "./req_res/update-kmemo-response"
import type { UpdateKCRequest } from "./req_res/update-kc-request"
import type { UpdateKCResponse } from "./req_res/update-kc-response"
import type { UpdateLantanaRequest } from "./req_res/update-lantana-request"
import type { UpdateLantanaResponse } from "./req_res/update-lantana-response"
import type { UpdateMiRequest } from "./req_res/update-mi-request"
import type { UpdateMiResponse } from "./req_res/update-mi-response"
import type { UpdateNlogRequest } from "./req_res/update-nlog-request"
import type { UpdateNlogResponse } from "./req_res/update-nlog-response"
import type { UpdateReKyouRequest } from "./req_res/update-re-kyou-request"
import type { UpdateReKyouResponse } from "./req_res/update-re-kyou-response"
import type { UpdateMiReKyouRequest } from "./req_res/update-mi-re-kyou-request"
import type { UpdateMiReKyouResponse } from "./req_res/update-mi-re-kyou-response"
import type { UpdateShareKyouListInfoRequest } from "./req_res/update-share-kyou-list-info-request"
import { UpdateShareKyouListInfoResponse } from "./req_res/update-share-kyou-list-info-response"
import type { UpdateTagRequest } from "./req_res/update-tag-request"
import type { UpdateTagResponse } from "./req_res/update-tag-response"
import type { UpdateTextRequest } from "./req_res/update-text-request"
import type { UpdateTextResponse } from "./req_res/update-text-response"
import type { UpdateTimeisRequest } from "./req_res/update-timeis-request"
import type { UpdateTimeisResponse } from "./req_res/update-timeis-response"
import type { UpdateURLogRequest } from "./req_res/update-ur-log-request"
import type { UpdateURLogResponse } from "./req_res/update-ur-log-response"
import type { UpdateUserRepsRequest } from "./req_res/update-user-reps-request"
import type { UpdateUserRepsResponse } from "./req_res/update-user-reps-response"
import type { UploadFilesRequest } from "./req_res/upload-files-request"
import type { UploadFilesResponse } from "./req_res/upload-files-response"
import type { UploadGPSLogFilesRequest } from "./req_res/upload-gps-log-files-request"
import type { UploadGPSLogFilesResponse } from "./req_res/upload-gps-log-files-response"
import type { GkillAPIResponse } from "./gkill-api-response"
import type { GetRepositoriesResponse } from "./req_res/get-repositories-response"
import type { GetRepositoriesRequest } from "./req_res/get-repositories-request"
import { GetAllRepNamesRequest } from "./req_res/get-all-rep-names-request"
import { GetAllRepNamesResponse } from "./req_res/get-all-rep-names-response"
import { Kyou } from "../datas/kyou"
import { Tag } from "../datas/tag"
import { Text } from "../datas/text"
import { Notification } from "../datas/notification"
import { Kmemo } from "../datas/kmemo"
import { KC } from "../datas/kc"
import { URLog } from "../datas/ur-log"
import { Nlog } from "../datas/nlog"
import { TimeIs } from "../datas/time-is"
import { Mi } from "../datas/mi"
import { Lantana } from "../datas/lantana"
import { ReKyou } from "../datas/re-kyou"
import { MiReKyou } from "../datas/mi-re-kyou"
import { GitCommitLog } from "../datas/git-commit-log"
import { IDFKyou } from "../datas/idf-kyou"
import type { GetIDFKyouRequest } from "./req_res/get-idf-kyou-request"
import { GetIDFKyouResponse } from "./req_res/get-idf-kyou-response"
import { GPSLog } from "../datas/gps-log"
import { hydrate_gps_log_ranges, type GPSLogRange } from "../datas/gps-log-range"
import { FindKyouQuery } from "./find_query/find-kyou-query"
import { is_legacy_find_kyou_query_json } from "./find_query/normalize-legacy-find-kyou-query-json"
import type { UpdateIDFKyouRequest } from "./req_res/update-idf-kyou-request"
import type { UpdateIDFKyouResponse } from "./req_res/update-idf-kyou-response"
import type { GetServerConfigsRequest } from "./req_res/get-server-configs-request"
import type { GetServerConfigsResponse } from "./req_res/get-server-configs-response"
import type { UpdateServerConfigsRequest } from "./req_res/update-server-configs-request"
import type { UpdateServerConfigsResponse } from "./req_res/update-server-configs-response"
import { ShareKyousInfo } from "../datas/share-kyous-info"
import type { GetGkillNotificationPublicKeyRequest } from "./req_res/get-gkill-notification-public-key-request"
import type { GetGkillNotificationPublicKeyResponse } from "./req_res/get-gkill-notification-public-key-response"
import type { RegisterGkillNotificationRequest } from "./req_res/register-gkill-notification-request"
import type { RegisterGkillNotificationResponse } from "./req_res/register-gkill-notification-response"
import type { AddNotificationRequest } from "./req_res/add-notification-request"
import type { AddNotificationResponse } from "./req_res/add-notification-response"
import { hydrate, hydrate_all_chunked } from "./hydrate"
import type { GetNotificationHistoryByNotificationIDRequest } from "./req_res/get-notification-history-by-notification-id-request"
import { GetNotificationHistoryByNotificationIDResponse } from "./req_res/get-notification-history-by-notification-id-response"
import type { GetNotificationsByTargetIDRequest } from "./req_res/get-notifications-by-target-id-request"
import { GetNotificationsByTargetIDResponse } from "./req_res/get-notifications-by-target-id-response"
import type { GetReKyousByTargetIDRequest } from "./req_res/get-re-kyous-by-target-id-request"
import { GetReKyousByTargetIDResponse } from "./req_res/get-re-kyous-by-target-id-response"
import type { GetMiReKyousByTargetIDRequest } from "./req_res/get-mi-re-kyous-by-target-id-request"
import { GetMiReKyousByTargetIDResponse } from "./req_res/get-mi-re-kyous-by-target-id-response"
import type { UpdateNotificationRequest } from "./req_res/update-notification-request"
import type { UpdateNotificationResponse } from "./req_res/update-notification-response"
import type { OpenFileRequest } from "./req_res/open-file-request"
import type { OpenFileResponse } from "./req_res/open-file-response"
import type { OpenDirectoryRequest } from "./req_res/open-directory-request"
import type { OpenDirectoryResponse } from "./req_res/open-directory-response"
import type { ReloadRepositoriesRequest } from "./req_res/reload-repositories-request"
import type { ReloadRepositoriesResponse } from "./req_res/reload-repositories-response"
import { GetShareKyouListInfosResponse } from "./req_res/get-share-kyou-list-infos-response"
import { GetUpdatedDatasByTimeRequest } from "./req_res/get-updated-datas-by-time-request"
import { GetUpdatedDatasByTimeResponse } from "./req_res/get-updated-datas-by-time-response"
import type { SavedColumnKnownTagNames } from "../saved-column-tag-reconcile"
import delete_gkill_kyou_cache, { delete_gkill_all_tag_names_cache, delete_gkill_attached_datas_cache, delete_gkill_config_cache, delete_gkill_kyou_caches } from "../delete-gkill-cache"
import type { CommitTXRequest } from "./req_res/commit-tx-request"
import type { CommitTXResponse } from "./req_res/commit-tx-response"
import type { DeleteKyouCascadeRequest } from "./req_res/delete-kyou-cascade-request"
import type { GetDeleteKyouCascadeTargetsRequest } from "./req_res/get-delete-kyou-cascade-targets-request"
import type { DeleteKyouCascadeResponse } from "./req_res/delete-kyou-cascade-response"
import type { GetDeleteKyouCascadeTargetsResponse } from "./req_res/get-delete-kyou-cascade-targets-response"
import type { DiscardTXRequest } from "./req_res/discard-tx-request"
import type { DiscardTXResponse } from "./req_res/discard-tx-response"
import type { SubmitKFTLTextRequest } from "./req_res/submit-kftl-text-request"
import type { SubmitKFTLTextResponse } from "./req_res/submit-kftl-text-response"
import type { ParseKFTLTextRequest } from "./req_res/parse-kftl-text-request"
import type { ParseKFTLTextResponse } from "./req_res/parse-kftl-text-response"
import type { BrowseZipContentsRequest } from "./req_res/browse-zip-contents-request"
import type { BrowseZipContentsResponse } from "./req_res/browse-zip-contents-response"
import type { GetIDFKyouByRelativePathRequest } from "./req_res/get-idf-kyou-by-relative-path-request"
import type { GetIDFKyouByRelativePathResponse } from "./req_res/get-idf-kyou-by-relative-path-response"
import type { GetPluginListRequest } from "./req_res/get-plugin-list-request"
import { GetPluginListResponse } from "./req_res/get-plugin-list-response"
import type { GetPluginContentHTMLRequest } from "./req_res/get-plugin-content-html-request"
import { GetPluginContentHTMLResponse } from "./req_res/get-plugin-content-html-response"
import type { GetPluginConfigHTMLRequest } from "./req_res/get-plugin-config-html-request"
import { GetPluginConfigHTMLResponse } from "./req_res/get-plugin-config-html-response"
import type { PostPluginConfigRequest } from "./req_res/post-plugin-config-request"
import { PostPluginConfigResponse } from "./req_res/post-plugin-config-response"
import type { GetSkillListRequest } from "./req_res/get-skill-list-request"
import { GetSkillListResponse } from "./req_res/get-skill-list-response"
import type { GetSkillRequest } from "./req_res/get-skill-request"
import { GetSkillResponse } from "./req_res/get-skill-response"
import type { DownloadSkillRequest } from "./req_res/download-skill-request"
import { DownloadSkillResponse } from "./req_res/download-skill-response"
import type { UploadSkillRequest } from "./req_res/upload-skill-request"
import { UploadSkillResponse } from "./req_res/upload-skill-response"
import type { DeleteSkillRequest } from "./req_res/delete-skill-request"
import { DeleteSkillResponse } from "./req_res/delete-skill-response"
import { i18n, set_locale } from "@/i18n"
import { choose_ui_locale } from "@/classes/choose-ui-locale"
import { GkillErrorCodes } from "./message/gkill_error"
import type { GkillError } from "./gkill-error"
import { TagStructElementData } from "../datas/config/tag-struct-element-data"
import { DeviceStructElementData } from "../datas/config/device-struct-element-data"
import { RepStructElementData } from "../datas/config/rep-struct-element-data"
import { RepTypeStructElementData } from "../datas/config/rep-type-struct-element-data"
import { KFTLTemplateElementData } from "../datas/kftl-template-element-data"
import { MiBoardStructElementData } from "../datas/config/mi-board-struct-element-data"

/**
 * いまログイン画面（ルート `/`）にいるか。
 *
 * `check_auth` の「セッションが無効ならログイン画面へ移動させる」判定に使う。
 * ログイン画面で移動させると、行き先が同じなのにページを作り直すことになり、
 * 出したばかりのログイン失敗の表示を消してしまう。
 * router の login ルートは path: '/' なので、pathname だけで判定できる。
 */
export function is_on_login_page(pathname: string): boolean {
    return pathname === '/' || pathname === ''
}

/** get_typed_kyou_dtos が1回の /api/get_kyous_mcp に載せる ID の数（サーバの limit 上限 1000 と同じ。コード由来） */
export const GET_TYPED_KYOU_DTOS_CHUNK_SIZE = 1000
/** get_typed_kyou_dtos が同時に投げる /api/get_kyous_mcp の本数 */
export const GET_TYPED_KYOU_DTOS_CONCURRENCY = 3

export class GkillAPI {
        // 画面以外から参照されるやつ
        private static use_gkill_api: GkillAPI | null
        static get_gkill_api(): GkillAPI {
                const api = this.use_gkill_api
                if (!api) {
                        return this.get_instance()
                }
                return api
        }
        static set_gkill_api(gkill_api: GkillAPI): void {
                GkillAPI.use_gkill_api = gkill_api
        }

        private static gkill_api: GkillAPI = new GkillAPI()
        static get_instance(): GkillAPI {
                return this.gkill_api
        }

        login_address: string
        local_auto_login_address: string
        logout_address: string
        reset_password_address: string
        set_new_password_address: string
        add_tag_address: string
        add_text_address: string
        add_notification_address: string
        add_kmemo_address: string
        add_kc_address: string
        add_urlog_address: string
        add_nlog_address: string
        add_timeis_address: string
        add_mi_address: string
        add_lantana_address: string
        add_rekyou_address: string
        add_mirekyou_address: string
        update_tag_address: string
        update_text_address: string
        update_notification_address: string
        update_kmemo_address: string
        update_kc_address: string
        update_urlog_address: string
        update_nlog_address: string
        update_timeis_address: string
        update_lantana_address: string
        update_idf_kyou_address: string
        update_mi_address: string
        update_rekyou_address: string
        update_mirekyou_address: string
        get_kyous_address: string
        get_kyous_mcp_address: string
        get_semantic_status_address: string
        start_semantic_cache_address: string
        stop_semantic_cache_address: string
        get_kyou_address: string
        get_kmemo_address: string
        get_kc_address: string
        get_urlog_address: string
        get_nlog_address: string
        get_timeis_address: string
        get_mi_address: string
        get_lantana_address: string
        get_rekyou_address: string
        get_mirekyou_address: string
        get_git_commit_log_address: string
        get_idf_kyou_address: string
        get_mi_board_list_address: string
        get_all_tag_names_address: string
        get_all_rep_names_address: string
        get_tags_by_target_id_address: string
        get_tag_histories_by_tag_id_address: string
        get_texts_by_target_id_address: string
        get_notifications_by_target_id_address: string
        get_rekyous_by_target_id_address: string
        get_mirekyous_by_target_id_address: string
        get_text_histories_by_text_id_address: string
        get_notification_histories_by_notification_id_address: string
        get_application_config_address: string
        get_server_configs_address: string
        update_application_config_address: string
        upload_files_address: string
        upload_gpslog_files_address: string
        update_account_status_address: string
        update_account_passwordless_local_login_address: string
        update_user_reps_address: string
        update_server_configs_address: string
        add_account_address: string
        generate_tls_file_address: string
        get_gps_log_address: string
        get_share_kyou_list_infos_address: string
        add_share_kyou_list_info_address: string
        update_share_kyou_list_info_address: string
        delete_share_kyou_list_infos_address: string
        get_shared_kyous_address: string
        export_kyou_html_address: string
        get_repositories_address: string
        get_gkill_notification_public_key_address: string
        register_gkill_notification_address: string
        gkill_webpush_service_worker_js_address: string
        open_directory_address: string
        open_file_address: string
        reload_repositories_address: string
        urlog_bookmarklet_address: string
        urlog_bookmarklet_page_address: string
        get_updated_datas_by_time_address: string
        commit_tx_address: string
        discard_tx_address: string
        delete_kyou_cascade_address: string
        get_delete_kyou_cascade_targets_address: string
        submit_kftl_text_address: string
        parse_kftl_text_address: string
        browse_zip_contents_address: string
        get_idf_kyou_by_relative_path_address: string

        get_plugin_list_address: string
        get_plugin_content_html_address: string
        get_plugin_config_html_address: string
        post_plugin_config_address: string
        get_skill_list_address: string
        get_skill_address: string
        download_skill_address: string
        upload_skill_address: string
        delete_skill_address: string

        login_method: string
        local_auto_login_method: string
        logout_method: string
        reset_password_method: string
        set_new_password_method: string
        add_tag_method: string
        add_text_method: string
        add_notification_method: string
        add_kmemo_method: string
        add_kc_method: string
        add_urlog_method: string
        add_nlog_method: string
        add_timeis_method: string
        add_mi_method: string
        add_lantana_method: string
        add_rekyou_method: string
        add_mirekyou_method: string
        update_tag_method: string
        update_text_method: string
        update_notification_method: string
        update_kmemo_method: string
        update_kc_method: string
        update_nlog_method: string
        update_urlog_method: string
        update_timeis_method: string
        update_mi_method: string
        update_lantana_method: string
        update_idf_kyou_method: string
        update_rekyou_method: string
        update_mirekyou_method: string
        get_kyous_method: string
        get_kyous_mcp_method: string
        get_semantic_status_method: string
        start_semantic_cache_method: string
        stop_semantic_cache_method: string
        get_kyou_method: string
        get_kmemo_method: string
        get_kc_method: string
        get_urlog_method: string
        get_nlog_method: string
        get_timeis_method: string
        get_mi_method: string
        get_lantana_method: string
        get_git_commit_log_method: string
        get_idf_kyou_method: string
        get_rekyou_method: string
        get_mirekyou_method: string
        get_rekyous_by_target_id_method: string
        get_mirekyous_by_target_id_method: string
        get_mi_board_list_method: string
        get_all_tag_names_method: string
        get_all_rep_names_method: string
        get_tags_by_target_id_method: string
        get_tag_histories_by_tag_id_method: string
        get_texts_by_target_id_method: string
        get_notifications_by_target_id_method: string
        get_text_histories_by_text_id_method: string
        get_notification_histories_by_notification_id_method: string
        get_application_config_method: string
        get_server_configs_method: string
        update_application_config_method: string
        upload_files_method: string
        upload_gpslog_files_method: string
        update_account_status_method: string
        update_account_passwordless_local_login_method: string
        update_user_reps_method: string
        update_server_configs_method: string
        add_account_method: string
        generate_tls_file_method: string
        get_gps_log_method: string
        get_share_kyou_list_infos_method: string
        add_share_kyou_list_info_method: string
        update_share_kyou_list_info_method: string
        delete_share_kyou_list_infos_method: string
        get_shared_kyous_method: string
        export_kyou_html_method: string
        get_repositories_method: string
        get_gkill_notification_public_key_method: string
        register_gkill_notification_method: string
        open_directory_method: string
        open_file_method: string
        reload_repositories_method: string
        urlog_bookmarklet_method: string
        urlog_bookmarklet_page_method: string
        get_updated_datas_by_time_method: string
        commit_tx_method: string
        discard_tx_method: string
        delete_kyou_cascade_method: string
        get_delete_kyou_cascade_targets_method: string
        submit_kftl_text_method: string
        parse_kftl_text_method: string
        browse_zip_contents_method: string
        get_idf_kyou_by_relative_path_method: string

        get_plugin_list_method: string
        get_plugin_content_html_method: string
        get_plugin_config_html_method: string
        post_plugin_config_method: string
        get_skill_list_method: string
        get_skill_method: string
        download_skill_method: string
        upload_skill_method: string
        delete_skill_method: string

        protected constructor() {
                this.saved_application_config = null
                this.login_address = "/api/login"
                this.local_auto_login_address = "/api/local_auto_login"
                this.logout_address = "/api/logout"
                this.reset_password_address = "/api/reset_password"
                this.set_new_password_address = "/api/set_new_password"
                this.add_tag_address = "/api/add_tag"
                this.add_text_address = "/api/add_text"
                this.add_notification_address = "/api/add_gkill_notification"
                this.add_kmemo_address = "/api/add_kmemo"
                this.add_kc_address = "/api/add_kc"
                this.add_urlog_address = "/api/add_urlog"
                this.add_nlog_address = "/api/add_nlog"
                this.add_timeis_address = "/api/add_timeis"
                this.add_mi_address = "/api/add_mi"
                this.add_lantana_address = "/api/add_lantana"
                this.add_rekyou_address = "/api/add_rekyou"
                this.add_mirekyou_address = "/api/add_mirekyou"
                this.update_tag_address = "/api/update_tag"
                this.update_text_address = "/api/update_text"
                this.update_notification_address = "/api/update_gkill_notification"
                this.update_kmemo_address = "/api/update_kmemo"
                this.update_kc_address = "/api/update_kc"
                this.update_urlog_address = "/api/update_urlog"
                this.update_nlog_address = "/api/update_nlog"
                this.update_timeis_address = "/api/update_timeis"
                this.update_lantana_address = "/api/update_lantana"
                this.update_idf_kyou_address = "/api/update_idf_kyou"
                this.update_mi_address = "/api/update_mi"
                this.update_rekyou_address = "/api/update_rekyou"
                this.update_mirekyou_address = "/api/update_mirekyou"
                this.get_kyous_address = "/api/get_kyous"
                this.get_kyous_mcp_address = "/api/get_kyous_mcp"
                this.get_semantic_status_address = "/api/get_semantic_status"
                this.start_semantic_cache_address = "/api/start_semantic_cache"
                this.stop_semantic_cache_address = "/api/stop_semantic_cache"
                this.get_kyou_address = "/api/get_kyou"
                this.get_kmemo_address = "/api/get_kmemo"
                this.get_kc_address = "/api/get_kc"
                this.get_urlog_address = "/api/get_urlog"
                this.get_nlog_address = "/api/get_nlog"
                this.get_timeis_address = "/api/get_timeis"
                this.get_mi_address = "/api/get_mi"
                this.get_lantana_address = "/api/get_lantana"
                this.get_rekyou_address = "/api/get_rekyou"
                this.get_mirekyou_address = "/api/get_mirekyou"
                this.get_git_commit_log_address = "/api/get_git_commit_log"
                this.get_idf_kyou_address = "/api/get_idf_kyou"
                this.get_mi_board_list_address = "/api/get_mi_board_list"
                this.get_all_tag_names_address = "/api/get_all_tag_names"
                this.get_all_rep_names_address = "/api/get_all_rep_names"
                this.get_tags_by_target_id_address = "/api/get_tags_by_id"
                this.get_tag_histories_by_tag_id_address = "/api/get_tag_histories_by_tag_id"
                this.get_texts_by_target_id_address = "/api/get_texts_by_id"
                this.get_notifications_by_target_id_address = "/api/get_gkill_notifications_by_id"
                this.get_rekyous_by_target_id_address = "/api/get_rekyous_by_target_id"
                this.get_mirekyous_by_target_id_address = "/api/get_mirekyous_by_target_id"
                this.get_text_histories_by_text_id_address = "/api/get_text_histories_by_text_id"
                this.get_notification_histories_by_notification_id_address = "/api/get_gkill_notification_histories_by_notification_id"
                this.get_application_config_address = "/api/get_application_config"
                this.get_server_configs_address = "/api/get_server_configs"
                this.upload_files_address = "/api/upload_files"
                this.upload_gpslog_files_address = "/api/upload_gpslog_files"
                this.update_application_config_address = "/api/update_application_config"
                this.update_account_status_address = "/api/update_account_status"
                this.update_account_passwordless_local_login_address = "/api/update_account_passwordless_local_login"
                this.update_user_reps_address = "/api/update_user_reps"
                this.update_server_configs_address = "/api/update_server_configs"
                this.add_account_address = "/api/add_user"
                this.generate_tls_file_address = "/api/generate_tls_file"
                this.get_gps_log_address = "/api/get_gps_log"
                this.get_share_kyou_list_infos_address = "/api/get_share_kyou_list_infos"
                this.add_share_kyou_list_info_address = "/api/add_share_kyou_list_info"
                this.update_share_kyou_list_info_address = "/api/update_share_kyou_list_info"
                this.delete_share_kyou_list_infos_address = "/api/delete_share_kyou_list_infos"
                this.get_shared_kyous_address = "/api/get_shared_kyous"
                this.export_kyou_html_address = "/api/export_kyou_html"
                this.get_repositories_address = "/api/get_repositories"
                this.get_gkill_notification_public_key_address = "/api/get_gkill_notification_public_key"
                this.register_gkill_notification_address = "/api/register_gkill_notification"
                this.gkill_webpush_service_worker_js_address = "/serviceWorker.js"
                this.open_directory_address = "/api/open_directory"
                this.open_file_address = "/api/open_file"
                this.reload_repositories_address = "/api/reload_repositories"
                this.urlog_bookmarklet_address = "/api/urlog_bookmarklet"
                this.urlog_bookmarklet_page_address = "/api/urlog_bookmarklet_page"
                this.get_updated_datas_by_time_address = "/api/get_updated_datas_by_time"
                this.commit_tx_address = "/api/commit_tx"
                this.discard_tx_address = "/api/discard_tx"
                this.delete_kyou_cascade_address = "/api/delete_kyou_cascade"
                this.get_delete_kyou_cascade_targets_address = "/api/get_delete_kyou_cascade_targets"
                this.submit_kftl_text_address = "/api/submit_kftl_text"
                this.parse_kftl_text_address = "/api/parse_kftl_text"
                this.browse_zip_contents_address = "/api/browse_zip_contents"
                this.get_idf_kyou_by_relative_path_address = "/api/get_idf_kyou_by_relative_path"
                this.get_plugin_list_address = "/api/get_plugin_list"
                this.get_plugin_content_html_address = "/api/get_plugin_content_html"
                this.get_plugin_config_html_address = "/api/get_plugin_config_html"
                this.post_plugin_config_address = "/api/post_plugin_config"
                this.get_skill_list_address = "/api/get_skill_list"
                this.get_skill_address = "/api/get_skill"
                this.download_skill_address = "/api/download_skill"
                this.upload_skill_address = "/api/upload_skill"
                this.delete_skill_address = "/api/delete_skill"
                this.login_method = "POST"
                this.local_auto_login_method = "POST"
                this.logout_method = "POST"
                this.reset_password_method = "POST"
                this.set_new_password_method = "POST"
                this.add_tag_method = "POST"
                this.add_text_method = "POST"
                this.add_notification_method = "POST"
                this.add_kmemo_method = "POST"
                this.add_kc_method = "POST"
                this.add_urlog_method = "POST"
                this.add_nlog_method = "POST"
                this.add_timeis_method = "POST"
                this.add_mi_method = "POST"
                this.add_lantana_method = "POST"
                this.add_rekyou_method = "POST"
                this.add_mirekyou_method = "POST"
                this.update_tag_method = "POST"
                this.update_text_method = "POST"
                this.update_notification_method = "POST"
                this.update_kmemo_method = "POST"
                this.update_kc_method = "POST"
                this.update_nlog_method = "POST"
                this.update_urlog_method = "POST"
                this.update_timeis_method = "POST"
                this.update_mi_method = "POST"
                this.update_lantana_method = "POST"
                this.update_idf_kyou_method = "POST"
                this.update_rekyou_method = "POST"
                this.update_mirekyou_method = "POST"
                this.get_kyous_method = "POST"
                this.get_kyous_mcp_method = "POST"
                this.get_semantic_status_method = "POST"
                this.start_semantic_cache_method = "POST"
                this.stop_semantic_cache_method = "POST"
                this.get_kyou_method = "POST"
                this.get_kmemo_method = "POST"
                this.get_kc_method = "POST"
                this.get_urlog_method = "POST"
                this.get_nlog_method = "POST"
                this.get_timeis_method = "POST"
                this.get_mi_method = "POST"
                this.get_lantana_method = "POST"
                this.get_git_commit_log_method = "POST"
                this.get_idf_kyou_method = "POST"
                this.get_rekyou_method = "POST"
                this.get_mirekyou_method = "POST"
                this.get_rekyous_by_target_id_method = "POST"
                this.get_mirekyous_by_target_id_method = "POST"
                this.get_mi_board_list_method = "POST"
                this.get_all_tag_names_method = "POST"
                this.get_all_rep_names_method = "POST"
                this.get_tags_by_target_id_method = "POST"
                this.get_tag_histories_by_tag_id_method = "POST"
                this.get_texts_by_target_id_method = "POST"
                this.get_notifications_by_target_id_method = "POST"
                this.get_text_histories_by_text_id_method = "POST"
                this.get_notification_histories_by_notification_id_method = "POST"
                this.get_application_config_method = "POST"
                this.get_server_configs_method = "POST"
                this.upload_files_method = "POST"
                this.upload_gpslog_files_method = "POST"
                this.update_application_config_method = "POST"
                this.update_account_status_method = "POST"
                this.update_account_passwordless_local_login_method = "POST"
                this.update_user_reps_method = "POST"
                this.update_server_configs_method = "POST"
                this.add_account_method = "POST"
                this.generate_tls_file_method = "POST"
                this.get_gps_log_method = "POST"
                this.get_share_kyou_list_infos_method = "POST"
                this.add_share_kyou_list_info_method = "POST"
                this.update_share_kyou_list_info_method = "POST"
                this.delete_share_kyou_list_infos_method = "POST"
                this.get_shared_kyous_method = "POST"
                this.export_kyou_html_method = "POST"
                this.get_repositories_method = "POST"
                this.get_gkill_notification_public_key_method = "POST"
                this.register_gkill_notification_method = "POST"
                this.open_directory_method = "POST"
                this.open_file_method = "POST"
                this.reload_repositories_method = "POST"
                this.urlog_bookmarklet_method = "POST"
                this.urlog_bookmarklet_page_method = "GET"
                this.get_updated_datas_by_time_method = "POST"
                this.commit_tx_method = "POST"
                this.discard_tx_method = "POST"
                this.delete_kyou_cascade_method = "POST"
                this.get_delete_kyou_cascade_targets_method = "POST"
                this.submit_kftl_text_method = "POST"
                this.parse_kftl_text_method = "POST"
                this.browse_zip_contents_method = "POST"
                this.get_idf_kyou_by_relative_path_method = "POST"
                this.get_plugin_list_method = "POST"
                this.get_plugin_content_html_method = "POST"
                this.get_plugin_config_html_method = "POST"
                this.post_plugin_config_method = "POST"
                this.get_skill_list_method = "POST"
                this.get_skill_method = "POST"
                this.download_skill_method = "POST"
                this.upload_skill_method = "POST"
                this.delete_skill_method = "POST"
        }

        async login(req: LoginRequest): Promise<LoginResponse> {
                const res = await this.gkill_fetch(this.login_address, {
                        'method': this.login_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                })
                const json = await res.json()
                const response: LoginResponse = json
                this.check_auth(response)
                return response
        }

        // local_auto_login は同じ PC の自動ログインを問い合わせる（ADR-0715）。セッションが無い前提で呼ぶので check_auth は通さない
        async local_auto_login(req: LocalAutoLoginRequest): Promise<LocalAutoLoginResponse> {
                const res = await this.gkill_fetch(this.local_auto_login_address, {
                        'method': this.local_auto_login_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                })
                const json = await res.json()
                const response: LocalAutoLoginResponse = json
                return response
        }

        async logout(req: LogoutRequest): Promise<LogoutResponse> {
                await delete_gkill_config_cache()
                await delete_gkill_kyou_cache(null)
                const res = await this.gkill_fetch(this.logout_address, {
                        'method': this.logout_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: LogoutResponse = json
                return response
        }

        async reset_password(req: ResetPasswordRequest): Promise<ResetPasswordResponse> {
                const res = await this.gkill_fetch(this.reset_password_address, {
                        'method': this.reset_password_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: ResetPasswordResponse = json
                this.check_auth(response)
                return response
        }

        async set_new_password(req: SetNewPasswordRequest): Promise<SetNewPasswordResponse> {
                const res = await this.gkill_fetch(this.set_new_password_address, {
                        'method': this.set_new_password_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: SetNewPasswordResponse = json
                this.check_auth(response)
                return response
        }

        async add_tag(req: AddTagRequest): Promise<AddTagResponse> {
                const res = await this.gkill_fetch(this.add_tag_address, {
                        'method': this.add_tag_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                        credentials: 'include',
                })
                const json = await res.json()
                const response: AddTagResponse = json
                this.check_auth(response)
                await delete_gkill_all_tag_names_cache()
                // ServiceWorkerがtarget_id単位でキャッシュしている
                // /api/get_tags_by_id の古い一覧を捨てる
                await delete_gkill_attached_datas_cache(req.tag.target_id)
                return response
        }

        async add_text(req: AddTextRequest): Promise<AddTextResponse> {
                const res = await this.gkill_fetch(this.add_text_address, {
                        'method': this.add_text_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                        credentials: 'include',
                })
                const json = await res.json()
                const response: AddTextResponse = json
                this.check_auth(response)
                // ServiceWorkerがtarget_id単位でキャッシュしている
                // /api/get_texts_by_id の古い一覧を捨てる
                await delete_gkill_attached_datas_cache(req.text.target_id)
                return response
        }

        async add_notification(req: AddNotificationRequest): Promise<AddNotificationResponse> {
                const res = await this.gkill_fetch(this.add_notification_address, {
                        'method': this.add_notification_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                        credentials: 'include',
                })
                const json = await res.json()
                const response: AddNotificationResponse = json
                this.check_auth(response)
                // ServiceWorkerがtarget_id単位でキャッシュしている
                // /api/get_gkill_notifications_by_id の古い一覧を捨てる
                await delete_gkill_attached_datas_cache(req.notification.target_id)
                return response
        }

        async add_kmemo(req: AddKmemoRequest): Promise<AddKmemoResponse> {
                const res = await this.gkill_fetch(this.add_kmemo_address, {
                        'method': this.add_kmemo_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                        credentials: 'include',
                })
                const json = await res.json()
                const response: AddKmemoResponse = json
                this.check_auth(response)
                return response
        }

        async add_kc(req: AddKCRequest): Promise<AddKCResponse> {
                const res = await this.gkill_fetch(this.add_kc_address, {
                        'method': this.add_kc_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                        credentials: 'include',
                })
                const json = await res.json()
                const response: AddKCResponse = json
                this.check_auth(response)
                return response
        }

        async add_urlog(req: AddURLogRequest): Promise<AddURLogResponse> {
                const res = await this.gkill_fetch(this.add_urlog_address, {
                        'method': this.add_urlog_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                        credentials: 'include',
                })
                const json = await res.json()
                const response: AddURLogResponse = json
                this.check_auth(response)
                return response
        }

        async add_nlog(req: AddNlogRequest): Promise<AddNlogResponse> {
                const res = await this.gkill_fetch(this.add_nlog_address, {
                        'method': this.add_nlog_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                        credentials: 'include',
                })
                const json = await res.json()
                const response: AddNlogResponse = json
                this.check_auth(response)
                return response
        }

        async add_timeis(req: AddTimeisRequest): Promise<AddTimeisResponse> {
                const res = await this.gkill_fetch(this.add_timeis_address, {
                        'method': this.add_timeis_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                        credentials: 'include',
                })
                const json = await res.json()
                const response: AddTimeisResponse = json
                this.check_auth(response)
                return response
        }

        async add_mi(req: AddMiRequest): Promise<AddMiResponse> {
                const res = await this.gkill_fetch(this.add_mi_address, {
                        'method': this.add_mi_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                        credentials: 'include',
                })
                const json = await res.json()
                const response: AddMiResponse = json
                this.check_auth(response)
                return response
        }

        async add_lantana(req: AddLantanaRequest): Promise<AddLantanaResponse> {
                const res = await this.gkill_fetch(this.add_lantana_address, {
                        'method': this.add_lantana_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                        credentials: 'include',
                })
                const json = await res.json()
                const response: AddLantanaResponse = json
                this.check_auth(response)
                return response
        }

        async add_rekyou(req: AddReKyouRequest): Promise<AddReKyouResponse> {
                const res = await this.gkill_fetch(this.add_rekyou_address, {
                        'method': this.add_rekyou_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                        credentials: 'include',
                })
                const json = await res.json()
                const response: AddReKyouResponse = json
                this.check_auth(response)
                return response
        }

        async add_mirekyou(req: AddMiReKyouRequest): Promise<AddMiReKyouResponse> {
                const res = await this.gkill_fetch(this.add_mirekyou_address, {
                        'method': this.add_mirekyou_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                        credentials: 'include',
                })
                const json = await res.json()
                const response: AddMiReKyouResponse = json
                this.check_auth(response)
                return response
        }

        async update_tag(req: UpdateTagRequest): Promise<UpdateTagResponse> {
                const res = await this.gkill_fetch(this.update_tag_address, {
                        'method': this.update_tag_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        credentials: 'include',
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateTagResponse = json
                this.check_auth(response)
                await delete_gkill_all_tag_names_cache()
                // ServiceWorkerがtarget_id単位でキャッシュしている
                // /api/get_tags_by_id の古い一覧を捨てる
                await delete_gkill_attached_datas_cache(req.tag.target_id)
                return response
        }

        async update_text(req: UpdateTextRequest): Promise<UpdateTextResponse> {
                const res = await this.gkill_fetch(this.update_text_address, {
                        'method': this.update_text_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        credentials: 'include',
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateTextResponse = json
                this.check_auth(response)
                // ServiceWorkerがtarget_id単位でキャッシュしている
                // /api/get_texts_by_id の古い一覧を捨てる
                await delete_gkill_attached_datas_cache(req.text.target_id)
                return response
        }

        async update_notification(req: UpdateNotificationRequest): Promise<UpdateNotificationResponse> {
                const res = await this.gkill_fetch(this.update_notification_address, {
                        'method': this.update_notification_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        credentials: 'include',
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateNotificationResponse = json
                this.check_auth(response)
                // ServiceWorkerがtarget_id単位でキャッシュしている
                // /api/get_gkill_notifications_by_id の古い一覧を捨てる
                await delete_gkill_attached_datas_cache(req.notification.target_id)
                return response
        }

        async update_kmemo(req: UpdateKmemoRequest): Promise<UpdateKmemoResponse> {
                const res = await this.gkill_fetch(this.update_kmemo_address, {
                        'method': this.update_kmemo_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        credentials: 'include',
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateKmemoResponse = json
                this.check_auth(response)
                return response
        }

        async update_kc(req: UpdateKCRequest): Promise<UpdateKCResponse> {
                const res = await this.gkill_fetch(this.update_kc_address, {
                        'method': this.update_kc_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        credentials: 'include',
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateKCResponse = json
                this.check_auth(response)
                return response
        }

        async update_urlog(req: UpdateURLogRequest): Promise<UpdateURLogResponse> {
                const res = await this.gkill_fetch(this.update_urlog_address, {
                        'method': this.update_urlog_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        credentials: 'include',
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateURLogResponse = json
                this.check_auth(response)
                return response
        }

        async update_nlog(req: UpdateNlogRequest): Promise<UpdateNlogResponse> {
                const res = await this.gkill_fetch(this.update_nlog_address, {
                        'method': this.update_nlog_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        credentials: 'include',
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateNlogResponse = json
                this.check_auth(response)
                return response
        }

        async update_timeis(req: UpdateTimeisRequest): Promise<UpdateTimeisResponse> {
                const res = await this.gkill_fetch(this.update_timeis_address, {
                        'method': this.update_timeis_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        credentials: 'include',
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateTimeisResponse = json
                this.check_auth(response)
                return response
        }

        async update_mi(req: UpdateMiRequest): Promise<UpdateMiResponse> {
                const res = await this.gkill_fetch(this.update_mi_address, {
                        'method': this.update_mi_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        credentials: 'include',
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateMiResponse = json
                this.check_auth(response)
                return response
        }

        async update_lantana(req: UpdateLantanaRequest): Promise<UpdateLantanaResponse> {
                const res = await this.gkill_fetch(this.update_lantana_address, {
                        'method': this.update_lantana_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        credentials: 'include',
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateLantanaResponse = json
                this.check_auth(response)
                return response
        }

        async update_idf_kyou(req: UpdateIDFKyouRequest): Promise<UpdateIDFKyouResponse> {
                const res = await this.gkill_fetch(this.update_idf_kyou_address, {
                        'method': this.update_idf_kyou_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        credentials: 'include',
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateIDFKyouResponse = json
                this.check_auth(response)
                return response
        }

        async update_rekyou(req: UpdateReKyouRequest): Promise<UpdateReKyouResponse> {
                const res = await this.gkill_fetch(this.update_rekyou_address, {
                        'method': this.update_rekyou_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        credentials: 'include',
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateReKyouResponse = json
                this.check_auth(response)
                return response
        }

        async update_mirekyou(req: UpdateMiReKyouRequest): Promise<UpdateMiReKyouResponse> {
                const res = await this.gkill_fetch(this.update_mirekyou_address, {
                        'method': this.update_mirekyou_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        credentials: 'include',
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateMiReKyouResponse = json
                this.check_auth(response)
                return response
        }

        async get_kyous(req: GetKyousRequest): Promise<GetKyousResponse> {
                const res = await this.gkill_fetch(this.get_kyous_address, {
                        'method': this.get_kyous_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const response: GetKyousResponse = await res.json()
                this.check_auth(response)
                if (!response.kyous) {
                        response.kyous = new Array<Kyou>()
                }

                // 取得したKyouリストの型変換（そのままキャストしてもメソッドを持たないため）。
                // 数十万件を1回の処理でインスタンス化するとメインスレッドが数秒止まるので、
                // チャンクごとにyieldしながら変換する。検索が中断されたらチャンク境界で抜ける
                await hydrate_all_chunked(response.kyous, () => new Kyou(), { signal: req.abort_controller?.signal })
                return response
        }

        /** 意味検索の様子を引く。記録は調べないので重くない */
        async get_semantic_status(req: GetSemanticStatusRequest): Promise<GetSemanticStatusResponse> {
                const res = await this.gkill_fetch(this.get_semantic_status_address, {
                        'method': this.get_semantic_status_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response = Object.assign(new GetSemanticStatusResponse(), json) as GetSemanticStatusResponse
                response.messages = json.messages ?? []
                response.errors = json.errors ?? []
                this.check_auth(response)
                return response
        }

        /** ログイン中の利用者の意味検索用のデータを作り始める */
        async start_semantic_cache(req: StartSemanticCacheRequest): Promise<StartSemanticCacheResponse> {
                const res = await this.gkill_fetch(this.start_semantic_cache_address, {
                        'method': this.start_semantic_cache_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response = Object.assign(new StartSemanticCacheResponse(), json) as StartSemanticCacheResponse
                response.messages = json.messages ?? []
                response.errors = json.errors ?? []
                this.check_auth(response)
                return response
        }

        /** ログイン中の利用者の意味検索用のデータを作るのを止めるよう頼む */
        async stop_semantic_cache(req: StopSemanticCacheRequest): Promise<StopSemanticCacheResponse> {
                const res = await this.gkill_fetch(this.stop_semantic_cache_address, {
                        'method': this.stop_semantic_cache_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response = Object.assign(new StopSemanticCacheResponse(), json) as StopSemanticCacheResponse
                response.messages = json.messages ?? []
                response.errors = json.errors ?? []
                this.check_auth(response)
                return response
        }

        /**
         * 型別ペイロード付きの Kyou を引く（MCP 向けの API を Web からも使う）。
         * 応答の kyous は DTO のまま返す（Kyou へは変換しない。読むのはカレンダー表示だけ）
         */
        async get_kyous_mcp(req: GetKyousMCPRequest): Promise<GetKyousMCPResponse> {
                const res = await this.gkill_fetch(this.get_kyous_mcp_address, {
                        'method': this.get_kyous_mcp_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response = new GetKyousMCPResponse()
                response.messages = json.messages ?? []
                response.errors = json.errors ?? []
                response.kyous = json.kyous ?? []
                response.has_more = json.has_more === true
                response.next_cursor = json.next_cursor ?? ''
                this.check_auth(response)
                return response
        }

        /**
         * 渡した Kyou の型付きデータ（TimeIs の開始・終了、Mi の予定、メモの本文など）をまとめて引く。
         *
         * 一覧の行は見えている分だけ `load_typed_datas()` で1件ずつ API を呼び出すが、カレンダーの月表示で
         * 同じことをすると数百〜数千回の通信になる。ここでは ID を {@link GET_TYPED_KYOU_DTOS_CHUNK_SIZE} 件ずつに分けて
         * `/api/get_kyous_mcp` を最大 {@link GET_TYPED_KYOU_DTOS_CONCURRENCY} 本並べて投げる。
         * **分けるのは `FindQuery.IDs` が 6553 件（コード由来: SQLite のプレースホルダ上限）を超えるとエラーも出ずに0件になるから**（gkill-go-backend スキル）。
         * 1頁が max_size_mb を超えたら next_cursor で続きを取る。
         * 返る DTO は行の種類ごと（TimeIs の開始と終了で2件など）なので、呼び出し側が ID でまとめること。
         *
         * 通信しない派生（共有・HTML 出力）は上書きして、手元の型付きデータから組み立てる
         */
        async get_typed_kyou_dtos(kyous: Array<Kyou>, abort_controller: AbortController): Promise<{ dtos: Array<KyouMCPDTO>, errors: Array<GkillError> }> {
                const ids = Array.from(new Set(kyous.map(kyou => kyou.id).filter(id => id !== '')))
                const chunks = new Array<Array<string>>()
                for (let i = 0; i < ids.length; i += GET_TYPED_KYOU_DTOS_CHUNK_SIZE) {
                        chunks.push(ids.slice(i, i + GET_TYPED_KYOU_DTOS_CHUNK_SIZE))
                }
                const dtos = new Array<KyouMCPDTO>()
                const errors = new Array<GkillError>()
                let next_chunk_index = 0
                const run_worker = async (): Promise<void> => {
                        while (next_chunk_index < chunks.length && !abort_controller.signal.aborted && errors.length === 0) {
                                const chunk = chunks[next_chunk_index++]
                                let cursor = ''
                                for (; ;) {
                                        const req = new GetKyousMCPRequest()
                                        req.abort_controller = abort_controller
                                        req.query = { ids: chunk, include_create_mi: true, include_end_timeis: false }
                                        req.cursor = cursor
                                        const res = await this.get_kyous_mcp(req)
                                        if (res.errors && res.errors.length !== 0) {
                                                errors.push(...res.errors)
                                                return
                                        }
                                        dtos.push(...res.kyous)
                                        if (!res.has_more || res.next_cursor === '' || res.next_cursor === cursor) {
                                                break
                                        }
                                        cursor = res.next_cursor
                                }
                        }
                }
                const workers = new Array<Promise<void>>()
                for (let i = 0; i < Math.min(GET_TYPED_KYOU_DTOS_CONCURRENCY, chunks.length); i++) {
                        workers.push(run_worker())
                }
                await Promise.all(workers)
                return { dtos, errors }
        }

        async get_kyou(req: GetKyouRequest): Promise<GetKyouResponse> {
                const res = await this.gkill_fetch(this.get_kyou_address, {
                        'method': this.get_kyou_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()

                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetKyouResponse = new GetKyouResponse()
                hydrate(response, json, { date_suffixes: [] })
                if (!response.kyou_histories) {
                        response.kyou_histories = new Array<Kyou>()
                }
                // 取得したKyouリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.kyou_histories.length; i++) {
                        const kyou = new Kyou()
                        hydrate(kyou, response.kyou_histories[i])
                        response.kyou_histories[i] = kyou
                }
                this.check_auth(response)
                return response
        }

        async get_kmemo(req: GetKmemoRequest): Promise<GetKmemoResponse> {
                const res = await this.gkill_fetch(this.get_kmemo_address, {
                        'method': this.get_kmemo_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()

                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetKmemoResponse = json
                if (!response.kmemo_histories) {
                        response.kmemo_histories = new Array<Kmemo>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.kmemo_histories.length; i++) {
                        const kmemo = new Kmemo()
                        hydrate(kmemo, response.kmemo_histories[i])
                        response.kmemo_histories[i] = kmemo
                }

                this.check_auth(response)
                return response
        }

        async get_kc(req: GetKCRequest): Promise<GetKCResponse> {
                const res = await this.gkill_fetch(this.get_kc_address, {
                        'method': this.get_kc_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()

                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetKCResponse = json
                if (!response.kc_histories) {
                        response.kc_histories = new Array<KC>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.kc_histories.length; i++) {
                        const kc = new KC()
                        hydrate(kc, response.kc_histories[i])
                        response.kc_histories[i] = kc
                }

                this.check_auth(response)
                return response
        }

        async get_urlog(req: GetURLogRequest): Promise<GetURLogResponse> {
                const res = await this.gkill_fetch(this.get_urlog_address, {
                        'method': this.get_urlog_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()

                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetURLogResponse = json
                if (!response.urlog_histories) {
                        response.urlog_histories = new Array<URLog>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.urlog_histories.length; i++) {
                        const urlog = new URLog()
                        hydrate(urlog, response.urlog_histories[i])
                        response.urlog_histories[i] = urlog
                }

                this.check_auth(response)
                return response
        }

        async get_nlog(req: GetNlogRequest): Promise<GetNlogResponse> {
                const res = await this.gkill_fetch(this.get_nlog_address, {
                        'method': this.get_nlog_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()

                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetNlogResponse = json
                if (!response.nlog_histories) {
                        response.nlog_histories = new Array<Nlog>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.nlog_histories.length; i++) {
                        const nlog = new Nlog()
                        hydrate(nlog, response.nlog_histories[i])
                        response.nlog_histories[i] = nlog
                }

                this.check_auth(response)
                return response
        }

        async get_timeis(req: GetTimeisRequest): Promise<GetTimeisResponse> {
                const res = await this.gkill_fetch(this.get_timeis_address, {
                        'method': this.get_timeis_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()

                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetTimeisResponse = json
                if (!response.timeis_histories) {
                        response.timeis_histories = new Array<TimeIs>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.timeis_histories.length; i++) {
                        const timeis = new TimeIs()
                        hydrate(timeis, response.timeis_histories[i])
                        response.timeis_histories[i] = timeis
                }

                this.check_auth(response)
                return response
        }

        async get_mi(req: GetMiRequest): Promise<GetMiResponse> {
                const res = await this.gkill_fetch(this.get_mi_address, {
                        'method': this.get_mi_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()

                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetMiResponse = json
                if (!response.mi_histories) {
                        response.mi_histories = new Array<Mi>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.mi_histories.length; i++) {
                        const mis = new Mi()
                        hydrate(mis, response.mi_histories[i])
                        response.mi_histories[i] = mis
                }

                this.check_auth(response)
                return response
        }

        async get_lantana(req: GetLantanaRequest): Promise<GetLantanaResponse> {
                const res = await this.gkill_fetch(this.get_lantana_address, {
                        'method': this.get_lantana_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()

                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetLantanaResponse = json
                if (!response.lantana_histories) {
                        response.lantana_histories = new Array<Lantana>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.lantana_histories.length; i++) {
                        const lantanas = new Lantana()
                        hydrate(lantanas, response.lantana_histories[i])
                        response.lantana_histories[i] = lantanas
                }

                this.check_auth(response)
                return response
        }

        async get_rekyou(req: GetReKyouRequest): Promise<GetReKyouResponse> {
                const res = await this.gkill_fetch(this.get_rekyou_address, {
                        'method': this.get_rekyou_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()

                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetReKyouResponse = json
                if (!response.rekyou_histories) {
                        response.rekyou_histories = new Array<ReKyou>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.rekyou_histories.length; i++) {
                        const rekyou = new ReKyou()
                        hydrate(rekyou, response.rekyou_histories[i])
                        response.rekyou_histories[i] = rekyou
                }

                this.check_auth(response)
                return response
        }

        async get_mirekyou(req: GetMiReKyouRequest): Promise<GetMiReKyouResponse> {
                const res = await this.gkill_fetch(this.get_mirekyou_address, {
                        'method': this.get_mirekyou_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()

                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetMiReKyouResponse = json
                if (!response.mirekyou_histories) {
                        response.mirekyou_histories = new Array<MiReKyou>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.mirekyou_histories.length; i++) {
                        const mirekyou = new MiReKyou()
                        hydrate(mirekyou, response.mirekyou_histories[i])
                        response.mirekyou_histories[i] = mirekyou
                }

                this.check_auth(response)
                return response
        }

        async get_git_commit_log(req: GetGitCommitLogRequest): Promise<GetGitCommitLogResponse> {
                const res = await this.gkill_fetch(this.get_git_commit_log_address, {
                        'method': this.get_git_commit_log_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()

                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetGitCommitLogResponse = json
                if (!response.git_commit_log_histories) {
                        response.git_commit_log_histories = new Array<GitCommitLog>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.git_commit_log_histories.length; i++) {
                        const git_commit_log = new GitCommitLog()
                        hydrate(git_commit_log, response.git_commit_log_histories[i])
                        response.git_commit_log_histories[i] = git_commit_log
                }

                this.check_auth(response)
                return response
        }

        async get_idf_kyou(req: GetIDFKyouRequest): Promise<GetIDFKyouResponse> {
                const res = await this.gkill_fetch(this.get_idf_kyou_address, {
                        'method': this.get_idf_kyou_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()

                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetIDFKyouResponse = json
                if (!response.idf_kyou_histories) {
                        response.idf_kyou_histories = new Array<IDFKyou>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.idf_kyou_histories.length; i++) {
                        const idf_kyou = new IDFKyou()
                        hydrate(idf_kyou, response.idf_kyou_histories[i])
                        response.idf_kyou_histories[i] = idf_kyou
                }

                this.check_auth(response)
                return response
        }

        async get_mi_board_list(req: GetMiBoardRequest): Promise<GetMiBoardResponse> {
                const res = await this.gkill_fetch(this.get_mi_board_list_address, {
                        'method': this.get_mi_board_list_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: GetMiBoardResponse = json
                this.check_auth(response)
                return response
        }

        async get_all_tag_names(req: GetAllTagNamesRequest): Promise<GetAllTagNamesResponse> {
                const res = await this.gkill_fetch(this.get_all_tag_names_address, {
                        'method': this.get_all_tag_names_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: GetAllTagNamesResponse = json
                this.check_auth(response)
                return response
        }

        async get_all_rep_names(req: GetAllRepNamesRequest): Promise<GetAllRepNamesResponse> {
                const res = await this.gkill_fetch(this.get_all_rep_names_address, {
                        'method': this.get_all_rep_names_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: GetAllRepNamesResponse = json
                this.check_auth(response)
                return response
        }

        async get_tags_by_target_id(req: GetTagsByTargetIDRequest): Promise<GetTagsByTargetIDResponse> {
                const res = await this.gkill_fetch(this.get_tags_by_target_id_address, {
                        'method': this.get_tags_by_target_id_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetTagsByTargetIDResponse = json
                if (!response.tags) {
                        response.tags = new Array<Tag>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したTagリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.tags.length; i++) {
                        const tag = new Tag()
                        hydrate(tag, response.tags[i])
                        response.tags[i] = tag
                }
                this.check_auth(response)
                return response
        }

        async get_tag_histories_by_tag_id(req: GetTagHistoryByTagIDRequest): Promise<GetTagHistoryByTagIDResponse> {
                const res = await this.gkill_fetch(this.get_tag_histories_by_tag_id_address, {
                        'method': this.get_tag_histories_by_tag_id_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetTagHistoryByTagIDResponse = json
                if (!response.tag_histories) {
                        response.tag_histories = new Array<Tag>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したTagリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.tag_histories.length; i++) {
                        const tag = new Tag()
                        hydrate(tag, response.tag_histories[i])
                        response.tag_histories[i] = tag
                }
                this.check_auth(response)
                return response
        }

        async get_texts_by_target_id(req: GetTextsByTargetIDRequest): Promise<GetTextsByTargetIDResponse> {
                const res = await this.gkill_fetch(this.get_texts_by_target_id_address, {
                        'method': this.get_texts_by_target_id_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetTextsByTargetIDResponse = json
                this.check_auth(response)
                if (!response.texts) {
                        response.texts = new Array<Text>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したTextリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.texts.length; i++) {
                        const text = new Text()
                        hydrate(text, response.texts[i])
                        response.texts[i] = text
                }
                this.check_auth(response)
                return response
        }

        async get_notifications_by_target_id(req: GetNotificationsByTargetIDRequest): Promise<GetNotificationsByTargetIDResponse> {
                const res = await this.gkill_fetch(this.get_notifications_by_target_id_address, {
                        'method': this.get_notifications_by_target_id_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetNotificationsByTargetIDResponse = json
                this.check_auth(response)
                if (!response.notifications) {
                        response.notifications = new Array<Notification>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したNotificationリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.notifications.length; i++) {
                        const notification = new Notification()
                        hydrate(notification, response.notifications[i])
                        response.notifications[i] = notification
                }
                this.check_auth(response)
                return response
        }

        async get_rekyous_by_target_id(req: GetReKyousByTargetIDRequest): Promise<GetReKyousByTargetIDResponse> {
                const res = await this.gkill_fetch(this.get_rekyous_by_target_id_address, {
                        'method': this.get_rekyous_by_target_id_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetReKyousByTargetIDResponse = json
                if (!response.rekyous) {
                        response.rekyous = new Array<ReKyou>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したReKyouリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.rekyous.length; i++) {
                        const rekyou = new ReKyou()
                        hydrate(rekyou, response.rekyous[i])
                        response.rekyous[i] = rekyou
                }
                this.check_auth(response)
                return response
        }

        async get_mirekyous_by_target_id(req: GetMiReKyousByTargetIDRequest): Promise<GetMiReKyousByTargetIDResponse> {
                const res = await this.gkill_fetch(this.get_mirekyous_by_target_id_address, {
                        'method': this.get_mirekyous_by_target_id_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetMiReKyousByTargetIDResponse = json
                if (!response.mirekyous) {
                        response.mirekyous = new Array<MiReKyou>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したMiReKyouリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.mirekyous.length; i++) {
                        const mirekyou = new MiReKyou()
                        hydrate(mirekyou, response.mirekyous[i])
                        response.mirekyous[i] = mirekyou
                }
                this.check_auth(response)
                return response
        }

        async get_text_history_by_text_id(req: GetTextHistoryByTextIDRequest): Promise<GetTextHistoryByTextIDResponse> {
                const res = await this.gkill_fetch(this.get_text_histories_by_text_id_address, {
                        'method': this.get_text_histories_by_text_id_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetTextHistoryByTextIDResponse = json
                this.check_auth(response)
                if (!response.text_histories) {
                        response.text_histories = new Array<Text>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したTextリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.text_histories.length; i++) {
                        const text = new Text()
                        hydrate(text, response.text_histories[i])
                        response.text_histories[i] = text
                }
                this.check_auth(response)
                return response
        }

        async get_notification_history_by_notification_id(req: GetNotificationHistoryByNotificationIDRequest): Promise<GetNotificationHistoryByNotificationIDResponse> {
                const res = await this.gkill_fetch(this.get_notification_histories_by_notification_id_address, {
                        'method': this.get_notification_histories_by_notification_id_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetNotificationHistoryByNotificationIDResponse = json
                this.check_auth(response)
                if (!response.notification_histories) {
                        response.notification_histories = new Array<Notification>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したNotificationリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.notification_histories.length; i++) {
                        const notification = new Notification()
                        hydrate(notification, response.notification_histories[i])
                        response.notification_histories[i] = notification
                }
                this.check_auth(response)
                return response
        }



        async get_application_config(req: GetApplicationConfigRequest, not_load_all?: boolean): Promise<GetApplicationConfigResponse> {
                const res = await this.gkill_fetch(this.get_application_config_address, {
                        'method': this.get_application_config_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response = json as unknown as GetApplicationConfigResponse
                this.check_auth(response)

                const application_config = Object.assign(new ApplicationConfig(), response.application_config)

                if (!application_config.tag_struct) application_config.tag_struct = new TagStructElementData()
                if (!application_config.device_struct) application_config.device_struct = new DeviceStructElementData()
                if (!application_config.rep_struct) application_config.rep_struct = new RepStructElementData()
                if (!application_config.rep_type_struct) application_config.rep_type_struct = new RepTypeStructElementData()
                if (!application_config.mi_board_struct) application_config.mi_board_struct = new MiBoardStructElementData()
                if (!application_config.kftl_template_struct) application_config.kftl_template_struct = new KFTLTemplateElementData()

                if (!application_config.tag_struct.children) {
                        application_config.tag_struct.id = this.generate_uuid()
                        application_config.tag_struct.children = []
                        application_config.tag_struct.is_dir = true
                }
                if (!application_config.rep_struct.children) {
                        application_config.rep_struct.id = this.generate_uuid()
                        application_config.rep_struct.children = []
                        application_config.rep_struct.is_dir = true
                }
                if (!application_config.rep_type_struct.children) {
                        application_config.rep_type_struct.id = this.generate_uuid()
                        application_config.rep_type_struct.children = []
                        application_config.rep_type_struct.is_dir = true
                }
                if (!application_config.device_struct.children) {
                        application_config.device_struct.id = this.generate_uuid()
                        application_config.device_struct.children = []
                        application_config.device_struct.is_dir = true
                }
                if (!application_config.mi_board_struct.children) {
                        application_config.mi_board_struct.id = this.generate_uuid()
                        application_config.mi_board_struct.children = []
                        application_config.mi_board_struct.is_dir = true
                }
                if (!application_config.kftl_template_struct.children) {
                        application_config.kftl_template_struct.id = this.generate_uuid()
                        application_config.kftl_template_struct.children = []
                        application_config.kftl_template_struct.is_dir = true
                }

                // ルートノードのname/keyがブランクのままDBに保存されないようにする
                for (const root_struct of [
                        application_config.tag_struct,
                        application_config.rep_struct,
                        application_config.rep_type_struct,
                        application_config.device_struct,
                        application_config.mi_board_struct,
                        application_config.kftl_template_struct,
                ]) {
                        if (!root_struct.name) root_struct.name = FOLDABLE_STRUCT_ROOT_KEY
                        if (!root_struct.key) root_struct.key = FOLDABLE_STRUCT_ROOT_KEY
                }
                if (!application_config.dnote_json_data) {
                        // 「定義の配列」の空。以前は定義が1つだった頃の形（項目の配列・リストの配列）を入れていて、
                        // 空の定義が2つと読まれ、集計ビューに「デフォルト」のタブが2つ並んでいた
                        application_config.dnote_json_data = []
                }

                response.application_config = application_config
                this.check_auth(response)
                if (not_load_all) {
                        return response
                }

                await response.application_config.load_all()

                const has_document = typeof document !== 'undefined';
                if (has_document) {
                        this.set_google_map_api_key(response.application_config.google_map_api_key)
                        this.set_saved_application_config(response.application_config)
                        this.set_default_page_to_cookie(response.application_config.default_page)
                }
                response.application_config.is_loaded = true
                return response
        }

        async get_server_configs(req: GetServerConfigsRequest): Promise<GetServerConfigsResponse> {
                const res = await this.gkill_fetch(this.get_server_configs_address, {
                        'method': this.get_server_configs_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: GetServerConfigsResponse = json
                this.check_auth(response)
                // fetchが返すのはただのオブジェクトでメソッドを持たない。
                // 受け取り側は clone() を呼ぶので、ここでクラスに詰め直しておく
                response.server_configs = (response.server_configs ?? []).map((server_config) => {
                        const config = Object.assign(new ServerConfig(), server_config)
                        config.is_loaded = true
                        return config
                })
                return response
        }

        async upload_files(req: UploadFilesRequest): Promise<UploadFilesResponse> {
                const res = await this.gkill_fetch(this.upload_files_address, {
                        'method': this.upload_files_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UploadFilesResponse = json
                this.check_auth(response)

                hydrate(response, json, { date_suffixes: [] })
                // 取得したKyouリストの型変換（そのままキャストしてもメソッドを持たないため）
                if (!response.uploaded_kyous) response.uploaded_kyous = []
                for (let i = 0; i < response.uploaded_kyous.length; i++) {
                        const kyou = new Kyou()
                        hydrate(kyou, response.uploaded_kyous[i])
                        response.uploaded_kyous[i] = kyou
                }

                return response
        }

        async upload_gpslog_files(req: UploadGPSLogFilesRequest): Promise<UploadGPSLogFilesResponse> {
                const res = await this.gkill_fetch(this.upload_gpslog_files_address, {
                        'method': this.upload_gpslog_files_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UploadGPSLogFilesResponse = json
                this.check_auth(response)
                return response
        }

        async update_application_config(req: UpdateApplicationConfigRequest): Promise<UpdateApplicationConfigResponse> {
                this.set_use_dark_theme(req.application_config.use_dark_theme)
                // 用意されたノードの表示名（「タグなし」など）を、言語によらない値へ戻して保存する。画面のツリーは変えない
                const body = JSON.parse(JSON.stringify(req))
                restore_reserved_struct_names(body.application_config)
                const res = await this.gkill_fetch(this.update_application_config_address, {
                        'method': this.update_application_config_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(body),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateApplicationConfigResponse = json
                this.check_auth(response)
                await delete_gkill_config_cache()
                return response
        }

        async update_account_status(req: UpdateAccountStatusRequest): Promise<UpdateAccountStatusResponse> {
                const res = await this.gkill_fetch(this.update_account_status_address, {
                        'method': this.update_account_status_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateAccountStatusResponse = json
                this.check_auth(response)
                return response
        }

        async update_account_passwordless_local_login(req: UpdateAccountPasswordlessLocalLoginRequest): Promise<UpdateAccountPasswordlessLocalLoginResponse> {
                const res = await this.gkill_fetch(this.update_account_passwordless_local_login_address, {
                        'method': this.update_account_passwordless_local_login_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateAccountPasswordlessLocalLoginResponse = json
                this.check_auth(response)
                return response
        }

        async update_user_reps(req: UpdateUserRepsRequest): Promise<UpdateUserRepsResponse> {
                const res = await this.gkill_fetch(this.update_user_reps_address, {
                        'method': this.update_user_reps_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateUserRepsResponse = json
                this.check_auth(response)
                return response
        }

        async update_server_config(req: UpdateServerConfigsRequest): Promise<UpdateServerConfigsResponse> {
                const res = await this.gkill_fetch(this.update_server_configs_address, {
                        'method': this.update_server_configs_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UpdateServerConfigsResponse = json
                this.check_auth(response)
                return response
        }

        async add_account(req: AddAccountRequest): Promise<AddAccountResponse> {
                const res = await this.gkill_fetch(this.add_account_address, {
                        'method': this.add_account_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                        credentials: 'include',
                })
                const json = await res.json()
                const response: AddAccountResponse = json
                this.check_auth(response)
                return response
        }

        async generate_tls_file(req: GenerateTLSFileRequest): Promise<GenerateTLSFileResponse> {
                const res = await this.gkill_fetch(this.generate_tls_file_address, {
                        'method': this.generate_tls_file_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: GenerateTLSFileResponse = json
                this.check_auth(response)
                return response
        }

        async get_gps_log(req: GetGPSLogRequest): Promise<GetGPSLogResponse> {
                const res = await this.gkill_fetch(this.get_gps_log_address, {
                        'method': this.get_gps_log_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })

                const json = await res.json()

                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetGPSLogResponse = json
                if (!response.gps_logs) {
                        response.gps_logs = new Array<GPSLog>()
                }

                hydrate(response, json, { date_suffixes: [] })
                // 取得したリストの型変換（そのままキャストしてもメソッドを持たないため）
                for (let i = 0; i < response.gps_logs.length; i++) {
                        const gpslog = new GPSLog()
                        hydrate(gpslog, response.gps_logs[i])
                        response.gps_logs[i] = gpslog
                }
                response.matched_ranges = hydrate_gps_log_ranges(json.matched_ranges)
                this.check_auth(response)
                return response
        }

        async get_share_kyou_list_infos(req: GetShareKyouListInfosRequest): Promise<GetShareKyouListInfosResponse> {
                const res = await this.gkill_fetch(this.get_share_kyou_list_infos_address, {
                        'method': this.get_share_kyou_list_infos_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: GetShareKyouListInfosResponse = new GetShareKyouListInfosResponse()
                hydrate(response, json, { date_suffixes: [] })
                for (let i = 0; i < response.share_kyou_list_infos.length; i++) {
                        const share_kyou_list_info = new ShareKyousInfo()
                        hydrate(share_kyou_list_info, json.share_kyou_list_infos[i], { date_suffixes: [] })
                        response.share_kyou_list_infos[i] = share_kyou_list_info
                }
                this.check_auth(response)
                return response
        }

        async add_share_kyou_list_info(req: AddShareKyouListInfoRequest): Promise<AddShareKyouListInfoResponse> {
                const res = await this.gkill_fetch(this.add_share_kyou_list_info_address, {
                        'method': this.add_share_kyou_list_info_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                        credentials: 'include',
                })
                const json = await res.json()
                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: AddShareKyouListInfoResponse = new AddShareKyouListInfoResponse()
                hydrate(response, json, { date_suffixes: [] })
                const share_kyou_list_info = new ShareKyousInfo()
                hydrate(share_kyou_list_info, json.share_kyou_list_info, { date_suffixes: [] })
                response.share_kyou_list_info = share_kyou_list_info
                this.check_auth(response)
                return response
        }

        async update_share_kyou_list_info(req: UpdateShareKyouListInfoRequest): Promise<UpdateShareKyouListInfoResponse> {
                const res = await this.gkill_fetch(this.update_share_kyou_list_info_address, {
                        'method': this.update_share_kyou_list_info_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: UpdateShareKyouListInfoResponse = new UpdateShareKyouListInfoResponse()
                hydrate(response, json, { date_suffixes: [] })
                const share_kyou_list_info = new ShareKyousInfo()
                hydrate(share_kyou_list_info, json.share_kyou_list_info, { date_suffixes: [] })
                response.share_kyou_list_info = share_kyou_list_info
                this.check_auth(response)
                return response
        }

        async delete_share_kyou_list_infos(req: DeleteShareKyouListInfosRequest): Promise<DeleteShareKyouListInfosResponse> {
                const res = await this.gkill_fetch(this.delete_share_kyou_list_infos_address, {
                        'method': this.delete_share_kyou_list_infos_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                // Response型に合わせる（そのままキャストしてもメソッドを持たないため）
                const response: DeleteShareKyouListInfosResponse = new DeleteShareKyouListInfosResponse()
                hydrate(response, json, { date_suffixes: [] })
                this.check_auth(response)
                return response
        }

        /**
         * rykv の画面を HTML へ出力する。
         *
         * 応答は JSON で、HTML（single）か ZIP の base64（sidecar）が入っている。
         * **ファイルそのものを body で受け取る形にはできない** —— gkill_fetch が
         * JSON 以外の応答を bad_response の合成応答に変えるため（ADR-0712）。
         */
        async export_kyou_html(req: ExportKyouHTMLRequest): Promise<ExportKyouHTMLResponse> {
                const res = await this.gkill_fetch(this.export_kyou_html_address, {
                        'method': this.export_kyou_html_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: ExportKyouHTMLResponse = new ExportKyouHTMLResponse()
                hydrate(response, json, { date_suffixes: [] })
                return response
        }

        async get_shared_kyous(req: GetSharedKyousRequest): Promise<GetSharedKyousResponse> {
                const res = await this.gkill_fetch(this.get_shared_kyous_address, {
                        'method': this.get_shared_kyous_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: GetSharedKyousResponse = new GetSharedKyousResponse()
                hydrate(response, json, { date_suffixes: [] })
                // 共有ページは全typed・添付データを一括で返すため応答が大きくなりうる。
                // 各配列をチャンクに分け、間で yield しながらインスタンス化する(1チャンク未満の配列はyieldなしで即完了)
                const signal = req.abort_controller?.signal
                const hydrate_list = async <T extends object>(list: Array<unknown> | null | undefined, factory: () => T): Promise<Array<T>> => {
                        if (!list) {
                                return []
                        }
                        await hydrate_all_chunked(list, factory, { signal })
                        return list as Array<T>
                }
                response.kyous = await hydrate_list(json.kyous, () => new Kyou())
                response.kmemos = await hydrate_list(json.kmemos, () => new Kmemo())
                response.kcs = await hydrate_list(json.kcs, () => new KC())
                response.timeiss = await hydrate_list(json.timeiss, () => new TimeIs())
                response.mis = await hydrate_list(json.mis, () => new Mi())
                response.nlogs = await hydrate_list(json.nlogs, () => new Nlog())
                response.lantanas = await hydrate_list(json.lantanas, () => new Lantana())
                response.urlogs = await hydrate_list(json.urlogs, () => new URLog())
                response.idf_kyous = await hydrate_list(json.idf_kyous, () => new IDFKyou())
                response.rekyous = await hydrate_list(json.rekyous, () => new ReKyou())
                response.mirekyous = await hydrate_list(json.mirekyous, () => new MiReKyou())
                response.git_commit_logs = await hydrate_list(json.git_commit_logs, () => new GitCommitLog())
                response.gps_logs = await hydrate_list(json.gps_logs, () => new GPSLog())
                response.matched_gps_ranges = hydrate_gps_log_ranges(json.matched_gps_ranges)
                response.attached_tags = await hydrate_list(json.attached_tags, () => new Tag())
                response.attached_texts = await hydrate_list(json.attached_texts, () => new Text())
                response.attached_timeiss = await hydrate_list(json.attached_timeiss, () => new TimeIs())
                response.attached_timeis_kyous = await hydrate_list(json.attached_timeis_kyous, () => new Kyou())
                return response
        }

        async get_repositories(req: GetRepositoriesRequest): Promise<GetRepositoriesResponse> {
                const res = await this.gkill_fetch(this.get_repositories_address, {
                        'method': this.get_repositories_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: GetRepositoriesResponse = json
                this.check_auth(response)
                return response
        }

        async get_gkill_notification_public_key(req: GetGkillNotificationPublicKeyRequest): Promise<GetGkillNotificationPublicKeyResponse> {
                const res = await this.gkill_fetch(this.get_gkill_notification_public_key_address, {
                        'method': this.get_gkill_notification_public_key_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: GetGkillNotificationPublicKeyResponse = json
                this.check_auth(response)
                return response
        }

        async register_gkill_notification(req: RegisterGkillNotificationRequest): Promise<RegisterGkillNotificationResponse> {
                const res = await this.gkill_fetch(this.register_gkill_notification_address, {
                        'method': this.register_gkill_notification_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: RegisterGkillNotificationResponse = json
                this.check_auth(response)
                return response
        }

        async open_directory(req: OpenDirectoryRequest): Promise<OpenDirectoryResponse> {
                const res = await this.gkill_fetch(this.open_directory_address, {
                        'method': this.open_directory_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: OpenDirectoryResponse = json
                this.check_auth(response)
                return response
        }

        async open_file(req: OpenFileRequest): Promise<OpenFileResponse> {
                const res = await this.gkill_fetch(this.open_file_address, {
                        'method': this.open_file_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: OpenFileResponse = json
                this.check_auth(response)
                return response
        }

        async reload_repositories(req: ReloadRepositoriesRequest): Promise<ReloadRepositoriesResponse> {
                await delete_gkill_kyou_cache(null)
                this.set_last_cache_update_time(null)
                const res = await this.gkill_fetch(this.reload_repositories_address, {
                        'method': this.reload_repositories_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: ReloadRepositoriesResponse = json
                this.check_auth(response)
                return response
        }

        async get_updated_datas_by_time(req: GetUpdatedDatasByTimeRequest): Promise<GetUpdatedDatasByTimeResponse> {
                const res = await this.gkill_fetch(this.get_updated_datas_by_time_address, {
                        'method': this.get_updated_datas_by_time_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: GetUpdatedDatasByTimeResponse = json
                this.check_auth(response)
                return response
        }

        async commit_tx(req: CommitTXRequest): Promise<CommitTXResponse> {
                const res = await this.gkill_fetch(this.commit_tx_address, {
                        'method': this.commit_tx_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: CommitTXResponse = json
                this.check_auth(response)
                return response
        }

        // 記録を連鎖して論理削除する（付随データと参照元ごと。1つのトランザクション）
        async delete_kyou_cascade(req: DeleteKyouCascadeRequest): Promise<DeleteKyouCascadeResponse> {
                const res = await this.gkill_fetch(this.delete_kyou_cascade_address, {
                        'method': this.delete_kyou_cascade_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: DeleteKyouCascadeResponse = json
                this.check_auth(response)
                return response
        }

        // 記録を削除するといっしょに消えるものを調べる（読むだけ）
        async get_delete_kyou_cascade_targets(req: GetDeleteKyouCascadeTargetsRequest): Promise<GetDeleteKyouCascadeTargetsResponse> {
                const res = await this.gkill_fetch(this.get_delete_kyou_cascade_targets_address, {
                        'method': this.get_delete_kyou_cascade_targets_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: GetDeleteKyouCascadeTargetsResponse = json
                this.check_auth(response)
                return response
        }

        async discard_tx(req: DiscardTXRequest): Promise<DiscardTXResponse> {
                const res = await this.gkill_fetch(this.discard_tx_address, {
                        'method': this.discard_tx_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: DiscardTXResponse = json
                this.check_auth(response)
                return response
        }

        // メモ帳（KFTL）のテキストをサーバに解釈・記録させる。解釈と書き込みはサーバの1実装だけ（ADR-0507）。
        // 失敗したときは何も残らない（応答の created は空）。
        async submit_kftl_text(req: SubmitKFTLTextRequest): Promise<SubmitKFTLTextResponse> {
                const res = await this.gkill_fetch(this.submit_kftl_text_address, {
                        'method': this.submit_kftl_text_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: SubmitKFTLTextResponse = json
                this.check_auth(response)
                // メモ帳の「。タグ」はサーバ側で付く（add_tag を通らない）。タグ名一覧のキャッシュを
                // 捨てないと、作ったタグがタグツリーに出ず、デフォルトの検索条件（クリアで作り直すもの）からも抜ける
                if (!response.errors || response.errors.length === 0) {
                        await delete_gkill_all_tag_names_cache()
                }
                return response
        }

        // メモ帳（KFTL）のテキストを解析だけする。何も書かない。
        // 書き間違いは errors ではなく invalid_lines に載る（HTTP 200）。
        async parse_kftl_text(req: ParseKFTLTextRequest): Promise<ParseKFTLTextResponse> {
                const res = await this.gkill_fetch(this.parse_kftl_text_address, {
                        'method': this.parse_kftl_text_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: ParseKFTLTextResponse = json
                this.check_auth(response)
                return response
        }

        async browse_zip_contents(req: BrowseZipContentsRequest): Promise<BrowseZipContentsResponse> {
                const res = await this.gkill_fetch(this.browse_zip_contents_address, {
                        'method': this.browse_zip_contents_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: BrowseZipContentsResponse = json
                this.check_auth(response)
                return response
        }

        async get_idf_kyou_by_relative_path(req: GetIDFKyouByRelativePathRequest): Promise<GetIDFKyouByRelativePathResponse> {
                const res = await this.gkill_fetch(this.get_idf_kyou_by_relative_path_address, {
                        'method': this.get_idf_kyou_by_relative_path_method,
                        headers: {
                                'Content-Type': 'application/json'
                        },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: GetIDFKyouByRelativePathResponse = json
                this.check_auth(response)
                return response
        }

        async get_plugin_list(req: GetPluginListRequest): Promise<GetPluginListResponse> {
                const res = await this.gkill_fetch(this.get_plugin_list_address, {
                        'method': this.get_plugin_list_method,
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: GetPluginListResponse = json
                this.check_auth(response)
                return response
        }

        async get_plugin_content_html(req: GetPluginContentHTMLRequest): Promise<GetPluginContentHTMLResponse> {
                const res = await this.gkill_fetch(this.get_plugin_content_html_address, {
                        'method': this.get_plugin_content_html_method,
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: GetPluginContentHTMLResponse = json
                this.check_auth(response)
                return response
        }

        /**
         * プラグインの記録に付いた写真・動画の中身を取る。取れなければ null（理由はコンソールに出す）。
         *
         * /files/ と同じくファイルをそのまま返す経路なので、errors の配列は無い。認証は Cookie で行われる。
         */
        async get_plugin_attachment(rep_name: string, kyou_id: string, key: string): Promise<Blob | null> {
                const query = new URLSearchParams({ rep_name: rep_name, kyou_id: kyou_id, key: key })
                try {
                        const res = await fetch('/plugin_attachments/?' + query.toString())
                        if (res.ok) {
                                // 途中で切れた応答は、ここで例外になる（Content-Length と合わない）
                                return await res.blob()
                        }
                        console.warn('[GkillAPI] plugin attachment:', res.status)
                } catch (e: unknown) {
                        console.warn('[GkillAPI] plugin attachment:', e)
                }
                return null
        }

        async get_plugin_config_html(req: GetPluginConfigHTMLRequest): Promise<GetPluginConfigHTMLResponse> {
                const res = await this.gkill_fetch(this.get_plugin_config_html_address, {
                        'method': this.get_plugin_config_html_method,
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: GetPluginConfigHTMLResponse = json
                this.check_auth(response)
                return response
        }

        async post_plugin_config(req: PostPluginConfigRequest): Promise<PostPluginConfigResponse> {
                const res = await this.gkill_fetch(this.post_plugin_config_address, {
                        'method': this.post_plugin_config_method,
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: PostPluginConfigResponse = json
                this.check_auth(response)
                return response
        }

        // ── スキル（$GKILL_HOME/skills/<user_id>/<name>/。ADR-0634） ──
        // 画面は一覧・表示・zip のダウンロード・zip のアップロード（丸ごと置き換え）・スキル丸ごとの削除だけ。
        // ファイル単位の書き込み（/api/write_skill_file）は MCP だけが使うので、ここには置かない。

        async get_skill_list(req: GetSkillListRequest): Promise<GetSkillListResponse> {
                const res = await this.gkill_fetch(this.get_skill_list_address, {
                        'method': this.get_skill_list_method,
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: GetSkillListResponse = json
                this.check_auth(response)
                return response
        }

        async get_skill(req: GetSkillRequest): Promise<GetSkillResponse> {
                const res = await this.gkill_fetch(this.get_skill_address, {
                        'method': this.get_skill_method,
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: GetSkillResponse = json
                this.check_auth(response)
                return response
        }

        async download_skill(req: DownloadSkillRequest): Promise<DownloadSkillResponse> {
                const res = await this.gkill_fetch(this.download_skill_address, {
                        'method': this.download_skill_method,
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: DownloadSkillResponse = json
                this.check_auth(response)
                return response
        }

        async upload_skill(req: UploadSkillRequest): Promise<UploadSkillResponse> {
                const res = await this.gkill_fetch(this.upload_skill_address, {
                        'method': this.upload_skill_method,
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: UploadSkillResponse = json
                this.check_auth(response)
                return response
        }

        async delete_skill(req: DeleteSkillRequest): Promise<DeleteSkillResponse> {
                const res = await this.gkill_fetch(this.delete_skill_address, {
                        'method': this.delete_skill_method,
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify(req),
                        signal: req.abort_controller?.signal,
                })
                const json = await res.json()
                const response: DeleteSkillResponse = json
                this.check_auth(response)
                return response
        }

        private gkill_session_id_cookie_key = "gkill_session_id"

        /**
         * セッションIDをcookieから読む。
         *
         * **メモ化してはいけない。** サーバが Set-Cookie で更新する経路があり、
         * 古い値を使うと「理由なくログアウトする」という追いづらい症状になる。
         *
         * かわりにcookie を調べる処理のほうを軽くしてある。以前は `document.cookie.split(';')` で
         * 全cookieの配列を作り、さらに `.find(closure)` の中で `split('=')` していた。
         * これは GkillAPIRequest のコンストラクタから呼ばれるので、
         * 一覧の1行につき3〜5個作られるリクエストオブジェクトのぶんだけ積み上がる。
         */
        get_session_id(): string {
                const key = this.gkill_session_id_cookie_key.trim()
                const cookie_string = document.cookie
                let session_id = ""
                let position = 0
                while (position < cookie_string.length) {
                        let separator = cookie_string.indexOf(';', position)
                        if (separator === -1) {
                                separator = cookie_string.length
                        }
                        const equal = cookie_string.indexOf('=', position)
                        if (equal !== -1 && equal < separator) {
                                if (cookie_string.slice(position, equal).trim() === key) {
                                        session_id = cookie_string.slice(equal + 1, separator).trim()
                                        break
                                }
                        }
                        position = separator + 1
                }

                if (!session_id) {
                        this.set_session_id("")
                        session_id = ""
                }
                return session_id
        }

        async get_session_id_from_cookie_store(): Promise<string> {
                if (typeof cookieStore !== 'undefined') {
                        const session_id = await cookieStore.get(this.gkill_session_id_cookie_key)
                        if (session_id && session_id.value) {
                                return session_id.value
                        }
                }
                return ""
        }

        set_session_id(session_id: string): void {
                this.write_persistent_cookie(this.gkill_session_id_cookie_key, session_id)
        }

        // 有効期限つきの cookieを path=/ + SameSite=Lax で書く。https のときだけ Secure を付ける。
        // （--disable_tls の LAN 平文HTTP で無条件 Secure を付けるとクッキーがエラーも出ずに保存されず、
        //  ログインループになる。localhost http も secure context ではないので条件分岐で両立する）
        // HttpOnly 化はセッションをボディで送る現アーキテクチャの作り替えを伴うため中期の別件。
        private write_persistent_cookie(name: string, value: string): void {
                const secure = window.location.protocol === 'https:' ? '; Secure' : ''
                if (value === "") {
                        document.cookie = name + "=; max-age=0; path=/; SameSite=Lax" + secure
                } else {
                        document.cookie = name + "=" + value + "; max-age=" + (86400 * 400) + "; path=/; SameSite=Lax" + secure
                }
        }

        private google_map_api_key_cookie_key = "google_map_api_key"

        get_google_map_api_key(): string {
                const cookies = document.cookie.split(';')
                let google_map_api_key = cookies.find(
                        (cookie) => cookie.split('=')[0].trim() === this.google_map_api_key_cookie_key.trim()
                )?.replace(this.google_map_api_key_cookie_key + "=", "")

                if (!google_map_api_key) {
                        this.set_google_map_api_key("")
                        google_map_api_key = ""
                }
                return google_map_api_key
        }

        set_google_map_api_key(google_map_api_key: string): void {
                if (google_map_api_key === "") {
                        document.cookie = this.google_map_api_key_cookie_key + "=" + google_map_api_key + "; max-age=0"
                } else {
                        document.cookie = this.google_map_api_key_cookie_key + "=" + google_map_api_key + "; max-age=" + 86400 * 400
                }
        }

        generate_uuid(): string {
                const bytes = new Uint8Array(16)
                crypto.getRandomValues(bytes)
                bytes[6] = (bytes[6] & 0x0f) | 0x40
                bytes[8] = (bytes[8] & 0x3f) | 0x80
                const hex = Array.from(bytes).map(b => b.toString(16).padStart(2, '0')).join('')
                return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
        }

        // protected なのは、通信をしない派生（GkillAPIForExportedKyou）が
        // **1箇所で全部の通信を止められるようにする**ため。メソッドを1本ずつ上書きして
        // 禁止する形にすると、本体に API が増えたときに気づかず漏れる
        protected async gkill_fetch(input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
                let res: Response
                try {
                        res = await fetch(input, init)
                } catch (e) {
                        if (!navigator.onLine || (e instanceof TypeError)) {
                                // オフラインは PWA では想定内の状態。ここを error にすると
                                // 電波の無い場所で使うたびにコンソールにエラーが出る。
                                console.warn('[GkillAPI] network error:', e)
                                return GkillAPI.synthesize_error_response(GkillErrorCodes.network_error, i18n.global.t('NETWORK_ERROR_MESSAGE'))
                        }
                        throw e
                }

                // JSON 以外の応答（プロキシの HTML エラーページ、止まっているサーバの代わりに応答する何か）。
                // 呼び出し側はステータスを見ずに res.json() するので、ここで受けないと SyntaxError が
                // unhandledrejection になって、利用者には「押しても何も起きない」にしか見えない。
                // Content-Type が無い応答（テストのモック等）は従来どおりそのまま通す。
                const content_type = GkillAPI.response_content_type(res)
                if (content_type !== '' && !/json/i.test(content_type)) {
                        let snippet = ''
                        try {
                                snippet = (await res.text()).slice(0, 200)
                        } catch (_e) {
                                // 本文が読めなくても、JSON でなかったことだけ伝えればよい
                        }
                        console.warn('[GkillAPI] non-JSON response:', res.status, content_type, snippet)
                        return GkillAPI.synthesize_error_response(
                                GkillErrorCodes.bad_response,
                                i18n.global.t('BAD_RESPONSE_ERROR_MESSAGE', [String(res.status)]),
                                res.status,
                        )
                }
                return res
        }

        // Response の Content-Type。headers を持たないモック（テスト）では空文字
        private static response_content_type(res: Response): string {
                try {
                        return res.headers?.get?.('content-type') ?? ''
                } catch (_e) {
                        return ''
                }
        }

        // クライアント側で作る失敗応答。サーバの形（errors / messages とも配列、error_kind 付き）に合わせる。
        // ステータスは呼び出し側が見ないので、渡されなければ 200 のまま（従来どおり）
        private static synthesize_error_response(error_code: string, error_message: string, status: number = 200): Response {
                const body = {
                        errors: [{
                                error_code: error_code,
                                error_message: error_message,
                                error_kind: GkillErrorCodes.network_error === error_code ? 'network' : 'server',
                                reason: '',
                        }],
                        messages: [],
                }
                // Response のコンストラクタは 200〜599 しか受け付けない
                const response_status = status >= 200 && status <= 599 ? status : 200
                return new Response(JSON.stringify(body), {
                        status: response_status,
                        headers: { 'Content-Type': 'application/json' }
                })
        }

        /**
         * メディア（画像・動画・添付ファイル）の URL を、その環境で読める形へ解決する。
         *
         * このクラスでは受け取った URL をそのまま返す（サーバの /files/ から配る）。「HTML で出力」したファイルだけが、
         * 埋め込んだ data: URI やサイドカーの相対パスへ差し替える。
         * 呼ぶのは use-idf-kyou-view.ts の build_media_url と markdown-to-html.ts。
         */
        resolve_media_url(url: string): string {
                return url
        }

        /**
         * IDF のテキスト / Markdown 本文の埋め込みを返す。
         *
         * 基底は null（従来どおり file_url を fetch する）。「HTML で出力」したファイルだけが
         * 埋め込んだバイト列を返す。**文字コードの判定はここではしない** ——
         * decode-text.ts の detect_and_decode_text が唯一の判定者で、
         * サーバ側に同じ判定を書くと2実装になって必ずずれる。
         */
        get_exported_idf_text_bytes(_kyou_id: string): Uint8Array | null {
                return null
        }

        /**
         * そのメディアが「サイズの上限に収まらず含められなかった」ものかを返す。
         *
         * 基底は常に false。「HTML で出力」したファイルだけが true を返しうる。
         * 画面はこれを見て「含まれていません」の代わりを出す ——
         * 出さないと、表示できない画像やリンク切れとしか見えない。
         */
        is_exported_media_dropped(_url: string): boolean {
                return false
        }

        /**
         * 「タグ無し」の仮想タグを選択肢に出してよいか。
         *
         * 基底は常に true（本体では必ず出す）。「HTML で出力」したファイルだけが、
         * 出力した本人がチェックを外していたときに false を返す。
         */
        is_exported_no_tags_allowed(): boolean {
                return true
        }

        /**
         * 埋め込んだ GPSLog が収まる時刻の範囲を返す。
         *
         * このクラスでは null。「HTML で出力」したファイルだけが、埋め込んだ GPSLog の端から端を返す。
         *
         * 検索条件に期間が無いとき、ヒートマップの集計の期間に使う（use-gps-heatmap.ts）。
         * 手元に全部の点があるので、期間を知るために取りに行かなくてよい。
         */
        get_exported_gps_log_window(): { start_time: Date, end_time: Date } | null {
                return null
        }

        // 認証が通っていなかったらログイン画面に遷移する
        check_auth(res: GkillAPIResponse): void {
                if (!res.errors || res.errors.length == 0) {
                        return
                }

                const has_window = typeof window !== 'undefined';
                const has_document = typeof document !== 'undefined';

                res.errors.forEach(error => {
                        switch (error.error_code) {
                                case "ERR000013": // AccountSessionNotFoundError
                                case "ERR000002": // AccountNotFoundError
                                case "ERR000238": // AccountDisabledError
                                case "ERR000373": // AccountSessionExpiredError
                                        // **ログイン画面にいるときは飛ばさない。**
                                        // ログイン失敗でもここを通ることがあるので（存在しないユーザIDを ERR000002 で返す古いサーバなど。今のサーバは ERR000005）、
                                        // そのまま移動させると location.replace("/") でページごと作り直され、
                                        // login-page.vue がいま出したばかりのエラー表示が消える。
                                        // 利用者から見ると「画面が一瞬光って、理由も出ないまま元のまま」になる。
                                        // 行き先は同じ "/" なので、飛ばさないことで失うものは無い。
                                        if (has_window && is_on_login_page(window.location.pathname)) {
                                                if (has_document) {
                                                        this.set_session_id("")
                                                }
                                                return
                                        }
                                        if (has_document && has_window) {
                                                // リダイレクト前にブラウザ側の状態(①②・localStorage・全cookie)を削除する。
                                                // check_authは同期だが、window.location.replaceで即離脱するため
                                                // 非同期のキャッシュ削除が中断されないようにawaitしてから遷移する。
                                                void (async () => {
                                                        try {
                                                                await this.clear_browser_datas()
                                                        } catch (_e) {
                                                                // Cache API等が利用できない環境ではスキップ
                                                        }
                                                        window.location.replace("/")
                                                })()
                                        } else if (has_document) {
                                                this.set_session_id("")
                                        }
                                        return
                        }
                })
        }

        private saved_application_config: ApplicationConfig | null
        set_saved_application_config(application_config: ApplicationConfig): void {
                this.saved_application_config = application_config
        }
        get_saved_application_config(): ApplicationConfig | null {
                return this.saved_application_config
        }

        /**
         * 列状態(検索条件・スクロール位置)の保存キーにインスタンスの枝番を足す。
         *
         * ポート(rudbeckia)では同じ画面を複数枚開けるので、単一キーのままだと
         * 2枚目が1枚目の列条件を上書きする。空文字は従来キーそのまま
         * （＝単独ページと1枚目が今までの保存内容をそのまま引き継ぐ）。
         *
         * **枝番に uuid を使ってはいけない** ―― 復元時に同じキーを引けなくなり、
         * 列が毎回まっさらに戻ったうえで localStorage のキーが増え続ける。
         */
        private with_instance_key(base_key: string, instance_key: string): string {
                if (!instance_key || instance_key === "") {
                        return base_key
                }
                return `${base_key}_${instance_key}`
        }

        private rykv_find_kyou_querys_localstorage_key = "rykv_find_kyou_querys"
        set_saved_rykv_find_kyou_querys(querys: Array<FindKyouQuery>, instance_key: string): void {
                window.localStorage.setItem(this.with_instance_key(this.rykv_find_kyou_querys_localstorage_key, instance_key), JSON.stringify(querys))
        }
        get_saved_rykv_find_kyou_querys(instance_key: string): Array<FindKyouQuery> {
                const query_json_string = window.localStorage.getItem(this.with_instance_key(this.rykv_find_kyou_querys_localstorage_key, instance_key))
                if (!query_json_string) {
                        return new Array<FindKyouQuery>()
                }
                const querys_json = JSON.parse(query_json_string) as Array<Record<string, unknown>>
                if (!querys_json) {
                        return new Array<FindKyouQuery>()
                }
                // parse_find_kyou_query が旧形式(use_*入り)の正規化と日付の復元まで担当する。
                // hydrate だと旧キーがインスタンスに追加され、deep_equals のキー数の比較が合わなくなる
                const querys = Array<FindKyouQuery>()
                let migrated_from_legacy = false
                for (let i = 0; i < querys_json.length; i++) {
                        migrated_from_legacy = is_legacy_find_kyou_query_json(querys_json[i]) || migrated_from_legacy
                        querys.push(FindKyouQuery.parse_find_kyou_query(querys_json[i]))
                }
                if (this.repair_saved_query_ids(querys) || migrated_from_legacy) {
                        this.set_saved_rykv_find_kyou_querys(querys, instance_key)
                }
                return querys
        }

        // query_idは列の恒久IDなので、空や重複があれば新しい ID を付け直して修復する。
        // 過去の不具合で重複したまま保存されている場合があり、放置すると
        // query_id→列の逆引きが別の列に誤配送する。修復したらtrueを返す
        private repair_saved_query_ids(querys: Array<FindKyouQuery>): boolean {
                const seen_query_ids = new Set<string>()
                let repaired = false
                for (let i = 0; i < querys.length; i++) {
                        if (!querys[i].query_id || seen_query_ids.has(querys[i].query_id)) {
                                querys[i].query_id = this.generate_uuid()
                                repaired = true
                        }
                        seen_query_ids.add(querys[i].query_id)
                }
                return repaired
        }

        private mi_find_kyou_querys_localstorage_key = "mi_find_kyou_querys"
        set_saved_mi_find_kyou_querys(querys: Array<FindKyouQuery>, instance_key: string): void {
                window.localStorage.setItem(this.with_instance_key(this.mi_find_kyou_querys_localstorage_key, instance_key), JSON.stringify(querys))
        }
        get_saved_mi_find_kyou_querys(instance_key: string): Array<FindKyouQuery> {
                const query_json_string = window.localStorage.getItem(this.with_instance_key(this.mi_find_kyou_querys_localstorage_key, instance_key))
                if (!query_json_string) {
                        return new Array<FindKyouQuery>()
                }
                const querys_json = JSON.parse(query_json_string) as Array<Record<string, unknown>>
                if (!querys_json) {
                        return new Array<FindKyouQuery>()
                }
                // parse_find_kyou_query が旧形式(use_*入り)の正規化と日付の復元まで担当する。
                // hydrate だと旧キーがインスタンスに追加され、deep_equals のキー数の比較が合わなくなる
                const querys = Array<FindKyouQuery>()
                let migrated_from_legacy = false
                for (let i = 0; i < querys_json.length; i++) {
                        migrated_from_legacy = is_legacy_find_kyou_query_json(querys_json[i]) || migrated_from_legacy
                        querys.push(FindKyouQuery.parse_find_kyou_query(querys_json[i]))
                }
                if (this.repair_saved_query_ids(querys) || migrated_from_legacy) {
                        this.set_saved_mi_find_kyou_querys(querys, instance_key)
                }
                return querys
        }

        /**
         * 列の条件を保存したときのタグ名の一覧（`saved-column-tag-reconcile.ts`）。
         * 列の条件（`rykv_find_kyou_querys` / `mi_find_kyou_querys`）の隣のキーに置き、
         * 復元するときに「保存した後に増えたタグ」と「利用者が外したタグ」を見分ける。
         * FindKyouQuery には入れない（サイドバーの generate_query が同じ条件を返さなくなる）
         */
        set_saved_column_known_tag_names(view: 'rykv' | 'mi', tag_names: Array<string>, instance_key: string): void {
                window.localStorage.setItem(this.with_instance_key(`${view}_find_kyou_querys_known_tag_names`, instance_key), JSON.stringify(tag_names))
        }
        get_saved_column_known_tag_names(view: 'rykv' | 'mi', instance_key: string): SavedColumnKnownTagNames {
                const json_string = window.localStorage.getItem(this.with_instance_key(`${view}_find_kyou_querys_known_tag_names`, instance_key))
                if (!json_string) {
                        return { kind: 'legacy' }
                }
                try {
                        const tag_names: unknown = JSON.parse(json_string)
                        if (Array.isArray(tag_names) && tag_names.every(tag_name => typeof tag_name === 'string')) {
                                return { kind: 'snapshot', tag_names: tag_names as Array<string> }
                        }
                } catch (_e) {
                        // 不正な値は旧データと同じに扱う
                }
                return { kind: 'legacy' }
        }

        private rykv_scroll_indexs_localstorage_key = "rykv_scroll_indexs"
        set_saved_rykv_scroll_indexs(indexs: Array<number>, instance_key: string): void {
                window.localStorage.setItem(this.with_instance_key(this.rykv_scroll_indexs_localstorage_key, instance_key), JSON.stringify(indexs))
        }
        get_saved_rykv_scroll_indexs(instance_key: string): Array<number> {
                const indexs_json_string = window.localStorage.getItem(this.with_instance_key(this.rykv_scroll_indexs_localstorage_key, instance_key))
                if (!indexs_json_string) {
                        return new Array<number>()
                }
                const indexs_json = JSON.parse(indexs_json_string) as Array<number>
                if (!indexs_json) {
                        return new Array<number>()
                }
                const indexs: Array<number> = indexs_json
                return indexs
        }

        private mi_scroll_indexs_localstorage_key = "mi_scroll_indexs"
        set_saved_mi_scroll_indexs(indexs: Array<number>, instance_key: string): void {
                window.localStorage.setItem(this.with_instance_key(this.mi_scroll_indexs_localstorage_key, instance_key), JSON.stringify(indexs))
        }
        get_saved_mi_scroll_indexs(instance_key: string): Array<number> {
                const indexs_json_string = window.localStorage.getItem(this.with_instance_key(this.mi_scroll_indexs_localstorage_key, instance_key))
                if (!indexs_json_string) {
                        return new Array<number>()
                }
                const indexs_json = JSON.parse(indexs_json_string) as Array<number>
                if (!indexs_json) {
                        return new Array<number>()
                }
                const indexs: Array<number> = indexs_json
                return indexs
        }

        private last_added_tag_localstorage_key = "last_added_tag"
        set_saved_last_added_tag(last_added_tag: string): void {
                window.localStorage.setItem(this.last_added_tag_localstorage_key, last_added_tag)
        }
        get_saved_last_added_tag(): string {
                const last_added_tag_string = window.localStorage.getItem(this.last_added_tag_localstorage_key)
                if (!last_added_tag_string) {
                        return ""
                }
                return last_added_tag_string
        }
        private tag_history_localstorage_key = "tag_history"
        private tag_history_max = 10
        push_tag_to_history(tag: string): void {
                const history = this.get_saved_tag_history()
                const filtered = history.filter(t => t !== tag)
                filtered.unshift(tag)
                const trimmed = filtered.slice(0, this.tag_history_max)
                window.localStorage.setItem(this.tag_history_localstorage_key, JSON.stringify(trimmed))
        }
        get_saved_tag_history(): string[] {
                const raw = window.localStorage.getItem(this.tag_history_localstorage_key)
                if (!raw) {
                        const old = this.get_saved_last_added_tag()
                        if (old) return [old]
                        return []
                }
                try { return JSON.parse(raw) as string[] }
                catch { return [] }
        }
        private use_dark_theme_cookie_key = "use_dark_theme"

        get_use_dark_theme(): boolean {
                const cookies = document.cookie.split(';')
                const use_dark_theme_string = cookies.find(
                        (cookie) => cookie.split('=')[0].trim() === this.use_dark_theme_cookie_key.trim()
                )?.replace(this.use_dark_theme_cookie_key + "=", "").trim()
                const use_dark_theme = JSON.parse(use_dark_theme_string ? use_dark_theme_string : "false") as boolean

                if (!use_dark_theme) {
                        this.set_use_dark_theme(false)
                }
                return use_dark_theme
        }

        set_use_dark_theme(use_dark_theme: boolean): void {
                document.cookie = this.use_dark_theme_cookie_key + "=" + use_dark_theme + "; max-age=" + 86400 * 400
        }

        private shared_id_cookie_key = "gkill_shared_id"

        set_shared_id_to_cookie(shared_id: string): void {
                document.cookie = this.shared_id_cookie_key + "=" + shared_id + "; path=/; max-age=" + 86400 * 400
        }

        get_shared_id_from_cookie(): string {
                const cookies = document.cookie.split(';')
                const shared_id_string = cookies.find(
                        (cookie) => cookie.split('=')[0].trim() === this.shared_id_cookie_key.trim()
                )?.split('=')[1]?.trim()
                const shared_id = shared_id_string ? shared_id_string : ""

                if (!shared_id || shared_id === "") {
                        this.set_shared_id_to_cookie("")
                }
                return shared_id
        }


        private default_page_cookie_key = "gkill_default_page"

        set_default_page_to_cookie(default_page: string): void {
                document.cookie = this.default_page_cookie_key + "=" + default_page + "; path=/; max-age=" + 86400 * 400
        }

        /** 起動時の画面の Cookie があるか。設定を一度も取得していないブラウザには無い */
        has_default_page_cookie(): boolean {
                return document.cookie.split(';').some(
                        (cookie) => cookie.split('=')[0].trim() === this.default_page_cookie_key && cookie.split('=').slice(1).join('=').trim() !== ""
                )
        }

        get_default_page_from_cookie(): string {
                const cookies = document.cookie.split(';')
                const default_page_string = cookies.find(
                        (cookie) => cookie.split('=')[0].trim() === this.default_page_cookie_key.trim()
                )?.replace(this.default_page_cookie_key + "=", "").trim()
                const default_page = default_page_string ? default_page_string : "rykv"

                if (!default_page || default_page === "") {
                        this.set_default_page_to_cookie("rykv")
                }
                return default_page
        }

        private locale_name_cookie_key = "gkill_locale_name"

        set_locale_name_to_cookie(locale_name: string): void {
                document.cookie = this.locale_name_cookie_key + "=" + locale_name + "; path=/; max-age=" + 86400 * 400
        }

        /** 設定画面で選んだ言語。選んでいなければ空文字（ここでは Cookie を書かない。choose_ui_locale を参照） */
        get_locale_name_from_cookie(): string {
                const cookies = document.cookie.split(';')
                const locale_name_string = cookies.find(
                        (cookie) => cookie.split('=')[0].trim() === this.locale_name_cookie_key.trim()
                )?.replace(this.locale_name_cookie_key + "=", "").trim()
                return locale_name_string ? locale_name_string : ""
        }

        async apply_locale(): Promise<void> {
                const browser_languages = window.navigator.languages && window.navigator.languages.length !== 0
                        ? window.navigator.languages
                        : [window.navigator.language]
                await set_locale(choose_ui_locale(this.get_locale_name_from_cookie(), browser_languages))
        }

        private last_cache_update_time_cookie_key = "last_cache_update_time"
        get_last_cache_update_time(): Date | null {
                const cookies = document.cookie.split(';')
                const last_cache_update_time_string = cookies.find(
                        (cookie) => cookie.split('=')[0].trim() === this.last_cache_update_time_cookie_key.trim()
                )?.replace(this.last_cache_update_time_cookie_key + "=", "").trim()
                const last_cache_update_time = (last_cache_update_time_string && last_cache_update_time_string !== "") ? new Date(Number.parseInt(last_cache_update_time_string)) : null
                return last_cache_update_time
        }

        set_last_cache_update_time(time: Date | null): void {
                if (time) {
                        document.cookie = this.last_cache_update_time_cookie_key + "=" + time.getTime() + "; path=/; max-age=" + 86400 * 400
                } else {
                        document.cookie = this.last_cache_update_time_cookie_key + "=; path=/; max-age=0"
                }
        }

        /**
         * 前回の検索以降に更新されたKyouのキャッシュを捨てる。**検索のたびに呼ばれる。**
         *
         * 以前はここで3つの無駄を払っていた:
         *  1. `(await cache.keys()).length === 0` ―― 空判定のためだけに、Kyouキャッシュの
         *     全エントリぶんの Request のオブジェクトを作っていた。エントリは「Kyou × データ種別」で増えるので、
         *     使い込んだ環境ほど高くつく(コード自身が「でかすぎると例外が出る」と認めていた)。
         *  2. `get_application_config()` を not_load_all 無しで呼んでいたので内部の load_all() が走り、
         *     get_all_rep_names / get_all_tag_names / get_mi_board_list まで取得していた。
         *     cache_clear_count_limit を1つ読むためだけに、検索の前に毎回4回の通信。
         *  3. 更新IDごとの削除を逐次 await していた(1IDにつき caches.open + 16 delete)。
         *
         * 基準時刻の進め方の決まりは変えていない: **更新IDを取得できなかったときは進めない**。
         * 進めてしまうとその時間帯の更新は二度と通知されず、古い応答が残り続ける。
         */
        async delete_updated_gkill_caches(): Promise<void> {
                // ウォーターマークは「応答受信時刻」ではなく「リクエスト発行時刻」で進める。
                // 受信時刻にすると、サーバがクエリを実行した後～応答受信までの間に
                // 他デバイスで確定した更新が今回の updated_ids に入らず、次回は受信時刻より
                // 古くなって二度と通知されない（古い応答がSWキャッシュにずっと残る）。
                // 期間が重なるぶんは「消したIDをもう一度消す」だけなので問題は無い。
                const watermark_candidate = new Date(Date.now())
                const last_cache_update_time = this.get_last_cache_update_time()
                if (!last_cache_update_time) {
                        // 初回。消すべき「前回以降の更新」がそもそも無いので、通信せずに基準時刻だけ置く
                        this.set_last_cache_update_time(watermark_candidate)
                        return
                }

                const req = new GetUpdatedDatasByTimeRequest()
                req.last_updated_time = last_cache_update_time
                const res = await this.get_updated_datas_by_time(req)
                // 更新IDを取得できなかったときはウォーターマークを進めない。
                // 進めてしまうとこの時間帯の更新は二度と通知されず、
                // 消し損ねた古い応答がキャッシュに残り続ける
                if (res.errors && res.errors.length !== 0) {
                        return
                }
                if (!res.updated_ids) {
                        return
                }

                if (res.updated_ids.length !== 0) {
                        // 他の端末・MCP・CLI・メモ帳で増えたタグは add_tag の経路を通らないので、
                        // 何かが更新されていたらタグ名一覧のキャッシュも捨てる。
                        // 捨てないとタグツリーが古いまま残り、デフォルトの検索条件から新しいタグが抜ける
                        await delete_gkill_all_tag_names_cache()
                        // 上限の判定に要るのは cache_clear_count_limit だけ。
                        // 各ページが読み込み後に set_saved_application_config しているのでそれを使い、
                        // 無いときだけ取りに行く(not_load_all を渡して付随する3回の通信を省く)。
                        const application_config = this.get_saved_application_config()
                                ?? (await this.get_application_config(new GetApplicationConfigRequest(), true)).application_config
                        if (res.updated_ids.length > application_config.cache_clear_count_limit) {
                                await delete_gkill_kyou_cache(null)
                        } else {
                                await delete_gkill_kyou_caches(res.updated_ids)
                        }
                }
                this.set_last_cache_update_time(watermark_candidate)
        }

        async clear_browser_datas(): Promise<void> {
                // 「明示的にログアウトした」フラグだけは残す（explicit-logout-mark.ts。消すと自動ログインでログアウトできなくなる）
                const explicit_logout_mark = localStorage.getItem(EXPLICIT_LOGOUT_MARK_KEY)
                localStorage.clear()
                if (explicit_logout_mark !== null) {
                        localStorage.setItem(EXPLICIT_LOGOUT_MARK_KEY, explicit_logout_mark)
                }
                const cookies = document.cookie.split(';')
                for (let i = 0; i < cookies.length; i++) {
                        const cookie = cookies[i]
                        const pos = cookie.indexOf('=')
                        const name = pos > -1 ? cookie.substr(0, pos) : cookie
                        document.cookie = name + '=;max-age=0'
                }
                try {
                        await delete_gkill_config_cache()
                        await delete_gkill_kyou_cache(null)
                } catch (_e) {
                        // Cache API が利用できない環境ではスキップ
                }
        }
}

export class GkillAPIForSharedKyou extends GkillAPI {
        private static gkill_api_for_shared_kyou: GkillAPIForSharedKyou = new GkillAPIForSharedKyou()
        static get_instance_for_share_kyou(): GkillAPIForSharedKyou {
                return GkillAPIForSharedKyou.gkill_api_for_shared_kyou
        }

        // ここのデータから取得する
        public kyous: Array<Kyou> = []
        public kmemos: Array<Kmemo> = []
        public kcs: Array<KC> = []
        public mis: Array<Mi> = []
        public nlogs: Array<Nlog> = []
        public lantanas: Array<Lantana> = []
        public timeiss: Array<TimeIs> = []
        public urlogs: Array<URLog> = []
        public idf_kyous: Array<IDFKyou> = []
        public rekyous: Array<ReKyou> = []
        public mirekyous: Array<MiReKyou> = []
        public git_commit_logs: Array<GitCommitLog> = []
        public gps_logs: Array<GPSLog> = []
        /** 渡された点が、続けて条件に合った時刻の範囲。null なら分からない（線を切らない） */
        public matched_gps_ranges: Array<GPSLogRange> | null = null
        public attached_tags: Array<Tag> = []
        public attached_texts: Array<Text> = []
        public attached_timeiss: Array<TimeIs> = []
        public attached_timeis_kyous: Array<Kyou> = []

        protected constructor() {
                super()
        }

        async login(_req: LoginRequest): Promise<LoginResponse> {
                throw new Error("not implements")
        }

        async local_auto_login(_req: LocalAutoLoginRequest): Promise<LocalAutoLoginResponse> {
                throw new Error("not implements")
        }

        async logout(_req: LogoutRequest): Promise<LogoutResponse> {
                throw new Error("not implements")
        }

        async reset_password(_req: ResetPasswordRequest): Promise<ResetPasswordResponse> {
                throw new Error("not implements")
        }

        async set_new_password(_req: SetNewPasswordRequest): Promise<SetNewPasswordResponse> {
                throw new Error("not implements")
        }

        async add_tag(_req: AddTagRequest): Promise<AddTagResponse> {
                throw new Error("not implements")
        }

        async add_text(_req: AddTextRequest): Promise<AddTextResponse> {
                throw new Error("not implements")
        }

        async add_notification(_req: AddNotificationRequest): Promise<AddNotificationResponse> {
                throw new Error("not implements")
        }

        async add_kmemo(_req: AddKmemoRequest): Promise<AddKmemoResponse> {
                throw new Error("not implements")
        }

        async add_kc(_req: AddKCRequest): Promise<AddKCResponse> {
                throw new Error("not implements")
        }

        async add_urlog(_req: AddURLogRequest): Promise<AddURLogResponse> {
                throw new Error("not implements")
        }

        async add_nlog(_req: AddNlogRequest): Promise<AddNlogResponse> {
                throw new Error("not implements")
        }

        async add_timeis(_req: AddTimeisRequest): Promise<AddTimeisResponse> {
                throw new Error("not implements")
        }

        async add_mi(_req: AddMiRequest): Promise<AddMiResponse> {
                throw new Error("not implements")
        }

        async add_lantana(_req: AddLantanaRequest): Promise<AddLantanaResponse> {
                throw new Error("not implements")
        }

        async add_rekyou(_req: AddReKyouRequest): Promise<AddReKyouResponse> {
                throw new Error("not implements")
        }

        async add_mirekyou(_req: AddMiReKyouRequest): Promise<AddMiReKyouResponse> {
                throw new Error("not implements")
        }

        async update_tag(_req: UpdateTagRequest): Promise<UpdateTagResponse> {
                throw new Error("not implements")
        }

        async update_text(_req: UpdateTextRequest): Promise<UpdateTextResponse> {
                throw new Error("not implements")
        }

        async update_notification(_req: UpdateNotificationRequest): Promise<UpdateNotificationResponse> {
                throw new Error("not implements")
        }

        async update_kmemo(_req: UpdateKmemoRequest): Promise<UpdateKmemoResponse> {
                throw new Error("not implements")
        }

        async update_kc(_req: UpdateKCRequest): Promise<UpdateKCResponse> {
                throw new Error("not implements")
        }

        async update_urlog(_req: UpdateURLogRequest): Promise<UpdateURLogResponse> {
                throw new Error("not implements")
        }

        async update_nlog(_req: UpdateNlogRequest): Promise<UpdateNlogResponse> {
                throw new Error("not implements")
        }

        async update_timeis(_req: UpdateTimeisRequest): Promise<UpdateTimeisResponse> {
                throw new Error("not implements")
        }

        async update_mi(_req: UpdateMiRequest): Promise<UpdateMiResponse> {
                throw new Error("not implements")
        }

        async update_lantana(_req: UpdateLantanaRequest): Promise<UpdateLantanaResponse> {
                throw new Error("not implements")
        }

        async update_idf_kyou(_req: UpdateIDFKyouRequest): Promise<UpdateIDFKyouResponse> {
                throw new Error("not implements")
        }

        async update_rekyou(_req: UpdateReKyouRequest): Promise<UpdateReKyouResponse> {
                throw new Error("not implements")
        }

        async update_mirekyou(_req: UpdateMiReKyouRequest): Promise<UpdateMiReKyouResponse> {
                throw new Error("not implements")
        }

        async get_kyous(req: GetKyousRequest): Promise<GetKyousResponse> {
                const res = new GetKyousResponse()
                // playing_time 非null = playing検索（null=未使用は全件返す）
                if (!req.query.playing_time) {
                        res.kyous = this.kyous
                        return res
                }
                const kyous = new Map<string, Kyou>()
                for (let i = 0; i < this.attached_timeis_kyous.length; i++) {
                        const timeis_kyou = this.attached_timeis_kyous[i]
                        const timeis_req = new GetTimeisRequest()
                        timeis_req.id = timeis_kyou.id
                        const timeis_res = await this.get_timeis(timeis_req)
                        const timeis_histories = timeis_res.timeis_histories
                        if (!timeis_histories || timeis_histories.length === 0) {
                                continue
                        }
                        const timeis = timeis_histories[0]
                        if (timeis.start_time.getTime() < req.query.playing_time.getTime() && (!timeis.end_time || timeis.end_time.getTime() > req.query.playing_time.getTime())) {
                                kyous.set(timeis_kyou.id, timeis_kyou)
                        }
                }
                kyous.forEach(kyou => res.kyous.push(kyou))
                return res
        }

        async get_kyou(req: GetKyouRequest): Promise<GetKyouResponse> {
                const res = new GetKyouResponse()
                for (let i = 0; i < this.kyous.length; i++) {
                        const kyou = this.kyous[i]
                        if (req.id == kyou.id) {
                                res.kyou_histories.push(kyou)
                        }
                }
                return res
        }

        /**
         * 通信しない派生は `/api/get_kyous_mcp` を呼べない（出力用の API は gkill_fetch が例外を投げる）。
         * 手元に埋め込まれた型付きデータを1件ずつ読んで DTO に変換する。読むのは複製で、
         * 一覧の行（呼び出し元の Kyou）の is_typed_data_loaded を書き換えない
         */
        async get_typed_kyou_dtos(kyous: Array<Kyou>, abort_controller: AbortController): Promise<{ dtos: Array<KyouMCPDTO>, errors: Array<GkillError> }> {
                const dtos = new Array<KyouMCPDTO>()
                const errors = new Array<GkillError>()
                for (const kyou of kyous) {
                        if (abort_controller.signal.aborted) {
                                break
                        }
                        const typed = kyou.clone()
                        typed.is_typed_data_loaded = false
                        const typed_errors = await typed.load_typed_datas()
                        if (typed_errors.length !== 0) {
                                errors.push(...typed_errors)
                                continue
                        }
                        dtos.push(kyou_mcp_dto_from_typed_kyou(typed))
                }
                return { dtos, errors }
        }

        async get_kmemo(req: GetKmemoRequest): Promise<GetKmemoResponse> {
                const res = new GetKmemoResponse()
                for (let i = 0; i < this.kmemos.length; i++) {
                        const kmemo = this.kmemos[i]
                        if (req.id == kmemo.id) {
                                res.kmemo_histories.push(kmemo)
                        }
                }
                return res
        }

        async get_kc(req: GetKCRequest): Promise<GetKCResponse> {
                const res = new GetKCResponse()
                for (let i = 0; i < this.kcs.length; i++) {
                        const kc = this.kcs[i]
                        if (req.id == kc.id) {
                                res.kc_histories.push(kc)
                        }
                }
                return res
        }

        async get_urlog(req: GetURLogRequest): Promise<GetURLogResponse> {
                const res = new GetURLogResponse()
                for (let i = 0; i < this.urlogs.length; i++) {
                        const urlog = this.urlogs[i]
                        if (req.id == urlog.id) {
                                res.urlog_histories.push(urlog)
                        }
                }
                return res
        }

        async get_nlog(req: GetNlogRequest): Promise<GetNlogResponse> {
                const res = new GetNlogResponse()
                for (let i = 0; i < this.nlogs.length; i++) {
                        const nlog = this.nlogs[i]
                        if (req.id == nlog.id) {
                                res.nlog_histories.push(nlog)
                        }
                }
                return res
        }

        async get_timeis(req: GetTimeisRequest): Promise<GetTimeisResponse> {
                const res = new GetTimeisResponse()
                const timeiss = new Map<string, TimeIs>()

                const all_timeiss = this.attached_timeiss.concat(this.timeiss)
                for (let i = 0; i < all_timeiss.length; i++) {
                        const timeis = all_timeiss[i]
                        if (req.id == timeis.id) {
                                const exist_timeis = timeiss.get(timeis.id)
                                if (!exist_timeis || exist_timeis.update_time.getTime() < timeis.update_time.getTime()) {
                                        timeiss.set(timeis.id, timeis)
                                }
                        }
                }

                timeiss.forEach(timeis => res.timeis_histories.push(timeis))
                res.timeis_histories.sort((i, j) => i.update_time.getTime() - j.update_time.getTime())
                return res
        }

        async get_mi(req: GetMiRequest): Promise<GetMiResponse> {
                const res = new GetMiResponse()
                for (let i = 0; i < this.mis.length; i++) {
                        const mi = this.mis[i]
                        if (req.id == mi.id) {
                                res.mi_histories.push(mi)
                        }
                }
                return res
        }

        async get_lantana(req: GetLantanaRequest): Promise<GetLantanaResponse> {
                const res = new GetLantanaResponse()
                for (let i = 0; i < this.lantanas.length; i++) {
                        const lantana = this.lantanas[i]
                        if (req.id == lantana.id) {
                                res.lantana_histories.push(lantana)
                        }
                }
                return res
        }

        async get_rekyou(req: GetReKyouRequest): Promise<GetReKyouResponse> {
                const res = new GetReKyouResponse()
                for (let i = 0; i < this.rekyous.length; i++) {
                        const rekyou = this.rekyous[i]
                        if (req.id == rekyou.id) {
                                res.rekyou_histories.push(rekyou)
                        }
                }
                return res
        }

        async get_mirekyou(req: GetMiReKyouRequest): Promise<GetMiReKyouResponse> {
                const res = new GetMiReKyouResponse()
                for (let i = 0; i < this.mirekyous.length; i++) {
                        const mirekyou = this.mirekyous[i]
                        if (req.id == mirekyou.id) {
                                res.mirekyou_histories.push(mirekyou)
                        }
                }
                return res
        }

        async get_git_commit_log(req: GetGitCommitLogRequest): Promise<GetGitCommitLogResponse> {
                const res = new GetGitCommitLogResponse()
                for (let i = 0; i < this.git_commit_logs.length; i++) {
                        const git_commit_log = this.git_commit_logs[i]
                        if (req.id == git_commit_log.id) {
                                res.git_commit_log_histories.push(git_commit_log)
                        }
                }
                return res
        }

        async get_idf_kyou(req: GetIDFKyouRequest): Promise<GetIDFKyouResponse> {
                const res = new GetIDFKyouResponse()
                for (let i = 0; i < this.idf_kyous.length; i++) {
                        const idf_kyou = this.idf_kyous[i]
                        if (req.id == idf_kyou.id) {
                                res.idf_kyou_histories.push(idf_kyou)
                        }
                }
                return res
        }

        async get_mi_board_list(_req: GetMiBoardRequest): Promise<GetMiBoardResponse> {
                throw new Error("not implements")
        }

        async get_all_tag_names(_req: GetAllTagNamesRequest): Promise<GetAllTagNamesResponse> {
                const res = new GetAllTagNamesResponse()
                const tag_names = new Set<string>()
                for (let i = 0; i < this.attached_tags.length; i++) {
                        const tag = this.attached_tags[i]
                        tag_names.add(tag.tag)
                }
                tag_names.forEach((tag_name) => res.tag_names.push(tag_name))
                return res
        }

        async get_all_rep_names(_req: GetAllRepNamesRequest): Promise<GetAllRepNamesResponse> {
                const res = new GetAllRepNamesResponse()
                const rep_names = new Set<string>()
                for (let i = 0; i < this.kyous.length; i++) {
                        const kyou = this.kyous[i]
                        rep_names.add(kyou.rep_name)
                }
                rep_names.forEach((rep_name) => res.rep_names.push(rep_name))
                return res
        }

        async get_tags_by_target_id(req: GetTagsByTargetIDRequest): Promise<GetTagsByTargetIDResponse> {
                const res = new GetTagsByTargetIDResponse()
                for (let i = 0; i < this.attached_tags.length; i++) {
                        const tag = this.attached_tags[i]
                        if (req.target_id == tag.target_id) {
                                res.tags.push(tag)
                        }
                }
                return res
        }

        async get_tag_histories_by_tag_id(req: GetTagHistoryByTagIDRequest): Promise<GetTagHistoryByTagIDResponse> {
                const res = new GetTagHistoryByTagIDResponse()
                for (let i = 0; i < this.attached_tags.length; i++) {
                        const tag = this.attached_tags[i]
                        if (req.id == tag.id) {
                                res.tag_histories.push(tag)
                        }
                }
                return res
        }

        async get_texts_by_target_id(req: GetTextsByTargetIDRequest): Promise<GetTextsByTargetIDResponse> {
                const res = new GetTextsByTargetIDResponse()
                for (let i = 0; i < this.attached_texts.length; i++) {
                        const text = this.attached_texts[i]
                        if (req.target_id == text.target_id) {
                                res.texts.push(text)
                        }
                }
                return res
        }

        async get_text_history_by_text_id(req: GetTextHistoryByTextIDRequest): Promise<GetTextHistoryByTextIDResponse> {
                const res = new GetTextHistoryByTextIDResponse()
                for (let i = 0; i < this.attached_texts.length; i++) {
                        const text = this.attached_texts[i]
                        if (req.id == text.id) {
                                res.text_histories.push(text)
                        }
                }
                return res
        }

        async get_notifications_by_target_id(_req: GetNotificationsByTargetIDRequest): Promise<GetNotificationsByTargetIDResponse> {
                return new GetNotificationsByTargetIDResponse()
        }

        async get_rekyous_by_target_id(req: GetReKyousByTargetIDRequest): Promise<GetReKyousByTargetIDResponse> {
                const res = new GetReKyousByTargetIDResponse()
                for (let i = 0; i < this.rekyous.length; i++) {
                        const rekyou = this.rekyous[i]
                        if (req.target_id == rekyou.target_id) {
                                res.rekyous.push(rekyou)
                        }
                }
                return res
        }

        async get_mirekyous_by_target_id(req: GetMiReKyousByTargetIDRequest): Promise<GetMiReKyousByTargetIDResponse> {
                const res = new GetMiReKyousByTargetIDResponse()
                for (let i = 0; i < this.mirekyous.length; i++) {
                        const mirekyou = this.mirekyous[i]
                        if (req.target_id == mirekyou.target_id) {
                                res.mirekyous.push(mirekyou)
                        }
                }
                return res
        }

        async get_notification_history_by_notification_id(_req: GetNotificationHistoryByNotificationIDRequest): Promise<GetNotificationHistoryByNotificationIDResponse> {
                return new GetNotificationHistoryByNotificationIDResponse()
        }

        async get_application_config(_req: GetApplicationConfigRequest): Promise<GetApplicationConfigResponse> {
                const res = new GetApplicationConfigResponse()
                res.application_config.for_share_kyou = true
                return res
        }

        async get_server_configs(_req: GetServerConfigsRequest): Promise<GetServerConfigsResponse> {
                throw new Error("not implements")
        }

        async upload_files(_req: UploadFilesRequest): Promise<UploadFilesResponse> {
                throw new Error("not implements")
        }

        async upload_gpslog_files(_req: UploadGPSLogFilesRequest): Promise<UploadGPSLogFilesResponse> {
                throw new Error("not implements")
        }

        async update_application_config(_req: UpdateApplicationConfigRequest): Promise<UpdateApplicationConfigResponse> {
                throw new Error("not implements")
        }

        async update_account_status(_req: UpdateAccountStatusRequest): Promise<UpdateAccountStatusResponse> {
                throw new Error("not implements")
        }

        async update_account_passwordless_local_login(_req: UpdateAccountPasswordlessLocalLoginRequest): Promise<UpdateAccountPasswordlessLocalLoginResponse> {
                throw new Error("not implements")
        }

        async update_user_reps(_req: UpdateUserRepsRequest): Promise<UpdateUserRepsResponse> {
                throw new Error("not implements")
        }

        async update_server_config(_req: UpdateServerConfigsRequest): Promise<UpdateServerConfigsResponse> {
                throw new Error("not implements")
        }

        async add_account(_req: AddAccountRequest): Promise<AddAccountResponse> {
                throw new Error("not implements")
        }

        async generate_tls_file(_req: GenerateTLSFileRequest): Promise<GenerateTLSFileResponse> {
                throw new Error("not implements")
        }

        async get_gps_log(req: GetGPSLogRequest): Promise<GetGPSLogResponse> {
                const res = new GetGPSLogResponse()
                for (let i = 0; i < this.gps_logs.length; i++) {
                        const gps_log = this.gps_logs[i]
                        // 手元にある点は、すでに共有・出力された分だけ。max_points は見ずに全部返す
                        if (req.is_all_period || (req.start_date.getTime() <= gps_log.related_time.getTime() && req.end_date.getTime() >= gps_log.related_time.getTime())) {
                                res.gps_logs.push(gps_log)
                        }
                }
                // 手元にある点は、すでに条件で絞られている。線をつなぐ範囲だけを伝える
                res.matched_ranges = this.matched_gps_ranges
                return res
        }

        async get_share_kyou_list_infos(_req: GetShareKyouListInfosRequest): Promise<GetShareKyouListInfosResponse> {
                throw new Error("not implements")
        }

        async add_share_kyou_list_info(_req: AddShareKyouListInfoRequest): Promise<AddShareKyouListInfoResponse> {
                throw new Error("not implements")
        }

        async update_share_kyou_list_info(_req: UpdateShareKyouListInfoRequest): Promise<UpdateShareKyouListInfoResponse> {
                throw new Error("not implements")
        }

        async delete_share_kyou_list_infos(_req: DeleteShareKyouListInfosRequest): Promise<DeleteShareKyouListInfosResponse> {
                throw new Error("not implements")
        }

        async get_shared_kyous(req: GetSharedKyousRequest): Promise<GetSharedKyousResponse> {
                return super.get_shared_kyous(req)
        }

        async get_repositories(_req: GetRepositoriesRequest): Promise<GetRepositoriesResponse> {
                throw new Error("not implements")
        }

        get_session_id(): string {
                return ""
        }

        set_session_id(_session_id: string): void {
                throw new Error("not implements")
        }

        get_google_map_api_key(): string {
                return ""
        }

        set_google_map_api_key(_google_map_api_key: string): void {
                throw new Error("not implements")
        }

        generate_uuid(): string {
                return super.generate_uuid()
        }

        // 認証が通っていなかったらログイン画面に遷移する
        check_auth(_res: GkillAPIResponse): void {
                return
        }

        set_saved_application_config(application_config: ApplicationConfig): void {
                super.set_saved_application_config(application_config)
        }
        get_saved_application_config(): ApplicationConfig | null {
                return null
        }

        set_saved_rykv_find_kyou_querys(_querys: Array<FindKyouQuery>): void {
                return
        }
        get_saved_rykv_find_kyou_querys(): Array<FindKyouQuery> {
                return [new FindKyouQuery()]
        }

        set_saved_mi_find_kyou_querys(_querys: Array<FindKyouQuery>): void {
                return
        }
        get_saved_mi_find_kyou_querys(): Array<FindKyouQuery> {
                return [new FindKyouQuery()]
        }

        // 埋め込んだ列の条件は書き換えない（保存後に増えたタグを足す補正の対象にしない）
        set_saved_column_known_tag_names(_view: 'rykv' | 'mi', _tag_names: Array<string>, _instance_key: string): void {
                return
        }
        get_saved_column_known_tag_names(_view: 'rykv' | 'mi', _instance_key: string): SavedColumnKnownTagNames {
                return { kind: 'frozen' }
        }

        set_saved_rykv_scroll_indexs(_indexs: Array<number>): void {
                return
        }
        get_saved_rykv_scroll_indexs(): Array<number> {
                return []
        }

        set_saved_mi_scroll_indexs(_indexs: Array<number>): void {
                return
        }
        get_saved_mi_scroll_indexs(): Array<number> {
                return []
        }
        set_shared_id_to_cookie(shared_id: string): void {
                super.set_shared_id_to_cookie(shared_id)
        }
        get_shared_id_from_cookie(): string {
                return super.get_shared_id_from_cookie()
        }

        async get_updated_datas_by_time(_: GetUpdatedDatasByTimeRequest): Promise<GetUpdatedDatasByTimeResponse> {
                const response: GetUpdatedDatasByTimeResponse = new GetUpdatedDatasByTimeResponse()
                return response
        }
}


/** 列ごとの検索条件と、その列に埋め込まれた記録。semantic_* は手元で並べ替えるための値 */
export interface ExportedKyouColumn {
        query: FindKyouQuery
        kyous: Array<Kyou>
        semantic_scores: Record<string, number>
        /** この列の条件に続けて合った、位置情報の時刻の範囲。null なら、範囲を持たない古い出力（絞らない） */
        matched_gps_ranges: Array<GPSLogRange> | null
}

/**
 * 「HTML で出力」したファイルの中で使う、通信をしない GkillAPI。
 *
 * 共有ページ用の GkillAPIForSharedKyou を継承し、**違うところだけ**を上書きする。
 * GkillAPI から書き直すと80本以上のメソッドをコピーすることになり、本体の API が増えたときに
 * 片方だけ古くなる。代わりに、上書きした各点をユニットテストで1つずつ確かめている
 * （__tests__/unit/api/exported-kyou-api.test.ts）。
 *
 * 共有用の API から変えたのは次の6点で、**どれも上書きを忘れるとエラーも出ずに正しく動かなくなる**:
 *   1. get_kyous … 共有用の API はクエリを見ずに this.kyous を丸ごと返す。出力は複数列なので、
 *      query_id で列を引かないと**全列が同じ中身になる**（画面は動いているのに内容が違う）
 *   2. get_application_config … 共有用の API は空の設定を返す。集計（Dnote）の定義が
 *      dnote_json_data に入っているので、埋め込んだ設定を返さないと集計が空になる
 *   3. get_notifications_by_target_id / get_notification_history_by_notification_id …
 *      共有用の API は空を返すだけの実装。出力は通知を含められる
 *   4. get_plugin_content_html … 共有用の API は**上書きしていないので親クラスの fetch が呼ばれる**。
 *      つまりそのまま使うと通信する
 *   5. get_google_map_api_key / set_google_map_api_key … 共有用の API は "" 固定と throw。
 *      出力先では閲覧者が自分のキーを入れられる
 *   6. get_kyou … 埋め込みには同じ記録の行が種類ごと（打刻の「開始」「終了」など）に入っている。
 *      そのまま返すと、履歴に同じバージョンが2回並ぶ
 *
 * あわせて get_saved_rykv_find_kyou_querys が埋め込んだ列を返す（列の復元経路）。
 */
export class GkillAPIForExportedKyou extends GkillAPIForSharedKyou {
        /**
         * **モジュールの評価時に new しないこと**（ここで初期値に `new` を書かない）。
         *
         * このクラスのフィールド初期化子は `new ApplicationConfig()` を呼ぶ。
         * application-config.ts はこのファイルを import しており、そちらから先に
         * 評価が始まる経路では ApplicationConfig がまだ未定義で、
         * `ApplicationConfig is not a constructor` になる（共有用の API は設定を持たないので
         * 同じ形でも表に出ない）。初回の取得まで遅らせる
         */
        private static gkill_api_for_exported_kyou: GkillAPIForExportedKyou | null = null
        static get_instance_for_exported_kyou(): GkillAPIForExportedKyou {
                if (!GkillAPIForExportedKyou.gkill_api_for_exported_kyou) {
                        GkillAPIForExportedKyou.gkill_api_for_exported_kyou = new GkillAPIForExportedKyou()
                }
                return GkillAPIForExportedKyou.gkill_api_for_exported_kyou
        }

        /** 列ごとの検索条件と、その列に埋め込まれた記録 */
        public columns: Array<ExportedKyouColumn> = []
        /** 埋め込んだ設定。集計（Dnote）の定義 dnote_json_data もここに入っている */
        public exported_application_config: ApplicationConfig = new ApplicationConfig()
        /** 埋め込んだ通知。共有用の API は空を返すだけなので、ここは自分で持つ */
        public attached_notifications: Array<Notification> = []
        /** `${rep_name}\u0000${kyou_id}` → プラグインが作った本文 HTML */
        public plugin_html: Map<string, string> = new Map()
        /**
         * メディアの URL（build_media_url が組み立てた形。クエリ込み）→ 出力の中で読める形。
         * 単一 HTML なら data: URI、サイドカーなら `foo/<hash>.jpg` のような相対パス。
         */
        public media: Map<string, string> = new Map()
        /**
         * サイズの上限に収まらず中身を入れなかったメディアのキー。
         * **キーごと捨てずにここへ入れる。** 捨てると「埋め込まれていない」と区別がつかず、
         * 出力先では表示できない画像にしか見えない
         */
        public dropped_media: Set<string> = new Set()
        /** IDF の ID → 埋め込んだテキスト / Markdown 本文のバイト列 */
        public idf_text_bytes: Map<string, Uint8Array> = new Map()
        /**
         * 出力先での絞り込みと並べ替え。build_exported_api が設定する。
         *
         * **ここから kyou-local-insert.ts を import しない。** データクラスと
         * req_res がこのファイルと循環 import になっており、単一チャンクへまとめる
         * 出力ビルドでは import を1本足すだけで評価順が変わって
         * `class extends value undefined` になる（ADR-0903）。ここには入れる場所だけを用意する。
         */
        public narrow_column_kyous:
                ((column: ExportedKyouColumn, query: FindKyouQuery) => Array<Kyou>) | null = null
        /** 出力先で、地図の位置情報を列の条件で絞る。narrow_column_kyous と同じく build_exported_api が設定する */
        public narrow_gps_logs:
                ((column: ExportedKyouColumn, query: FindKyouQuery, gps_logs: Array<GPSLog>, ignores_calendar: boolean) => { gps_logs: Array<GPSLog>, matched_ranges: Array<GPSLogRange> }) | null = null

        // 閲覧者が入れた Google Maps の API キー。**このページのメモリにだけ持ち、どこにも保存しない。**
        // 出力 HTML は file:// で開かれ、file:// の localStorage は同じブラウザで開いた
        // 別のローカル HTML とも共有されうる（Cookie は file:// では書けない）。
        // キーを平文で残さないため、ページを閉じたら消える（開くたびに入れ直す）。ADR-0422
        private google_map_api_key_in_memory = ''

        protected constructor() {
                super()
        }

        /** `${rep_name}\u0000${kyou_id}` のキーを作る。プラグイン本文の辞書と対 */
        static plugin_html_key(rep_name: string, kyou_id: string): string {
                return `${rep_name}\u0000${kyou_id}`
        }

        /**
         * 列ごとに埋め込まれた記録を返す。
         *
         * **共有用の API はクエリを見ずに this.kyous を丸ごと返す。** 出力は複数列あるので、
         * そのまま使うと全列が同じ中身になる。列は query_id で引く
         * （列の同一性は query_id。gkill-client-columns スキル）。
         */
        async get_kyous(req: GetKyousRequest): Promise<GetKyousResponse> {
                // playing 検索（playing_time 非 null）は共有用の API の実装が正しいので委譲する
                if (req.query.playing_time) {
                        return super.get_kyous(req)
                }
                const res = new GetKyousResponse()
                const column = this.columns.find(c => c.query.query_id === req.query.query_id)
                if (!column) {
                        // 埋め込まれていない列の問い合わせ。空で返す（サーバへは取りに行かない）
                        return res
                }
                // 絞り込みは「埋め込んだ配列から減らす」だけ。
                // 設定が無ければ埋め込んだまま返す（= 出力した時点の内容）
                res.kyous = this.narrow_column_kyous
                        ? this.narrow_column_kyous(column, req.query)
                        : column.kyous
                res.semantic_scores = column.semantic_scores
                return res
        }

        /**
         * 列の条件に合う位置情報だけを返す。
         * 埋め込んだ位置情報は全部の列の分が混ざっているので、絞らないと、ほかの列の位置が地図に出る。
         */
        async get_gps_log(req: GetGPSLogRequest): Promise<GetGPSLogResponse> {
                const res = await super.get_gps_log(req)
                const find_query = req.find_query
                if (!find_query || !this.narrow_gps_logs) {
                        return res
                }
                const column = this.columns.find(c => c.query.query_id === find_query.query_id)
                if (!column) {
                        // 埋め込まれていない列。一覧（get_kyous）と同じく0件にする
                        res.gps_logs = []
                        res.matched_ranges = []
                        return res
                }
                if (column.matched_gps_ranges !== null) {
                        const narrowed = this.narrow_gps_logs(column, find_query, res.gps_logs, req.ignores_calendar)
                        res.gps_logs = narrowed.gps_logs
                        res.matched_ranges = narrowed.matched_ranges
                }
                return res
        }

        /** サーバの /api/get_kyou と同じく、1つのバージョンにつき1件だけ返す */
        async get_kyou(req: GetKyouRequest): Promise<GetKyouResponse> {
                const res = await super.get_kyou(req)
                const seen_update_times = new Set<number>()
                res.kyou_histories = res.kyou_histories.filter(kyou => {
                        const update_time = kyou.update_time.getTime()
                        if (seen_update_times.has(update_time)) {
                                return false
                        }
                        seen_update_times.add(update_time)
                        return true
                })
                return res
        }

        /**
         * 埋め込んだ設定を返す。
         *
         * google_map_api_key は**埋め込まない**（出力時にサーバが空にする）。閲覧者が
         * 入れたキーは get_google_map_api_key がこのページのメモリから読む。
         * for_export_kyou などの出力用のフラグは build_exported_api が1か所で設定する。
         */
        async get_application_config(_req: GetApplicationConfigRequest): Promise<GetApplicationConfigResponse> {
                const res = new GetApplicationConfigResponse()
                res.application_config = this.exported_application_config
                return res
        }

        async get_notifications_by_target_id(req: GetNotificationsByTargetIDRequest): Promise<GetNotificationsByTargetIDResponse> {
                const res = new GetNotificationsByTargetIDResponse()
                for (let i = 0; i < this.attached_notifications.length; i++) {
                        const notification = this.attached_notifications[i]
                        if (req.target_id === notification.target_id) {
                                res.notifications.push(notification)
                        }
                }
                return res
        }

        async get_notification_history_by_notification_id(req: GetNotificationHistoryByNotificationIDRequest): Promise<GetNotificationHistoryByNotificationIDResponse> {
                const res = new GetNotificationHistoryByNotificationIDResponse()
                for (let i = 0; i < this.attached_notifications.length; i++) {
                        const notification = this.attached_notifications[i]
                        if (req.id === notification.id) {
                                res.notification_histories.push(notification)
                        }
                }
                return res
        }

        /**
         * メディアの URL を、出力の中で読める形へ差し替える。
         *
         * 埋め込みにあればそれを返す。無いときは:
         *   - gkill が配る経路（/files/ ・ /zip_cache/）… **about:blank にする**。
         *     そのまま残すと file:// で無関係なローカルパスを読み、/files/ 経由では
         *     Cookie が付かず 403 になる（どちらも表示できない画像になる）
         *   - それ以外（記録の本文に書かれた外部 URL など）… そのまま残す。
         *     消すと記録の中身を失う。読み込みが起きるのは閲覧者がその記録を開いたときだけ
         */
        resolve_media_url(url: string): string {
                const baked = this.media.get(url)
                if (baked !== undefined) {
                        return baked
                }
                const baked_thumb = this.resolve_baked_thumb(url)
                if (baked_thumb !== undefined) {
                        return baked_thumb
                }
                if (this.is_exported_media_dropped(url)) {
                        return GkillAPIForExportedKyou.dropped_media_placeholder()
                }

                let parsed: URL | null = null
                try {
                        parsed = new URL(url, document.baseURI)
                } catch {
                        parsed = null
                }
                if (!parsed) {
                        return url
                }
                // data: / mailto: / tel: などは本文に書かれた値そのもの。触らない
                if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:' && parsed.protocol !== 'file:') {
                        return url
                }
                // 外部サイトは残す。消すと記録の中身を失うし、読み込みが起きるのは
                // 閲覧者がその記録を開いたときだけ
                if ((parsed.protocol === 'http:' || parsed.protocol === 'https:')
                        && parsed.origin !== window.location.origin) {
                        return url
                }
                // 同じオリジン（= gkill が配っていた経路）か、ローカルファイル参照。
                // markdown-to-html.ts は base_url で解決した**絶対 URL**を渡してくるので、
                // パス + クエリへ正規化してから埋め込みを探し直す
                // （前方一致だけで判定すると、この判定に当たらず通信してしまう）
                const by_path = this.media.get(parsed.pathname + parsed.search)
                if (by_path !== undefined) {
                        return by_path
                }
                const by_path_thumb = this.resolve_baked_thumb(parsed.pathname + parsed.search)
                if (by_path_thumb !== undefined) {
                        return by_path_thumb
                }
                if (this.is_exported_media_dropped(parsed.pathname + parsed.search)) {
                        return GkillAPIForExportedKyou.dropped_media_placeholder()
                }
                // 埋め込まれていない。そのまま残すと通信するか、無関係なローカルパスを読む
                return 'about:blank'
        }

        /**
         * サイズの上限に収まらなかったメディアかを返す。原寸のキーで聞かれてもサムネイルのキーを調べる
         * （詳細ペインとダイアログは原寸のキーで取得するため）。
         */
        is_exported_media_dropped(url: string): boolean {
                if (this.dropped_media.has(url)) {
                        return true
                }
                if (url.includes('?')) {
                        return false
                }
                return this.dropped_media.has(url + '?thumb=400x400')
                        || this.dropped_media.has(url + '?is_video=true&thumb=400x400')
        }

        /**
         * 「含まれていません」の代わりに出す絵。通信しないよう data: URI で作る。
         *
         * 画像と動画のポスターはここへ差し替わる。リンク（添付ファイル）は
         * idf-kyou-view.vue が is_exported_media_dropped を見て文言へ差し替える。
         */
        private static dropped_media_placeholder(): string {
                const text = i18n.global.t('EXPORT_MEDIA_NOT_INCLUDED_TITLE')
                const escaped = text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
                const svg = '<svg xmlns="http://www.w3.org/2000/svg" width="200" height="200" viewBox="0 0 200 200">'
                        + '<rect width="200" height="200" fill="#eceff1"/>'
                        + '<text x="100" y="92" font-size="40" text-anchor="middle" fill="#90a4ae">!</text>'
                        + '<text x="100" y="130" font-size="12" text-anchor="middle" fill="#607d8b">'
                        + escaped + '</text></svg>'
                return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg)
        }

        /**
         * 原寸のキーが埋め込まれていないとき、サムネイルのキーを代わりに使う。
         *
         * 一覧は `is_image_request_to_thumb_size = true` でサムネイルのキーで取得するが、
         * **詳細ペインとダイアログは原寸のキーで取得する**（`rykv-view.vue` / `kyou-dialog.vue` が
         * false を渡している）。サーバは「メディア = サムネイルのみ」で出力したとき原寸を
         * 埋め込まないので（`export_media.go` の `MediaMode != full`）、ここで切り替えないと
         * **一覧には出るのに詳細とダイアログだけ画像が消える**（about:blank になる）。
         *
         * クエリの字面は `use-idf-kyou-view.ts` の `build_media_url` と
         * `export_media.go` の `exportThumbQuery` / `exportVideoThumbQuery` と**同じ形**にすること。
         * ずれても例外は出ず、画像が出ないだけになる。
         */
        private resolve_baked_thumb(path_with_query: string): string | undefined {
                if (path_with_query.includes('?')) {
                        // すでにクエリ付き（= サムネイルのキーそのもの）。代わりに使うものは無い
                        return undefined
                }
                return this.media.get(path_with_query + '?thumb=400x400')
                        ?? this.media.get(path_with_query + '?is_video=true&thumb=400x400')
        }

        /**
         * サイドバーの選択肢に出してよい名前。**チェックされていたものだけ。**
         *
         * 埋め込んだ記録には、チェックしていないタグ・記録保管場所も付いている
         * （タグAで引っかかった記録がタグBも持っている、など）。そのまま選択肢に出すと、
         * **出力に含めていないタグ名・rep 名が渡した相手に見える。**
         *
         * `null`（絞っていない）の列が1つでもあれば絞らない —— その列は全部を出すと
         * 決めた列なので、ここで削ると出力した本人の意図より狭くなる。
         */
        private allowed_names(pick: (query: FindKyouQuery) => Array<string> | null): Set<string> | null {
                const allowed = new Set<string>()
                for (let i = 0; i < this.columns.length; i++) {
                        const names = pick(this.columns[i].query)
                        if (!names) {
                                return null
                        }
                        for (let j = 0; j < names.length; j++) {
                                allowed.add(names[j])
                        }
                }
                return allowed
        }

        /** タグの選択肢。チェックされていたものだけ（上の allowed_names を参照） */
        async get_all_tag_names(req: GetAllTagNamesRequest): Promise<GetAllTagNamesResponse> {
                const res = await super.get_all_tag_names(req)
                const allowed = this.allowed_names((query) => query.tags)
                if (allowed) {
                        res.tag_names = res.tag_names.filter((tag_name) => allowed.has(tag_name))
                }
                return res
        }

        /**
         * 記録保管場所の選択肢。チェックされていたものだけ。
         * 端末・記録種別の木もこの名前から組まれるので、ここで絞れば3つとも揃う。
         */
        async get_all_rep_names(req: GetAllRepNamesRequest): Promise<GetAllRepNamesResponse> {
                const res = await super.get_all_rep_names(req)
                const allowed = this.allowed_names((query) => query.reps)
                if (allowed) {
                        res.rep_names = res.rep_names.filter((rep_name) => allowed.has(rep_name))
                }
                return res
        }

        /** 「タグ無し」の仮想タグを選択肢に出してよいか（チェックされていたか） */
        is_exported_no_tags_allowed(): boolean {
                const allowed = this.allowed_names((query) => query.tags)
                return allowed === null || allowed.has('no tags')
        }

        /** IDF の本文は埋め込みから返す。文字コードの判定は呼び出し側（detect_and_decode_text）が行う（変更なし） */
        get_exported_idf_text_bytes(kyou_id: string): Uint8Array | null {
                return this.idf_text_bytes.get(kyou_id) ?? null
        }

        /**
         * 埋め込んだ GPSLog の端から端。0件のときは null。
         */
        get_exported_gps_log_window(): { start_time: Date, end_time: Date } | null {
                let start: number | null = null
                let end: number | null = null
                for (let i = 0; i < this.gps_logs.length; i++) {
                        const related_time = this.gps_logs[i].related_time
                        if (!related_time) {
                                continue
                        }
                        const at = related_time.getTime()
                        if (start === null || at < start) {
                                start = at
                        }
                        if (end === null || at > end) {
                                end = at
                        }
                }
                if (start === null || end === null) {
                        return null
                }
                return { start_time: new Date(start), end_time: new Date(end) }
        }

        /**
         * プラグインの本文は埋め込んだ辞書から引く。
         *
         * **共有用の API はこれを上書きしていないので親クラスの fetch が呼ばれる。** 出力 HTML は
         * 通信をしないので、埋め込みが無ければ空の HTML を返して終わる。
         */
        async get_plugin_content_html(req: GetPluginContentHTMLRequest): Promise<GetPluginContentHTMLResponse> {
                const res = new GetPluginContentHTMLResponse()
                res.html = this.plugin_html.get(GkillAPIForExportedKyou.plugin_html_key(req.rep_name, req.kyou_id)) ?? ''
                return res
        }

        /**
         * 出力 HTML は通信をしない。写真は出力するときに本文へ埋め込んであるので、
         * ここへ来るのは埋め込まなかったもの（動画・大きな写真）だけ。
         */
        async get_plugin_attachment(_rep_name: string, _kyou_id: string, _key: string): Promise<Blob | null> {
                return null
        }

        /**
         * 閲覧者が入れた Google Maps の API キー。
         *
         * 保存しない（google_map_api_key_in_memory のコメント参照）。
         * 本体の GkillAPI は Cookie に保存するが、出力 HTML では上書きしてメモリだけにする。
         */
        get_google_map_api_key(): string {
                return this.google_map_api_key_in_memory
        }

        set_google_map_api_key(google_map_api_key: string): void {
                this.google_map_api_key_in_memory = google_map_api_key
        }

        /**
         * 出力 HTML は通信をしない。ここへ来たら上書き漏れ。
         *
         * 共有用の API（GkillAPIForSharedKyou）が上書きしていないメソッドは本体の fetch に
         * 行くので、**1つずつ禁止する形にはしない**（本体に API が増えたときに気づかず漏れる）。
         * ここで例外を投げて、呼んだ経路を名前で分かるようにする。
         * 例外が捨てられる経路もあるので、通信ゼロは E2E（全通信を abort して開く）でも確かめる。
         */
        protected async gkill_fetch(input: RequestInfo | URL, _init?: RequestInit): Promise<Response> {
                const target = typeof input === 'string' ? input : String(input)
                throw new Error(`出力した HTML から通信しようとした（上書き漏れ）: ${target}`)
        }

        /**
         * プラグインが提供する rep 名の一覧。
         *
         * 本来は「プラグイン由来の記録に編集メニューを出さない」ための判定に使うが、
         * 出力 HTML は全部が読み取り専用なので区別が要らない。空で返す
         * （上書きしないと init のたびに /api/get_plugin_list を取りに行く）。
         */
        async get_plugin_list(_req: GetPluginListRequest): Promise<GetPluginListResponse> {
                return new GetPluginListResponse()
        }

        /**
         * 埋め込んだ列の検索条件を返す。これが列の復元経路。
         *
         * 共有用の API は `[new FindKyouQuery()]`（1列のデフォルトクエリ）を返すので、
         * そのまま使うと出力した列構成が復元されない。
         */
        get_saved_rykv_find_kyou_querys(): Array<FindKyouQuery> {
                if (this.columns.length === 0) {
                        return super.get_saved_rykv_find_kyou_querys()
                }
                return this.columns.map(column => column.query)
        }

        /**
         * 埋め込んだボードの列の検索条件を返す。mi の列の復元経路。
         *
         * 共有用の API は `[new FindKyouQuery()]`（1列のデフォルトクエリ）を返すので、
         * そのまま使うと出力したボード構成が復元されない。
         */
        get_saved_mi_find_kyou_querys(): Array<FindKyouQuery> {
                if (this.columns.length === 0) {
                        return super.get_saved_mi_find_kyou_querys()
                }
                return this.columns.map(column => column.query)
        }

        /**
         * 埋め込んだ記録からボード名を集めて返す。
         *
         * **共有用の API は throw する**（rykv では使わないので実装が無い）。mi の
         * サイドバーはボードツリーを `append_not_found_mi_boards()` で組むので、
         * ここが throw すると出力した mi のサイドバーが組み上がらない。
         *
         * 並び順は保証しない（本体の `/api/get_mi_board_list` も Go の map を
         * 回しているので順不同）。並べ替えは呼ぶ側が
         * `sort_mi_board_names_by_config_order()` で行う。
         */
        async get_mi_board_list(_req: GetMiBoardRequest): Promise<GetMiBoardResponse> {
                const res = new GetMiBoardResponse()
                const board_names = new Set<string>()
                for (let i = 0; i < this.mis.length; i++) {
                        const board_name = this.mis[i].board_name
                        if (board_name) {
                                board_names.add(board_name)
                        }
                }
                for (let i = 0; i < this.mirekyous.length; i++) {
                        const board_name = this.mirekyous[i].board_name
                        if (board_name) {
                                board_names.add(board_name)
                        }
                }
                board_names.forEach((board_name) => res.boards.push(board_name))
                return res
        }
}
