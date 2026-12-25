/* ui/upload_queue.ts — 公共多文件上传队列（按需懒加载：无 [data-upload-queue] 页面零请求）。
 *
 * 约定：
 *   - 原生 <input type="file"> 保持可用（禁用脚本仍可选择并随表单提交）；
 *   - 每个队列条目使用单调自增 uid 标识，绝不用 file.name 作键：
 *     同一文件重复选择、同名不同文件均独立保留顺序与状态；
 *   - 文件名一律经 textContent 输出，避免 XSS；
 *   - 每次被接受的上传尝试在发起时刻读取当前 data-uq-action 与字段名，
 *     后续 DOM 切换不会篡改在途请求；
 *   - 严格响应校验：复用 WBUI.writeBase.readJSON（同源、redirect:'error'、
 *     拒绝 X-UI-Action、要求 application/json、要求 body.code === HTTP 状态、
 *     要求字符串 message、要求对象 data；带 data-uq-require-id 时要求有效 data.id）；
 *   - 所有入口统一执行客户端提示上限校验（超限 1 字节零请求、不可重试，仅可移除）；
 *     服务端规则保持权威；
 *   - 无真实字节进度时渲染不定进度（<progress> 不设 value），不伪造百分比；
 *   - 取消仅中止浏览器请求（AbortController）并丢弃迟到响应，不承诺回滚服务端；
 *   - 移除/销毁时中止在途请求并回收所有 object URL 与监听。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = global.WBUI as (WBUIRuntime & {
        uploadQueue?: {
            setTransport?: (root: HTMLElement, fn: UploadTransport | null) => void;
            create?: (root: HTMLElement) => void;
        };
    }) | undefined;
    if (!WBUI) { return; }

    type ItemStatus = 'pending' | 'uploading' | 'success' | 'error' | 'cancelled';

    interface UploadTransportResult {
        ok: boolean;
        data?: Record<string, unknown>;
        message?: string;
        retryable?: boolean;
    }

    type UploadTransport = (
        file: File,
        ctx: {
            root: HTMLElement;
            action: string;
            field: string;
            signal: AbortSignal;
            requireId: boolean;
            fields: ReadonlyArray<readonly [string, string]>;
            onProgress?: (loaded: number, total: number) => void;
        }
    ) => Promise<UploadTransportResult>;

    interface QueueItem {
        uid: string;
        fields: Parameters<UploadTransport>[1]['fields'];
        file: File;
        status: ItemStatus;
        retryable: boolean;
        attempt: number;
        error: string;
        controller: AbortController | null;
        objectURL: string | null;
        row: HTMLLIElement;
        statusEl: HTMLSpanElement;
        progressEl: HTMLProgressElement;
        actionsEl: HTMLDivElement;
    }

    var uidSeq = 0;
    const transports = new WeakMap<HTMLElement, UploadTransport>();

    function isRecord(v: unknown): v is Record<string, unknown> {
        return !!v && typeof v === 'object' && !Array.isArray(v);
    }

    function formatSize(bytes: number): string {
        if (!Number.isFinite(bytes) || bytes < 0) { return ''; }
        if (bytes < 1024) { return bytes + ' B'; }
        if (bytes < 1024 * 1024) { return Math.round(bytes / 1024) + ' KB'; }
        return (bytes / 1024 / 1024).toFixed(1) + ' MB';
    }

    function readCSRFToken(): string {
        var meta = document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]');
        if (meta && meta.content) { return meta.content; }
        var hidden = document.querySelector<HTMLInputElement>('input[name="csrf_token"]');
        return hidden && hidden.value ? hidden.value : '';
    }

    function isSameOriginAction(action: string): boolean {
        if (!action) { return false; }
        if (typeof URL !== 'function' || !global.location || !global.location.href) {
            return action.charAt(0) === '/';
        }
        try {
            var resolved = new URL(action, global.location.href);
            return resolved.origin === global.location.origin;
        } catch (_) {
            return false;
        }
    }

    function readStrictJSON(resp: Response): Promise<{ code: number; message: string; data: unknown }> {
        if (WBUI && WBUI.writeBase && typeof WBUI.writeBase.readJSON === 'function') {
            return WBUI.writeBase.readJSON(resp);
        }
        // 与 request.ts readJSON 严格同口径：拒绝重定向、X-UI-Action、非 JSON 与缺字段。
        if (resp.redirected || resp.headers.get('X-UI-Action') !== null ||
            !/^application\/json(?:;|$)/i.test(resp.headers.get('Content-Type') || '')) {
            return Promise.reject(new Error('Invalid response protocol'));
        }
        return resp.json().then(function (body: unknown) {
            if (!isRecord(body) || typeof body.code !== 'number' || body.code !== resp.status || typeof body.message !== 'string') {
                throw new Error('Invalid response body');
            }
            return { code: body.code, message: body.message, data: body.data };
        });
    }

    function defaultTransport(
        file: File,
        ctx: Parameters<UploadTransport>[1]
    ): Promise<UploadTransportResult> {
        if (!ctx.action) {
            return Promise.resolve({ ok: false, message: 'No upload endpoint configured', retryable: false });
        }
        if (!isSameOriginAction(ctx.action)) {
            return Promise.resolve({ ok: false, message: 'Cross-origin upload rejected', retryable: false });
        }
        var fd = new FormData();
        fd.append(ctx.field || 'file', file);
        for (const [name, value] of ctx.fields) {
            if (name !== ctx.field) { fd.append(name, value); }
        }
        var headers: Record<string, string> = {};
        var token = readCSRFToken();
        if (token) { headers['X-CSRF-Token'] = token; }
        return fetch(ctx.action, {
            method: 'POST',
            redirect: 'error',
            credentials: 'same-origin',
            headers: headers,
            body: fd,
            signal: ctx.signal
        }).then(function (resp) {
            return readStrictJSON(resp).then(function (body) {
                if (!resp.ok || (body.code !== 200 && body.code !== 201)) {
                    return { ok: false, message: body.message || ('HTTP ' + resp.status), retryable: true };
                }
                if (!isRecord(body.data)) {
                    return { ok: false, message: 'Missing upload record data', retryable: true };
                }
                if (ctx.requireId) {
                    var id = body.data.id;
                    if (typeof id !== 'number' || !Number.isSafeInteger(id) || id <= 0) {
                        return { ok: false, message: 'Missing valid attachment id', retryable: true };
                    }
                }
                return { ok: true, message: body.message, data: body.data };
            }, function () {
                return { ok: false, message: resp.ok ? 'Invalid JSON receipt' : ('HTTP ' + resp.status), retryable: true };
            });
        }).catch(function (err: unknown) {
            if (err && (err as { name?: string }).name === 'AbortError') {
                throw err;
            }
            return { ok: false, message: err instanceof Error ? err.message : 'Network error', retryable: true };
        });
    }

    function msg(root: HTMLElement, key: string, fallback: string): string {
        return root.getAttribute('data-uq-msg-' + key) || fallback;
    }

    function initQueue(root: HTMLElement): void {
        if (!WBUI) { return; }
        var input = root.querySelector<HTMLInputElement>('[data-uq-input]');
        var drop = root.querySelector<HTMLElement>('[data-uq-drop]');
        var list = root.querySelector<HTMLUListElement>('[data-uq-list]');
        // 初始化校验失败不得占用挂载资格。
        if (!input || !list) { return; }

        WBUI.mount(root, 'UploadQueue', function (signal) {
            root.setAttribute('data-uq-enhanced', '1');
            var items: QueueItem[] = [];
            const serial = root.hasAttribute('data-uq-serial');
            const allowRetry = !root.hasAttribute('data-uq-no-retry');

            // 批量选择后切换分类，不改变等待发送的文件或手动重试的归属。
            function snapshotFields(): [string, string][] {
                const fields: [string, string][] = [];
                root.querySelectorAll<HTMLInputElement | HTMLSelectElement>('[data-uq-field-value][name]').forEach(function (el) {
                    if (!el.name || !el.value || el.matches(':disabled')) { return; }
                    if (el instanceof HTMLInputElement && !['hidden', 'text'].includes(el.type)) { return; }
                    fields.push([el.name, el.value]);
                });
                return fields;
            }

            function pump(): void {
                if (!serial || signal.aborted || items.some(it => it.status === 'uploading')) { return; }
                const next = items.find(it => it.status === 'pending');
                if (next) { startItem(next); }
            }

            function currentMaxBytes(): number {
                var n = Number(root.getAttribute('data-uq-max-bytes') || '0');
                return Number.isFinite(n) && n > 0 ? n : 0;
            }

            function currentAction(): string {
                return (root.getAttribute('data-uq-action') || '').trim();
            }

            function currentField(): string {
                var explicit = (root.getAttribute('data-uq-field') || '').trim();
                if (explicit) { return explicit; }
                return (input!.getAttribute('name') || '').trim() || 'file';
            }

            function currentRequireId(): boolean {
                return root.getAttribute('data-uq-require-id') === '1';
            }

            function validateFile(file: File): string | null {
                var maxBytes = currentMaxBytes();
                if (maxBytes > 0 && file.size > maxBytes) {
                    return msg(root, 'size-limit', '超出服务端提示的上限') + ' (' + formatSize(maxBytes) + ')';
                }
                return null;
            }

            function syncListVisibility(): void {
                list!.hidden = items.length === 0;
            }

            function revokeItemURL(item: QueueItem): void {
                if (item.objectURL && typeof URL !== 'undefined' && typeof URL.revokeObjectURL === 'function') {
                    try { URL.revokeObjectURL(item.objectURL); } catch (_) { /* ignore */ }
                    item.objectURL = null;
                }
            }

            function renderItem(item: QueueItem): void {
                if (signal.aborted) { return; }
                item.row.setAttribute('data-uq-status', item.status);
                var text = msg(root, item.status, item.status);
                if (item.status === 'error' && item.error) {
                    text = text + ': ' + item.error;
                }
                item.statusEl.textContent = text;
                item.progressEl.hidden = item.status !== 'uploading';

                item.actionsEl.replaceChildren();
                if (item.status === 'uploading') {
                    var cancelBtn = document.createElement('button');
                    cancelBtn.type = 'button';
                    cancelBtn.className = 'btn btn-sm btn-ghost';
                    cancelBtn.setAttribute('data-uq-cancel', item.uid);
                    cancelBtn.setAttribute('aria-label', msg(root, 'cancel', '取消') + ' ' + item.file.name);
                    cancelBtn.textContent = msg(root, 'cancel', '取消');
                    cancelBtn.addEventListener('click', function () { cancelItem(item); }, { signal: signal });
                    item.actionsEl.appendChild(cancelBtn);
                } else if (allowRetry && ((item.status === 'error' && item.retryable) || item.status === 'cancelled')) {
                    var retryBtn = document.createElement('button');
                    retryBtn.type = 'button';
                    retryBtn.className = 'btn btn-sm';
                    retryBtn.setAttribute('data-uq-retry', item.uid);
                    retryBtn.setAttribute('aria-label', msg(root, 'retry', '重试') + ' ' + item.file.name);
                    retryBtn.textContent = msg(root, 'retry', '重试');
                    retryBtn.addEventListener('click', function () {
                        if (!items.includes(item) || item.status === 'uploading') { return; }
                        item.status = 'pending';
                        renderItem(item);
                        if (serial) { pump(); } else { startItem(item); }
                    }, { signal: signal });
                    item.actionsEl.appendChild(retryBtn);
                }
                var rmBtn = document.createElement('button');
                rmBtn.type = 'button';
                rmBtn.className = 'btn btn-sm btn-ghost';
                rmBtn.setAttribute('data-uq-remove', item.uid);
                rmBtn.setAttribute('aria-label', msg(root, 'remove', '移除') + ' ' + item.file.name);
                rmBtn.textContent = msg(root, 'remove', '移除');
                rmBtn.addEventListener('click', function () { removeItem(item); }, { signal: signal });
                item.actionsEl.appendChild(rmBtn);
            }

            function cancelItem(item: QueueItem): void {
                if (signal.aborted) { return; }
                item.attempt++;
                if (item.controller) {
                    item.controller.abort();
                    item.controller = null;
                }
                item.status = 'cancelled';
                pump();
                item.error = '';
                item.progressEl.removeAttribute('value');
                renderItem(item);
            }

            function removeItem(item: QueueItem): void {
                if (signal.aborted) { return; }
                if (item.controller) {
                    item.attempt++;
                    item.controller.abort();
                    item.controller = null;
                }
                revokeItemURL(item);
                item.row.remove();
                var idx = items.indexOf(item);
                if (idx >= 0) { items.splice(idx, 1); }
                pump();
                syncListVisibility();
                root.dispatchEvent(new CustomEvent('wb:upload:change', { bubbles: true, detail: { count: items.length } }));
            }

            function startItem(item: QueueItem): void {
                if (signal.aborted) { return; }
                // 所有入口（含程序化重试）统一校验；不可重试错误禁止发出任何请求。
                var limitErr = validateFile(item.file);
                if (limitErr) {
                    item.status = 'error';
                    item.retryable = false;
                    item.error = limitErr;
                    renderItem(item);
                    queueMicrotask(pump);
                    return;
                }
                var reqAction = currentAction();
                var reqField = currentField();
                var reqRequireId = currentRequireId();
                var myAttempt = ++item.attempt;
                if (item.controller) { item.controller.abort(); }
                var ctrl = new AbortController();
                item.controller = ctrl;
                item.status = 'uploading';
                item.retryable = true;
                item.error = '';
                // 默认不定进度（不设 value，避免伪造百分比）。
                item.progressEl.removeAttribute('value');
                renderItem(item);

                var transport = transports.get(root) || defaultTransport;
                Promise.resolve().then(function () {
                    if (signal.aborted || item.attempt !== myAttempt) {
                        throw Object.assign(new Error('Aborted'), { name: 'AbortError' });
                    }
                    return transport(item.file, {
                        root: root,
                        action: reqAction,
                        field: reqField,
                        signal: ctrl.signal,
                        requireId: reqRequireId,
                        fields: item.fields,
                        onProgress: function (loaded: number, total: number) {
                            if (signal.aborted || item.attempt !== myAttempt || item.status !== 'uploading') { return; }
                            if (Number.isFinite(total) && total > 0 && Number.isFinite(loaded) && loaded >= 0) {
                                item.progressEl.max = total;
                                item.progressEl.value = Math.min(loaded, total);
                            }
                        }
                    });
                }).then(function (result) {
                    // 取消/销毁/重试后的迟到响应一律丢弃，不得回写覆盖新实例。
                    if (signal.aborted || item.attempt !== myAttempt) { return; }
                    item.controller = null;
                    if (result && result.ok) {
                        item.status = 'success';
                        item.retryable = false;
                        item.error = '';
                    } else {
                        item.status = 'error';
                        item.retryable = result && result.retryable === false ? false : true;
                        item.error = (result && result.message) || '';
                    }
                    renderItem(item);
                    root.dispatchEvent(new CustomEvent('wb:upload:settled', {
                        bubbles: true,
                        detail: { uid: item.uid, name: item.file.name, status: item.status, data: result?.ok ? result.data : undefined }
                    }));
                }).catch(function (err: unknown) {
                    if (signal.aborted || item.attempt !== myAttempt) { return; }
                    item.controller = null;
                    if (err && (err as { name?: string }).name === 'AbortError') { return; }
                    item.status = 'error';
                    item.retryable = true;
                    item.error = err instanceof Error ? err.message : '';
                    renderItem(item);
                }).finally(pump);
            }

            function enqueue(files: FileList | File[] | null): void {
                if (signal.aborted || !files) { return; }
                const fields = snapshotFields();
                Array.prototype.slice.call(files).forEach(function (file: File) {
                    var uid = 'uq-' + (++uidSeq);
                    var row = document.createElement('li');
                    row.className = 'uq-item';
                    row.setAttribute('data-uq-uid', uid);

                    var previewWrap = document.createElement('span');
                    previewWrap.className = 'uq-thumb';
                    previewWrap.setAttribute('aria-hidden', 'true');
                    var objectURL: string | null = null;
                    if (file.type && /^image\//i.test(file.type) && typeof URL !== 'undefined' && typeof URL.createObjectURL === 'function') {
                        try {
                            objectURL = URL.createObjectURL(file);
                            var img = document.createElement('img');
                            img.src = objectURL;
                            img.alt = '';
                            previewWrap.appendChild(img);
                        } catch (_) { objectURL = null; }
                    }
                    if (!objectURL) {
                        previewWrap.textContent = (file.name.split('.').pop() || 'FILE').slice(0, 4).toUpperCase();
                    }

                    var meta = document.createElement('div');
                    meta.className = 'uq-meta';
                    var nameEl = document.createElement('span');
                    nameEl.className = 'uq-name';
                    nameEl.textContent = file.name;
                    var infoEl = document.createElement('span');
                    infoEl.className = 'uq-size';
                    infoEl.textContent = formatSize(file.size);
                    var statusEl = document.createElement('span');
                    statusEl.className = 'uq-status';
                    statusEl.setAttribute('role', 'status');
                    var progressEl = document.createElement('progress');
                    progressEl.className = 'ui-progress uq-progress';
                    progressEl.setAttribute('aria-label', file.name);
                    progressEl.hidden = true;

                    meta.appendChild(nameEl);
                    meta.appendChild(infoEl);
                    meta.appendChild(statusEl);
                    meta.appendChild(progressEl);

                    var actionsEl = document.createElement('div');
                    actionsEl.className = 'uq-actions';

                    row.appendChild(previewWrap);
                    row.appendChild(meta);
                    row.appendChild(actionsEl);
                    list!.appendChild(row);

                    var item: QueueItem = {
                        uid: uid,
                        fields: fields,
                        file: file,
                        status: 'pending',
                        retryable: true,
                        attempt: 0,
                        error: '',
                        controller: null,
                        objectURL: objectURL,
                        row: row,
                        statusEl: statusEl,
                        progressEl: progressEl,
                        actionsEl: actionsEl
                    };
                    items.push(item);
                    syncListVisibility();

                    var limitErr = validateFile(file);
                    if (limitErr) {
                        item.status = 'error';
                        item.retryable = false;
                        item.error = limitErr;
                        renderItem(item);
                        return;
                    }
                    renderItem(item);
                    if (currentAction() || transports.has(root)) {
                        if (serial) { pump(); } else { startItem(item); }
                    }
                });
                root.dispatchEvent(new CustomEvent('wb:upload:change', { bubbles: true, detail: { count: items.length } }));
            }

            input!.addEventListener('change', function () {
                if (input!.files && input!.files.length) {
                    enqueue(input!.files);
                    input!.value = '';
                }
            }, { signal: signal });

            if (drop) {
                drop.addEventListener('dragover', function (e) {
                    e.preventDefault();
                    drop!.classList.add('is-dragover');
                }, { signal: signal });
                drop.addEventListener('dragleave', function () {
                    drop!.classList.remove('is-dragover');
                }, { signal: signal });
                drop.addEventListener('drop', function (e) {
                    e.preventDefault();
                    drop!.classList.remove('is-dragover');
                    if (e.dataTransfer && e.dataTransfer.files) {
                        enqueue(e.dataTransfer.files);
                    }
                }, { signal: signal });
            }

            signal.addEventListener('abort', function () {
                items.forEach(function (it) {
                    it.attempt++;
                    if (it.controller) { it.controller.abort(); it.controller = null; }
                    revokeItemURL(it);
                });
                items.length = 0;
                list!.replaceChildren();
                list!.hidden = true;
                if (drop) { drop.classList.remove('is-dragover'); }
                root.removeAttribute('data-uq-enhanced');
            }, { once: true });
        });
    }

    WBUI.uploadQueue = {
        setTransport: function (root, fn) {
            if (fn) { transports.set(root, fn); }
            else { transports.delete(root); }
        },
        create: initQueue
    };

    WBUI.register(function (scope) {
        if (scope instanceof Element && scope.matches('[data-upload-queue]')) {
            initQueue(scope as HTMLElement);
        }
        WBUI!.$$('[data-upload-queue]', scope).forEach(function (el) {
            initQueue(el as HTMLElement);
        });
    });
})(window as WBUIGlobalHost);
