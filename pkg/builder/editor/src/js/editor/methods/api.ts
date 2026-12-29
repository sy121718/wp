import { flushGeometryEdits } from '../geometry-inspector.js';
import { cancelGeometry, refreshGeometry, installGeometry } from '../geometry-canvas.js';
// 编辑器写操作：保存与发布只经宿主适配器；工具不认识具体应用的端点或回执形状。
import { getHost, meta } from '../core.js';
import { wbText, wbFormat } from '../i18n.js';
import type { EditorInstance, EditorMethods } from '../instance.ts';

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

/**
 * 从宿主错误里取可定位信息：服务端把节点 id / 字段 / 下标放在 data.details[].args，
 * 公共 message 只给笼统文案。这里把 args 拼成一句具体错误，定位不到才退回原 message。
 */
function errorDetail(error: unknown, doc?: EditorInstance['doc']): string {
    if (!error || typeof error !== 'object') return '';
    var data = (error as EditorRequestError).data;
    if (!data || typeof data !== 'object') return '';
    var details = (data as Record<string, unknown>).details;
    if (!Array.isArray(details)) return '';
    var parts = details.map(function (item: unknown): string {
        if (!item || typeof item !== 'object') return '';
        var args = (item as Record<string, unknown>).args;
        if (!args || typeof args !== 'object') return '';
        var pairs = Object.keys(args).map(function (key) {
            return key + '=' + String((args as Record<string, unknown>)[key]);
        });
        // 服务端错误只带顶级节点下标；用当前文档补出节点 id，便于在结构树定位。
        var index = Number((args as Record<string, unknown>).index);
        if (Number.isInteger(index) && index >= 0 && doc) {
            var node = doc.root[index];
            if (node) pairs.push(wbFormat(wbText('wbSys147', '节点={id}'), { id: node.id }));
        }
        return pairs.join(' ');
    }).filter(Boolean);
    return parts.join('；');
}

/** 编辑器内部发出的 JSON 请求的结果。失败一律抛错，不返回半成品。 */
async function postJSON(url: string, body: unknown): Promise<Record<string, unknown>> {
    const response = await fetch(url, {
        method: 'POST',
        credentials: 'same-origin',
        redirect: 'error',
        headers: getHost().csrfHeaders({ 'Content-Type': 'application/json', Accept: 'application/json' }),
        body: JSON.stringify(body),
    });
    let result: { code?: number; message?: string; data?: unknown } | null;
    try {
        const reader = window.WBUI && window.WBUI['writeBase'] as { readJSON?: (r: Response) => Promise<{ code?: number; message?: string; data?: unknown }> } | undefined;
        result = reader && typeof reader.readJSON === 'function'
            ? await reader.readJSON(response)
            : await response.json();
    } catch {
        throw new Error(wbText('wbBadResp', '服务返回了无法识别的结果，请重试。'));
    }
    if (!response.ok || !result || (result.code ?? 0) >= 400) {
        const error: EditorRequestError = new Error((result && result.message) || wbText('wbSaveFail', '操作失败，请重试。'));
        error.status = response.status;
        error.data = result && result.data;
        throw error;
    }
    return (result.data || {}) as Record<string, unknown>;
}

// 发布/构建统一排入串行队列：与进行中的保存写操作互斥，避免并发写同一草稿。
let publishWriteQueue: Promise<boolean> = Promise.resolve(true);

/** 空闲自动保存等待时间（毫秒）：最后一次编辑后 idle 无操作才提交草稿。 */
export const AUTO_SAVE_IDLE_MS = 5000;

export const apiMethods: EditorMethods<
    'request' | 'persistDraft' | 'saveDraft' | 'afterSave' | 'publishFlow' | 'buildAndPublish' | 'scheduleAutoSave'
