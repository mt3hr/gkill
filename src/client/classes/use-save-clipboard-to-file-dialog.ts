'use strict'

import { useFloatingDialog } from '@/classes/use-floating-dialog'
import { nextTick, onBeforeUnmount, onMounted, type Ref, ref } from 'vue'
import type { SaveClipboardToFileDialogProps } from '@/pages/dialogs/save-clipboard-to-file-dialog-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'
import { FileData } from '@/classes/api/file-data'
import { UploadFilesRequest } from '@/classes/api/req_res/upload-files-request'
import { FileUploadConflictBehavior } from '@/classes/api/req_res/file-upload-conflict-behavior'
import { GetRepositoriesRequest } from '@/classes/api/req_res/get-repositories-request'
import type { Repository } from '@/classes/datas/config/repository'
import { close_dialog_via_history, useDialogHistoryStack } from '@/classes/use-dialog-history-stack'
import type { ComponentRef } from '@/classes/component-ref'
import { new_reload_batch, refresh_kyou } from '@/classes/kyou-reload'

const MIME_TO_EXT: Record<string, string> = {
    'image/png': 'png',
    'image/jpeg': 'jpg',
    'image/gif': 'gif',
    'image/webp': 'webp',
    'image/svg+xml': 'svg',
    'image/bmp': 'bmp',
    'application/pdf': 'pdf',
    'text/html': 'html',
    'text/plain': 'txt',
    'text/rtf': 'rtf',
    'text/uri-list': 'url',
}

const TYPE_PRIORITY = [
    'image/png', 'image/jpeg', 'image/gif', 'image/webp',
    'image/svg+xml', 'image/bmp', 'application/pdf',
    'text/html', 'text/plain', 'text/rtf', 'text/uri-list',
]

const CLIPBOARD_LAST_REP_KEY = 'gkill_clipboard_save_last_rep_name'

