'use strict'

import { Account } from './account'
import { Repository } from './repository'

export class ServerConfig {

    is_loaded: boolean

    enable_this_device: boolean

    device: string

    is_local_only_access: boolean

    address: string

    enable_tls: boolean

    tls_cert_file: string

    tls_key_file: string

    open_directory_command: string

    open_file_command: string

    /** ブックマーク取得のタイムアウト。Go の time.Duration と同じくナノ秒 */
    urlog_timeout: number

    urlog_useragent: string

    upload_size_limit_month: number

    user_data_directory: string

    repositories: Array<Repository>

    accounts: Array<Account>

    gkill_notification_public_key: string

    gkill_notification_private_key: string

    use_gkill_notification: boolean

    google_map_api_key: string

    lan_hostname: string

    global_hostname: string

    /** 意味検索を使わない */
    disable_semantic: boolean

    /** 起動オプション --disable_semantic で無効になっているか。サーバが返すだけで保存はしない */
    is_semantic_disabled_by_option: boolean

    /** ワード検索の索引をメモリに置くか。false ならディスクに置く。変更はサーバの再起動後に反映される */
    is_fts_cache_in_memory: boolean

    /** ブックマークのアイコンを外部の favicon サービス（ホスト名を送る）から取るか。項目の無い古いサーバの応答では true */
    fetch_urlog_favicon: boolean

    async clone(): Promise<ServerConfig> {
        const server_config = new ServerConfig()
        server_config.is_loaded = this.is_loaded
        server_config.enable_this_device = this.enable_this_device
        server_config.device = this.device
        server_config.is_local_only_access = this.is_local_only_access
        server_config.address = this.address
        server_config.enable_tls = this.enable_tls
        server_config.tls_cert_file = this.tls_cert_file
        server_config.tls_key_file = this.tls_key_file
        server_config.open_directory_command = this.open_directory_command
        server_config.open_file_command = this.open_file_command
        server_config.urlog_timeout = this.urlog_timeout
        server_config.urlog_useragent = this.urlog_useragent
        server_config.upload_size_limit_month = this.upload_size_limit_month
        server_config.user_data_directory = this.user_data_directory
        server_config.repositories = this.repositories
        server_config.accounts = this.accounts
        server_config.gkill_notification_public_key = this.gkill_notification_public_key
        server_config.gkill_notification_private_key = this.gkill_notification_private_key
        server_config.use_gkill_notification = this.use_gkill_notification
        server_config.google_map_api_key = this.google_map_api_key
        server_config.lan_hostname = this.lan_hostname
        server_config.global_hostname = this.global_hostname
        server_config.disable_semantic = this.disable_semantic
        server_config.is_semantic_disabled_by_option = this.is_semantic_disabled_by_option
        server_config.is_fts_cache_in_memory = this.is_fts_cache_in_memory
        server_config.fetch_urlog_favicon = this.fetch_urlog_favicon
        return server_config
    }

    constructor() {
        this.is_loaded = false
        this.enable_this_device = false
        this.device = ""
        this.is_local_only_access = true
        this.address = "127.0.0.1:9999"
        this.enable_tls = false
        this.tls_cert_file = ""
        this.tls_key_file = ""
        this.open_directory_command = ""
        this.open_file_command = ""
        this.urlog_timeout = 60_000_000_000
        this.urlog_useragent = ""
        this.upload_size_limit_month = -1
        this.user_data_directory = ""
        this.gkill_notification_public_key = ""
        this.gkill_notification_private_key = ""
        this.repositories = new Array<Repository>()
        this.accounts = new Array<Account>()
        this.use_gkill_notification = false
        this.google_map_api_key = ""
        this.lan_hostname = ""
        this.global_hostname = ""
        this.disable_semantic = false
        this.is_semantic_disabled_by_option = false
        this.is_fts_cache_in_memory = true
        this.fetch_urlog_favicon = true
    }

}


