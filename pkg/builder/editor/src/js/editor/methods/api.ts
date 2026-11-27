import { flushGeometryEdits } from '../geometry-inspector.js';
import { cancelGeometry, refreshGeometry, installGeometry } from '../geometry-canvas.js';
// 编辑器写操作：保存与发布只经宿主适配器；工具不认识具体应用的端点或回执形状。
import { getHost } from '../core.js';
import type { EditorInstance, EditorMethods } from '../instance.js';

/** 宿主回执：保存后拿到的版本号等事实。字段全部可缺省 —— 不同宿主回的东西不一样。 */
export interface SaveResult {
    version?: number;
    draftVersion?: number;
    renderMode?: string;
    [key: string]: unknown;
}

/** 请求失败时的错误。status 与 data 来自响应，供宿主判断冲突重试。 */
export interface EditorRequestError extends Error {
    status?: number;
    data?: unknown;
}

/** 编辑器内部发出的 JSON 请求的结果。失败一律抛错，不返回半成品。 */
async function postJSON(url: string, body: unknown): Promise<Record<string, unknown>> {
    const response = await fetch(url, {
        method: 'POST',
        credentials: 'same-origin',
        headers: getHost().csrfHeaders({ 'Content-Type': 'application/json' }),
        body: JSON.stringify(body),
    });
    let result: { code?: number; message?: string; data?: unknown } | null;
    try {
        result = await response.json();
    } catch {
        throw new Error('服务返回了无法识别的结果，请重试。');
    }
    if (!response.ok || !result || (result.code ?? 0) >= 400) {
        const error: EditorRequestError = new Error((result && result.message) || '操作失败，请重试。');
        error.status = response.status;
        error.data = result && result.data;
        throw error;
    }
    return (result.data || {}) as Record<string, unknown>;
}

export const apiMethods: EditorMethods<
    'request' | 'persistDraft' | 'saveDraft' | 'afterSave' | 'publishFlow' | 'buildAndPublish'
> &
    ThisType<EditorInstance> = {
    async request(url, body) {
        return postJSON(url, body);
    },
    async persistDraft(savedDocument) {
        return getHost().save(this, savedDocument);
    },
    async saveDraft() {
 if(!await flushGeometryEdits(this))return false;
 cancelGeometry(this);
        if (this.busy) return false;
        var savedDocument = JSON.stringify(this.doc);
        this.busy = true;
        if(!this.notice.startsWith('已自动调整继承值：')) this.notice = '';
        this.renderUI();
        try {
            var data = await this.persistDraft(savedDocument);
            this.afterSave(data, savedDocument);
            // 宿主钩子只接收「本次提交的文档快照」：应用用它判断保存期间是否又有输入。
            getHost().afterSave(this, savedDocument);
            return true;
        } catch (error) {
            this.saveState = 'error';
            this.setNotice((error as Error).message || '网络连接失败，请重试；当前修改仍保留。');
            return false;
        } finally {
            this.busy = false;
            this.renderUI();
        }
    },
    afterSave(data, savedDocument) {
        data = data || {};
        this.draftVersion = Number(data['draftVersion'] || data['version'] || this.draftVersion);
        // 请求发出后的输入尚未持久化，不能被迟到的成功响应标记为已保存。
        var unchanged = savedDocument === JSON.stringify(this.doc);
        this.saveState = unchanged ? 'saved' : 'dirty';
        if (unchanged) this.clearBackup(); else this.backupDoc();
        getHost().onSaved(this, data);
        this.renderUI();
    },
    async publishFlow() {
 if(!await flushGeometryEdits(this))return false;
 cancelGeometry(this);
        if (this.busy) return false;
        return getHost().publish(this);
    },
    buildAndPublish() {
        var self = this;
        if (this.busy) return;
        getHost().confirmPublish(this, function () { self.publishFlow(); });
    },
};