// OS不正文字を除去してファイル名を安全にする
// Windows禁止文字 (\ / : * ? " < > |) + Androidで問題になる {} を削除
export function sanitize_filename(name: string): string {
     
    return name.replace(/[\\/:*?"<>|{}]/g, '').replace(/[\x00-\x1f\x7f]/g, '').trim() || 'file'
}

function get_ext_from_filename(name: string): string {
    const dot = name.lastIndexOf('.')
    return dot >= 0 ? name.slice(dot + 1).toLowerCase() : 'bin'
}

function mime_from_ext(ext: string): string {
    const map: Record<string, string> = {
        png: 'image/png', jpg: 'image/jpeg', jpeg: 'image/jpeg',
        gif: 'image/gif', webp: 'image/webp', svg: 'image/svg+xml',
        bmp: 'image/bmp', pdf: 'application/pdf',
        htm: 'text/html', html: 'text/html',
        txt: 'text/plain', rtf: 'text/rtf',
    }
    return map[ext] ?? 'application/octet-stream'
}

export function useSaveClipboardToFileDialog(options: {
    props: SaveClipboardToFileDialogProps,
    emits: KyouViewEmits,
}) {
    const { props, emits } = options

    // ── State ──
    const is_show_dialog = ref(false)
    const is_loading = ref(false)
    // 保存している間は次の保存を始めない。続けて押したり Enter を押したりすると、同じ内容が2件保存される
    const is_saving = ref(false)
    const clipboard_blob: Ref<Blob | null> = ref(null)
    const selected_mime_type = ref('')
    const filename = ref('')
    const preview_url = ref('')
    const text_preview = ref('')
    const error_message_key = ref('')
    const target_rep_names: Ref<Array<string>> = ref([])
    const target_rep_name = ref(localStorage.getItem(CLIPBOARD_LAST_REP_KEY) ?? '')
    const conflict_behavior: Ref<FileUploadConflictBehavior> = ref(FileUploadConflictBehavior.rename)
    const show_filename_editor = ref(false)
    const show_already_saved_confirm = ref(false)
    const show_saved_snackbar = ref(false)
    const last_saved_hash = ref('')
    // v-btn はコンポーネントなので $el 経由で実DOMを取る（HTMLElement そのものではない）
    const save_btn = ref<ComponentRef | null>(null)
    const dialog_el = ref<HTMLElement | null>(null)
    const is_last_clicked_dialog = ref(false)

    function set_dialog_el(el: HTMLElement | null): void {
        dialog_el.value = el
    }

    function onMousedown(e: MouseEvent): void {
        const target = e.target as Element | null
        if (!target) return
        const clicked_dialog = target.closest('.gkill-floating-dialog')
        if (!clicked_dialog) return  // ダイアログ外クリックは状態を変えない
        if (dialog_el.value && clicked_dialog === dialog_el.value) {
            is_last_clicked_dialog.value = true
        } else {
            is_last_clicked_dialog.value = false
        }
    }

    // ── Helpers ──
    function is_image_type(): boolean {
        return selected_mime_type.value.startsWith('image/')
    }

    function is_text_type(): boolean {
        return selected_mime_type.value.startsWith('text/')
    }

    function type_display_name(): string {
        const m = selected_mime_type.value
        if (!m) return ''
        return (MIME_TO_EXT[m] ?? m).toUpperCase()
    }

    function file_size_display(): string {
        const b = clipboard_blob.value
        if (!b) return ''
        if (b.size < 1024) return `${b.size} B`
        if (b.size < 1024 * 1024) return `${(b.size / 1024).toFixed(1)} KB`
        return `${(b.size / 1024 / 1024).toFixed(1)} MB`
    }

    // ── Repository loading ──
    async function load_target_rep_names(): Promise<void> {
        const req = new GetRepositoriesRequest()
        const res = await props.gkill_api.get_repositories(req)
        if (res.errors && res.errors.length > 0) {
            emits('received_errors', res.errors)
            return
        }
        const names: string[] = []
        res.repositories?.forEach((rep: Repository) => {
            if (rep.type === 'directory' && rep.is_enable && rep.use_to_write) {
                names.push(rep.rep_name)
            }
        })
        target_rep_names.value = names
        // localStorage の値が有効なら保持、無効なら最初の候補に切り替える
        if (!target_rep_name.value || !names.includes(target_rep_name.value)) {
            target_rep_name.value = names[0] ?? ''
        }
    }

    // ── Clipboard ──
    function select_best_type(items: ClipboardItem[]): { item: ClipboardItem; type: string } | null {
        for (const type of TYPE_PRIORITY) {
            for (const item of items) {
                if (item.types.includes(type)) return { item, type }
            }
        }
        if (items.length > 0 && items[0].types.length > 0) {
            return { item: items[0], type: items[0].types[0] }
        }
        return null
    }

    function generate_filename(mime_type: string, original_name?: string): string {
        if (original_name) return sanitize_filename(original_name)  // OSで使えない文字を除去
        const now = new Date()
        const pad = (n: number) => n.toString().padStart(2, '0')
        const ts = `${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}_${pad(now.getHours())}${pad(now.getMinutes())}${pad(now.getSeconds())}`
        const ext = MIME_TO_EXT[mime_type] ?? 'bin'
        return `clipboard_${ts}.${ext}`
    }

    async function set_clipboard_data(blob: Blob, mime_type: string, original_name?: string): Promise<void> {
        if (preview_url.value) {
            URL.revokeObjectURL(preview_url.value)
            preview_url.value = ''
        }
        text_preview.value = ''
        clipboard_blob.value = blob
        selected_mime_type.value = mime_type
        filename.value = generate_filename(mime_type, original_name)
        show_already_saved_confirm.value = false
        error_message_key.value = ''

        if (mime_type.startsWith('image/')) {
            preview_url.value = URL.createObjectURL(blob)
        } else if (mime_type.startsWith('text/')) {
            const text = await blob.text()
            text_preview.value = text.split('\n').slice(0, 5).join('\n')
        }
    }

    async function load_clipboard(): Promise<void> {
        if (!navigator.clipboard?.read) {
            error_message_key.value = 'CLIPBOARD_NOT_SUPPORTED_MESSAGE'
            return
        }
        is_loading.value = true
        error_message_key.value = ''
        try {
            const items = await navigator.clipboard.read()
            if (items.length === 0) {
                error_message_key.value = 'CLIPBOARD_EMPTY_MESSAGE'
                return
            }
            const best = select_best_type(items)
            if (!best) {
                error_message_key.value = 'CLIPBOARD_EMPTY_MESSAGE'
                return
            }
            const blob = await best.item.getType(best.type)
            await set_clipboard_data(blob, best.type)
        } catch (e: unknown) {
            if (e instanceof Error && e.name === 'NotAllowedError') {
                error_message_key.value = 'CLIPBOARD_PERMISSION_DENIED_MESSAGE'
            } else {
                error_message_key.value = 'CLIPBOARD_PASTE_HERE_MESSAGE'
            }
        } finally {
            is_loading.value = false
        }
    }

    // ── Paste event ──
    async function onPaste(e: ClipboardEvent): Promise<void> {
        if (!is_show_dialog.value) return
        // 最後にクリックされたダイアログがこのダイアログでない場合はスキップ
        if (!is_last_clicked_dialog.value) return
        e.preventDefault()
        e.stopPropagation()

        const dt = e.clipboardData
        if (!dt) return

        // Files from Windows file copy (Ctrl+C on file in Explorer)
        if (dt.files && dt.files.length > 0) {
            const file = dt.files[0]
            const ext = get_ext_from_filename(file.name)
            const mime_type = file.type || mime_from_ext(ext)
            await set_clipboard_data(file, mime_type, file.name)
            await save_or_confirm()
            return
        }

        // DataTransferItems — try file kind first (images from web, etc.)
        if (dt.items && dt.items.length > 0) {
            for (const type of TYPE_PRIORITY) {
                for (let i = 0; i < dt.items.length; i++) {
                    const item = dt.items[i]
                    if (item.kind === 'file' && item.type === type) {
                        const file = item.getAsFile()
                        if (file) {
                            await set_clipboard_data(file, type, file.name || undefined)
                            await save_or_confirm()
                            return
                        }
                    }
                }
            }
            // String kinds
            for (let i = 0; i < dt.items.length; i++) {
                const item = dt.items[i]
                if (item.kind === 'string') {
                    item.getAsString(async (text: string) => {
                        const mime = item.type || 'text/plain'
                        const blob = new Blob([text], { type: mime })
                        await set_clipboard_data(blob, mime)
                        await save_or_confirm()
                    })
                    return
                }
            }
        }
    }

    // ── Hash ──
    async function compute_blob_hash(blob: Blob): Promise<string> {
        const buffer = await blob.arrayBuffer()
        const hash_buffer = await crypto.subtle.digest('SHA-256', buffer)
        return Array.from(new Uint8Array(hash_buffer))
            .map(b => b.toString(16).padStart(2, '0'))
            .join('')
    }

    // ── Save ──
    async function blob_to_base64(blob: Blob): Promise<string> {
        return new Promise((resolve, reject) => {
            const reader = new FileReader()
            reader.readAsDataURL(blob)
            reader.onload = () => resolve(reader.result as string)
            reader.onerror = reject
        })
    }

    async function do_save(): Promise<void> {
        // 保存中に別の内容が貼り付けられることがあるので、保存するものを最初に決めておく
        const saving_blob = clipboard_blob.value
        if (!saving_blob) return
        // リポジトリが未ロード、または選択値が無効なら最初の候補に切り替える
        if (!target_rep_name.value || !target_rep_names.value.includes(target_rep_name.value)) {
            target_rep_name.value = target_rep_names.value[0] ?? ''
        }
        if (!target_rep_name.value) return

        const filedata = new FileData()
        filedata.file_name = filename.value
        filedata.data_base64 = await blob_to_base64(saving_blob)
        filedata.last_modified = new Date()

        localStorage.setItem(CLIPBOARD_LAST_REP_KEY, target_rep_name.value)

        const req = new UploadFilesRequest()
        req.files = [filedata]
        req.target_rep_name = target_rep_name.value
        req.conflict_behavior = conflict_behavior.value

        const res = await props.gkill_api.upload_files(req)
        if (res.errors && res.errors.length > 0) {
            emits('received_errors', res.errors)
            return
        }
        if (res.messages && res.messages.length > 0) {
            emits('received_messages', res.messages)
        }

        last_saved_hash.value = await compute_blob_hash(saving_blob)
        show_already_saved_confirm.value = false
        show_saved_snackbar.value = true

        const uploaded_kyous = res.uploaded_kyous ?? []
        // add_* の応答は hydrate を通っていない、メソッドを持たない JSON に近いものなので、必ず取り直してから渡す。
        // 手順（SWキャッシュ削除→reload→typed再取得→load_all(force)）は refresh_kyou に閉じている
        const reload_batch = new_reload_batch()
        for (const kyou of uploaded_kyous) {
            const refreshed = await refresh_kyou(kyou, undefined, reload_batch)
            emits('registered_kyou', refreshed ?? kyou)
        }
        // Kyouが1件も返らないと、保存したのに一覧へ何も伝わらない
        if (uploaded_kyous.length === 0) {
            emits('requested_reload_list')
        }
    }

    async function run_save(save: () => Promise<void>): Promise<void> {
        if (is_saving.value) return
        is_saving.value = true
        try {
            await save()
        } finally {
            is_saving.value = false
        }
        // 続けて保存できるように、開いたまま保存ボタンへフォーカスを戻す（保存中はボタンが無効でフォーカスできない）
        await nextTick()
        ;(save_btn.value?.$el as HTMLElement | undefined)?.focus()
    }

    async function save_or_confirm(): Promise<void> {
        await run_save(save_or_confirm_body)
    }

    async function save_or_confirm_body(): Promise<void> {
        if (!clipboard_blob.value) return
        if (last_saved_hash.value) {
            const hash = await compute_blob_hash(clipboard_blob.value)
            if (hash === last_saved_hash.value) {
                show_already_saved_confirm.value = true
                return
            }
        }
        await do_save()
    }

    async function force_save(): Promise<void> {
        await run_save(async () => {
            last_saved_hash.value = ''
            show_already_saved_confirm.value = false
            await do_save()
        })
    }

    // ── Dialog control ──
    async function show(): Promise<void> {
        is_show_dialog.value = true
        is_last_clicked_dialog.value = true  // 開いた直後は「最後にクリックされた」扱い
        error_message_key.value = ''
        show_already_saved_confirm.value = false

        await load_target_rep_names()
        await load_clipboard()

        await nextTick()
        ;(save_btn.value?.$el as HTMLElement | undefined)?.focus()
    }

    function hide(): void {
        close_dialog_via_history(is_show_dialog)
        is_last_clicked_dialog.value = false
        if (preview_url.value) {
            URL.revokeObjectURL(preview_url.value)
            preview_url.value = ''
        }
    }

    // ── Enter key → save (dialog-scoped) ──
    function onKeydown(e: KeyboardEvent): void {
        if (!is_show_dialog.value) return
        if (e.key !== 'Enter') return
        if (e.isComposing || e.repeat) return
        // テキスト入力中は発火しない
        const target = e.target as Element | null
        const active = document.activeElement
        const is_input = (el: Element | null) => {
            if (!el) return false
            const tag = (el as HTMLElement).tagName?.toLowerCase()
            return (el as HTMLElement).isContentEditable || tag === 'input' || tag === 'textarea' || tag === 'select'
        }
        if (is_input(target) || is_input(active)) return
        e.preventDefault()
        e.stopPropagation()
        save_or_confirm()
    }

    // ── Lifecycle ──
    onMounted(() => {
        document.addEventListener('paste', onPaste)
        window.addEventListener('keydown', onKeydown, { capture: true })
        document.addEventListener('mousedown', onMousedown, { capture: true })
    })

    onBeforeUnmount(() => {
        document.removeEventListener('paste', onPaste)
        window.removeEventListener('keydown', onKeydown, { capture: true } as EventListenerOptions)
        document.removeEventListener('mousedown', onMousedown, { capture: true } as EventListenerOptions)
        if (preview_url.value) URL.revokeObjectURL(preview_url.value)
    })

    const ui = useFloatingDialog('save-clipboard-to-file-dialog', {
            // ファイル名の入力欄は折りたたみの中にあり、デフォルトのフォーカス先は保存ボタン
            // （use-save-clipboard-to-file-dialog.ts の show / do_save）。共通の自動フォーカスは切る
            autofocus: false,
            centerMode: 'always',
            onEscape: () => hide(),
    })
    useDialogHistoryStack(is_show_dialog)

    return {
        ui,
        is_show_dialog,
        is_loading,
        is_saving,
        clipboard_blob,
        selected_mime_type,
        filename,
        preview_url,
        text_preview,
        error_message_key,
        target_rep_names,
        target_rep_name,
        conflict_behavior,
        show_filename_editor,
        show_already_saved_confirm,
        show_saved_snackbar,
        save_btn,
        dialog_el,
        set_dialog_el,
        is_image_type,
        is_text_type,
        type_display_name,
        file_size_display,
        load_clipboard,
        save_or_confirm,
        force_save,
        show,
        hide,
    }
}
