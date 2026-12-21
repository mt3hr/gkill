'use strict'

import { computed, ref, type Ref } from 'vue'
import { i18n } from '@/i18n'
import type { ShareKyousLinkViewEmits } from '@/pages/views/share-kyou-link-view-emits'
import type { ShareKyousLinkViewProps } from '@/pages/views/share-kyou-link-view-props'
import { ShareKyousInfo } from '@/classes/datas/share-kyous-info'
import { UpdateShareKyouListInfoRequest } from '@/classes/api/req_res/update-share-kyou-list-info-request'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import { copy_text } from '@/classes/copy-text'
import { build_server_link_urls } from '@/classes/server-link-urls'
import { useShareIncludeOptions } from '@/classes/share-include-options'

export function useShareKyouLinkView(options: {
    props: ShareKyousLinkViewProps
    emits: ShareKyousLinkViewEmits
}) {
    const { props, emits } = options

    const cloned_share_kyou_info: Ref<ShareKyousInfo> = ref(props.share_kyou_list_info.clone())

    const view_types = ref([
        {
            title: i18n.global.t("RYKV_APP_NAME"),
            value: "rykv"
        },
        {
            title: i18n.global.t("MI_APP_NAME"),
            value: "mi"
        },
    ])

    const share_title: Ref<string> = ref(cloned_share_kyou_info.value.share_title)
    const view_type = ref(cloned_share_kyou_info.value.view_type)
    const include_options = useShareIncludeOptions(cloned_share_kyou_info.value)

    const share_urls = computed(() => build_server_link_urls({
        address: props.application_config.server_port_suffix,
        enable_tls: props.application_config.server_enable_tls,
        lan_hostname: props.application_config.lan_hostname,
        private_ip: props.application_config.private_ip,
        global_hostname: props.application_config.global_hostname,
    }, `/shared_page?share_id=${encodeURIComponent(cloned_share_kyou_info.value.share_id)}`))
    const local_share_url = computed(() => share_urls.value.local)
    const lan_share_url = computed(() => share_urls.value.lan)
    const over_lan_share_url = computed(() => share_urls.value.over_lan)

    async function copy_local_share_kyou_link(): Promise<void> {
        const messages = await copy_text(local_share_url.value, GkillErrorCodes.copied_local_share_kyou_link, 'COPIED_LOCAL_SHARE_KYOU_LINK_MESSAGE')
        if (messages.length !== 0) {
            emits('received_messages', messages)
        }
    }

    async function copy_lan_share_kyou_link(): Promise<void> {
        const messages = await copy_text(lan_share_url.value, GkillErrorCodes.copied_lan_share_kyou_link, 'COPIED_LAN_SHARE_KYOU_LINK_MESSAGE')
        if (messages.length !== 0) {
            emits('received_messages', messages)
        }
    }

    async function copy_over_lan_share_kyou_link(): Promise<void> {
        const messages = await copy_text(over_lan_share_url.value, GkillErrorCodes.copied_over_lan_share_kyou_link, 'COPIED_LAN_SHARE_KYOU_OVER_LINK_MESSAGE')
        if (messages.length !== 0) {
            emits('received_messages', messages)
        }
    }

    async function update(): Promise<void> {
        cloned_share_kyou_info.value.user_id = props.application_config.user_id
        cloned_share_kyou_info.value.device = props.application_config.device
        cloned_share_kyou_info.value.share_title = share_title.value
        cloned_share_kyou_info.value.view_type = view_type.value
        include_options.apply_include_options_to(cloned_share_kyou_info.value)

        const req = new UpdateShareKyouListInfoRequest()
        req.share_kyou_list_info = cloned_share_kyou_info.value
        const res = await props.gkill_api.update_share_kyou_list_info(req)
        if (res.errors && res.errors.length !== 0) {
            emits('received_errors', res.errors)
            return
        }
        if (res.messages && res.messages.length !== 0) {
            emits('received_messages', res.messages)
        }
        emits('updated_share_kyou_list_info', res.share_kyou_list_info)
        emits('requested_close_dialog')
    }

    return {
        cloned_share_kyou_info,
        view_types,
        share_title,
        view_type,
        ...include_options,
        local_share_url,
        lan_share_url,
        over_lan_share_url,
        copy_local_share_kyou_link,
        copy_lan_share_kyou_link,
        copy_over_lan_share_kyou_link,
        update,
    }
}
