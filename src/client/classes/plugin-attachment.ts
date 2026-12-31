'use strict'

/**
 * プラグインの本文に付いた写真・動画（添付）を、iframe の中へ渡すための部品。
 *
 * 本文は allow-same-origin の無い sandbox の iframe で表示するので、本文の中の <img src="/…"> には
 * ログインの Cookie が付かず（SameSite=Lax）、サーバに断られる。そこで本文には
 * data-gkill-attachment="キー" とだけ書いてもらい、中身は外側（plugin-html-view.vue）が取って postMessage で渡す。
 * 理由と却下案: documents/adr/0328-plugin-attachments-over-stdio.md
 *
 * iframe → 親: { gkill_attachment_request: { key } }
 * 親 → iframe: { gkill_attachment: { key, blob } } または { gkill_attachment: { key, error_message } }
 */

/** 親から iframe へ渡す添付1つ */
export type PluginAttachmentMessage = {
    key: string
    blob?: Blob
    error_message?: string
}

/**
 * 本文 HTML の末尾に足すスクリプト。
 *
 * - 画像は、見える位置に来たときに頼む。閉じた <details> の中は大きさが無いので、開くまで頼まない
 * - 動画は、再生のボタンを押したときに頼む（大きいので、見えただけでは読まない）
 * - 取れなかったとき・画像として描けなかったときは、名前と文に置き換える
 *
 * Blob の URL は iframe の中で作る。外側で作った URL は、オリジンが違うので iframe から読めない。
 */
export const PLUGIN_IFRAME_ATTACHMENT_LOADER = `<script>(function () {
    var attribute = 'data-gkill-attachment';
    var elements = Array.from(document.querySelectorAll('img[' + attribute + '],video[' + attribute + ']'));
    if (elements.length === 0) return;
    var requested = new Set();
    var buttons = new Map();
    function key_of(element) { return element.getAttribute(attribute); }
    function name_of(element) { return element.getAttribute('alt') || element.title; }
    function remove_button(element) { if (buttons.has(element)) buttons.get(element).remove(); }
    function request(element) {
        requested.add(element);
        window.parent.postMessage({ gkill_attachment_request: { key: key_of(element) } }, '*');
    }
    function show_error(element, message) {
        var notice = document.createElement('div');
        notice.className = 'notice';
        notice.textContent = [name_of(element), message].filter(Boolean).join(': ');
        remove_button(element);
        element.replaceWith(notice);
    }

    window.addEventListener('message', function (e) {
        var attachment = e.source === window.parent && e.data && e.data.gkill_attachment;
        if (!attachment) return;
        elements.forEach(function (element) {
            // 同じ添付を2か所に出していても、頼んでいない動画は勝手に再生しない
            if (key_of(element) !== attachment.key || !requested.delete(element)) return;
            if (!attachment.blob) {
                show_error(element, attachment.error_message);
                return;
            }
            element.addEventListener('error', function () { show_error(element, ''); });
            // 大きな画像は描き終わるまでに間があるので、仮の高さはそれまで残す
            element.addEventListener('load', function () { element.style.minHeight = ''; });
            element.src = URL.createObjectURL(attachment.blob);
            if (element.tagName === 'VIDEO') {
                remove_button(element);
                element.style.display = 'block';
                // 自動再生を断られても、操作ボタンから再生できる
                element.play().catch(function () {});
            }
        });
    });

    var observer = new IntersectionObserver(function (entries) {
        entries.forEach(function (entry) {
            if (!entry.isIntersecting || entry.target.getClientRects().length === 0) return;
            observer.unobserve(entry.target);
            request(entry.target);
        });
    });
    elements.forEach(function (element) {
        if (element.tagName !== 'VIDEO') {
            observer.observe(element);
            return;
        }
        var button = document.createElement('button');
        button.type = 'button';
        button.textContent = '▶ ' + name_of(element);
        button.style.cssText = 'display:block;margin:6px 0;padding:6px 12px;max-width:100%;cursor:pointer;word-break:break-all';
        button.addEventListener('click', function () {
            button.disabled = true;
            button.textContent = '⏳ ' + name_of(element);
            request(element);
        });
        buttons.set(element, button);
        element.style.display = 'none';
        element.before(button);
    });
})();<\/script>`

/** iframe からのメッセージが添付の要求なら、そのキーを返す。違えば null */
export function plugin_attachment_key_of_request(data: unknown): string | null {
    const request = (data as { gkill_attachment_request?: { key?: unknown } } | null)?.gkill_attachment_request
    return typeof request?.key === 'string' && request.key !== '' ? request.key : null
}
