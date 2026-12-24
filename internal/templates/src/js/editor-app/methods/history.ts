// editor-app/methods/history.ts — 修订历史面板（应用端点）。通用树渲染在工具内。
import { meta, csrfHeaders, morphHTML, wbBusy } from '../../editor/core.js';
import type { EditorInstance } from '../../../../../../pkg/builder/editor/src/js/editor/instance.ts';

/**
 * 修订历史面板在通用实例上追加的方法。
 *
 * 通用实例只声明了可选的 `loadHistory`（面板切换调用）；列表加载与事件绑定
 * 属于应用宿主能力，只有本模块会互调，因此在本层补齐它们的签名。
 */
interface HistoryEditor extends EditorInstance {
    loadHistory(): void;
    bindHistory(body: HTMLElement): void;
}

/** 恢复接口的 JSON 回执：只读 code / message。 */
type RestoreResp = WPHTTP;

export const historyMethods = {
    // ---- 修订历史面板：草稿快照列表 + 一键恢复 ----
    // 列表由服务端渲染（fragments/history_list）；恢复动作服务端覆盖保存后整页刷新。
    loadHistory() {
        var bodyNode = document.getElementById('wb-history-body');
        if (!bodyNode) return;
        // 收窄后另存 const：Promise 闭包里仍是非空元素。
        const body = bodyNode;
        var self = this;
        if (!body.firstChild) body.innerHTML = '<p class="wb-empty">加载中…</p>'; // 已有内容时保留旧 DOM：容器高度不归零，滚动位置不会被钳回顶部
        var form = new URLSearchParams();
        form.append('pageId', meta.pageId || '');
        var seq = ((self as unknown as { _historyReq?: number })._historyReq = ((self as unknown as { _historyReq?: number })._historyReq || 0) + 1);
        fetch('/workbench/history', {
            method: 'POST',
            credentials: 'same-origin',
            redirect: 'error',
            headers: csrfHeaders({ 'Content-Type': 'application/x-www-form-urlencoded', Accept: 'text/html' }),
            body: form.toString()
        }).then(function (r) {
            var ct = (r.headers && typeof r.headers.get === 'function' ? r.headers.get('content-type') : '') || '';
            if (!r.ok || (ct !== '' && ct.toLowerCase().indexOf('text/html') === -1)) {
                throw new Error('HTTP ' + r.status);
            }
            return r.text();
        }).then(function (html) {
            if (seq !== (self as unknown as { _historyReq?: number })._historyReq) return;
            // morph 替换：修订列表原地更新，滚动位置不跳回顶部（docs/06-C §四）。
            morphHTML(body, html);
            self.bindHistory(body);
        }).catch(function () {
            if (seq !== (self as unknown as { _historyReq?: number })._historyReq) return;
            morphHTML(body, '<p class="wb-empty">加载失败</p>');
        });
    },
    bindHistory(body: HTMLElement) {
        var self = this;
        body.onclick = function (e: Event) {
            var target = e.target;
            var btn = target instanceof Element ? target.closest<HTMLButtonElement>('[data-wb-restore]') : null;
            if (!btn) return;
            // String(null) 与原实现把属性值交给 URLSearchParams 时的运行时转换一致。
            var version = String(btn.getAttribute('data-wb-restore'));
            if (!confirm('恢复到 v' + version + '？当前草稿将覆盖保存为新修订。')) return;
            var form = new URLSearchParams();
            form.append('pageId', meta.pageId || '');
            form.append('version', version);
            var done = wbBusy(btn);
            fetch('/workbench/history/restore', {
                method: 'POST',
                credentials: 'same-origin',
                redirect: 'error',
                headers: csrfHeaders({ 'Content-Type': 'application/x-www-form-urlencoded', Accept: 'application/json' }),
                body: form.toString()
            }).then(function (r): Promise<{ ok: boolean; status: number; body: unknown }> {
                var ct = (r.headers && typeof r.headers.get === 'function' ? r.headers.get('content-type') : '') || '';
                if (ct !== '' && ct.toLowerCase().indexOf('application/json') === -1) {
                    return Promise.resolve({ ok: false, status: r.status, body: null });
                }
                return r.json()
                    .then(function (body: unknown) { return { ok: r.ok, status: r.status, body: body }; })
                    .catch(function () { return { ok: false, status: r.status, body: null }; });
            }).then(function (res) {
                var j = res.body && typeof res.body === 'object' && !Array.isArray(res.body)
                    ? (res.body as Record<string, unknown>)
                    : null;
                var code = j ? j['code'] : undefined;
                if (!res.ok || !j || typeof code !== 'number' || code !== 200) {
                    done();
                    alert((j && typeof j['message'] === 'string' && j['message']) || '恢复失败');
                    return;
                }
                // 恢复即覆盖草稿：整页刷新以重新注入文档与版本号（最可靠）。
                window.location.reload();
            }).catch(function () {
                done();
                alert('恢复失败');
            });
        };
    },


} satisfies Pick<HistoryEditor, 'loadHistory' | 'bindHistory'> & ThisType<HistoryEditor>;