> &
    ThisType<EditorInstance> = {
    async request(url, body) {
        return postJSON(url, body);
    },
    /** scheduleAutoSave 空闲自动保存：重置 idle 计时，到期后复用 saveDraft 的排队与一致性判断。 */
    scheduleAutoSave() {
        var self = this as EditorInstance & { _autoSaveTimer?: ReturnType<typeof setTimeout> };
        if (self._autoSaveTimer) clearTimeout(self._autoSaveTimer);
        self._autoSaveTimer = undefined;
        // 实例保存会直接发布，带返回地址的区块保存会离开编辑器。这两类只接受手动保存。
        const target = meta.target?.type || meta.saveBase;
        if (target === 'instance' || (target === 'block' && meta.returnUrl)) return;
        if (this._exitPending || this.saveState !== 'dirty') return;
        self._autoSaveTimer = setTimeout(function () {
            self._autoSaveTimer = undefined;
            // 期间已保存或失败（error 不自动重试）都不触发；正在保存则交给排队流程。
            if (self._exitPending || self.saveState !== 'dirty') return;
            void self.saveDraft();
        }, AUTO_SAVE_IDLE_MS);
    },
    async persistDraft(savedDocument) {
        return getHost().save(this, savedDocument);
    },
    async saveDraft() {
        var self = this as EditorInstance & {
            _saveQueued?: boolean;
            _autoSaveTimer?: ReturnType<typeof setTimeout>;
        };
        // 一次点击必有一次落库：已有请求在飞时只记「待保存」，不返回 false 吞点击。
        // 等候中的最新文档在下一轮提交，所以连续点只会写最后一次编辑。
        if (self._saveRunning) {
            self._saveQueued = true;
            if (!this.notice.startsWith(wbText('wbSys148', '已自动调整继承值：'))) this.setNotice(wbText('wbSaving', '正在保存，已排队，稍后自动提交最新修改。'));
            return self._saveRunning.then(function () {
                if (self._saveQueued) return self.saveDraft();
                return true;
            });
        }
        self._saveQueued = false;
        if (self._autoSaveTimer) { clearTimeout(self._autoSaveTimer); self._autoSaveTimer = undefined; }
        var run = (async function (): Promise<boolean> {
            // 几何日志未收敛时先等其收尾；收尾失败也不吞点击、不阻断保存，
            // 只说明回退原因，继续以当前文档落库。
            if (!await flushGeometryEdits(self)) {
                console.warn('几何日志未收敛，已按当前文档保存');
            }
            cancelGeometry(self);
            if (!self._saveQueued) {
                if (!self.notice.startsWith(wbText('wbSys148', '已自动调整继承值：'))) self.notice = '';
                self.renderUI();
            }
            var savedDocument = JSON.stringify(self.doc);
            self.busy = true;
            self.renderUI();
            try {
                var data = await self.persistDraft(savedDocument);
                self.afterSave(data, savedDocument);
                // 宿主钩子只接收「本次提交的文档快照」：应用用它判断保存期间是否又有输入。
                getHost().afterSave(self, savedDocument);
                return true;
            } catch (error) {
                self._draftFailed = true;
                self.saveState = 'error';
                var detail = (error as EditorRequestError | null)?.status === 422 ? errorDetail(error, self.doc) : '';
                var message = self.feedback?.requestReason(error, error instanceof TypeError
                    ? wbText('wbSaveNet', '网络连接失败，请重试；当前修改仍保留。')
                    : wbText('wbSaveRetry', '请检查网络后重试，当前修改仍保留在画布中。'));
                if (message) self.feedback?.fail('save', detail ? message + '\n' + detail : message);
                return false;
            } finally {
                self.busy = false;
                // 先释放运行标记，排队者随后触发的新一轮才能拿到干净状态。
                self._saveRunning = undefined;
                self.renderUI();
            }
        })();
        // 同步登记，保证同一 tick 内的第二次点击也能看到排队态。
        self._saveRunning = run;
        return run;
    },
    afterSave(data, savedDocument) {
        this._draftFailed = false;
        data = data || {};
        this.draftVersion = Number(data['draftVersion'] || data['version'] || this.draftVersion);
        // 请求发出后的输入尚未持久化，不能被迟到的成功响应标记为已保存。
        var unchanged = savedDocument === JSON.stringify(this.doc);
        this.saveState = unchanged ? 'saved' : 'dirty';
        if (unchanged) {
            this.feedback?.clear('save');
            this.clearBackup();
            if (!this.notice.startsWith(wbText('wbSys148', '已自动调整继承值：'))) {
                this.notice = wbFormat(wbText('wbSavedVer', '已保存 · 版本 {version}'), { version: this.draftVersion });
            }
        } else {
            this.backupDoc();
            if (this.scheduleAutoSave) this.scheduleAutoSave();
        }
        getHost().onSaved(this, data);
        this.renderUI();
    },
    publishFlow(): Promise<boolean> {
        var self = this;
        var run = async function (): Promise<boolean> {
            // 与 saveDraft 一致：几何日志未收敛不再阻断发布，只说明回退原因。
            if (!await flushGeometryEdits(self)) console.warn('几何日志未收敛，已按当前文档发布');
            cancelGeometry(self);
            if (self.busy) return false;
            return getHost().publish(self);
        };
        var next = publishWriteQueue.then(run, run);
        publishWriteQueue = next.catch(function (): boolean { return false; });
        return next;
    },
    buildAndPublish() {
        var self = this;
        if (this.busy) return;
        getHost().confirmPublish(this, function () { return self.publishFlow(); });
    },
};
