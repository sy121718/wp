/* ui/upload_queue.ts — 公共多文件上传队列（按需懒加载：无 [data-upload-queue] 页面零请求）。
 *
 * 约定：
 *   - 原生 <input type="file"> 保持可用（禁用脚本仍可选择并随表单提交）；
 *   - 每个队列条目使用单调自增 uid 标识，绝不用 file.name 作键：
 *     同一文件重复选择、同名不同文件均独立保留顺序与状态；
 *   - 文件名一律经 textContent 输出，避免 XSS；
 *   - 无真实字节进度时渲染不定进度（<progress> 不设 value），不伪造百分比；
 *   - 取消仅中止浏览器请求（AbortController）并丢弃迟到响应，不承诺回滚服务端；
 *   - 移除/销毁时中止在途请求并回收所有 object URL 与监听。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = global.WBUI as (WBUIRuntime & {
        uploadQueue?: {
            setTransport?: (fn: UploadTransport | null) => void;
            create?: (root: HTMLElement) => void;
        };
    }) | undefined;
    if (!WBUI) { return; }

    type ItemStatus = 'pending' | 'uploading' | 'success' | 'error' | 'cancelled';

    interface UploadTransportResult {
        ok: boolean;
        message?: string;
    }

    type UploadTransport = (
        file: File,
        ctx: {
            root: HTMLElement;
            action: string;
            field: string;
            signal: AbortSignal;
            onProgress?: (loaded: number, total: number) => void;
        }
    ) => Promise<UploadTransportResult>;

    interface QueueItem {
        uid: string;
        file: File;
        status: ItemStatus;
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
    var customTransport: UploadTransport | null = null;

    function formatSize(bytes: number): string {
        if (!Number.isFinite(bytes) || bytes < 0) { return ''; }
        if (bytes < 1024) { return bytes + ' B'; }
        if (bytes < 1024 * 1024) { return Math.round(bytes / 1024) + ' KB'; }
        return (bytes / 1024 / 1024).toFixed(1) + ' MB';
    }

    function csrfToken(): string {
        var meta = document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]');
        return meta ? (meta.content || '') : '';
    }

    function defaultTransport(
        file: File,
        ctx: Parameters<UploadTransport>[1]
    ): Promise<UploadTransportResult> {
        if (!ctx.action) {
            return Promise.resolve({ ok: false, message: 'No upload endpoint configured' });
        }
        var fd = new FormData();
        fd.append(ctx.field || 'file', file);
        var headers: Record<string, string> = {};
        var token = csrfToken();
        if (token) { headers['X-CSRF-Token'] = token; }
        return fetch(ctx.action, {
            method: 'POST',
            headers: headers,
            body: fd,
            signal: ctx.signal
        }).then(function (resp) {
            return resp.json().catch(function () { return null; }).then(function (body) {
                var code = body && typeof body.code === 'number' ? body.code : resp.status;
                var msg = body && typeof body.message === 'string' ? body.message : '';
                if (!resp.ok || (code !== 200 && code !== 201)) {
                    return { ok: false, message: msg || ('HTTP ' + resp.status) };
                }
                return { ok: true, message: msg };
            });
        }).catch(function (err: unknown) {
            if (err && (err as { name?: string }).name === 'AbortError') {
                throw err;
            }
            return { ok: false, message: err instanceof Error ? err.message : 'Network error' };
        });
    }

    function msg(root: HTMLElement, key: string, fallback: string): string {
        return root.getAttribute('data-uq-msg-' + key) || fallback;
    }

    function initQueue(root: HTMLElement): void {
        if (!WBUI || !WBUI.markOnce(root, 'UploadQueue')) { return; }
        var input = root.querySelector<HTMLInputElement>('[data-uq-input]');
        var drop = root.querySelector<HTMLElement>('[data-uq-drop]');
        var list = root.querySelector<HTMLUListElement>('[data-uq-list]');
        if (!input || !list) { return; }

        root.setAttribute('data-uq-enhanced', '1');
        var action = root.getAttribute('data-uq-action') || '';
        var field = root.getAttribute('data-uq-field') || 'file';
        var maxBytes = Number(root.getAttribute('data-uq-max-bytes') || '0');
        var items: QueueItem[] = [];
        var lifecycle = new AbortController();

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
                cancelBtn.addEventListener('click', function () { cancelItem(item); });
                item.actionsEl.appendChild(cancelBtn);
            } else if (item.status === 'error' || item.status === 'cancelled') {
                var retryBtn = document.createElement('button');
                retryBtn.type = 'button';
                retryBtn.className = 'btn btn-sm';
                retryBtn.setAttribute('data-uq-retry', item.uid);
                retryBtn.setAttribute('aria-label', msg(root, 'retry', '重试') + ' ' + item.file.name);
                retryBtn.textContent = msg(root, 'retry', '重试');
                retryBtn.addEventListener('click', function () { startItem(item); });
                item.actionsEl.appendChild(retryBtn);
            }
            var rmBtn = document.createElement('button');
            rmBtn.type = 'button';
            rmBtn.className = 'btn btn-sm btn-ghost';
            rmBtn.setAttribute('data-uq-remove', item.uid);
            rmBtn.setAttribute('aria-label', msg(root, 'remove', '移除') + ' ' + item.file.name);
            rmBtn.textContent = msg(root, 'remove', '移除');
            rmBtn.addEventListener('click', function () { removeItem(item); });
            item.actionsEl.appendChild(rmBtn);
        }

        function cancelItem(item: QueueItem): void {
            item.attempt++;
            if (item.controller) {
                item.controller.abort();
                item.controller = null;
            }
            item.status = 'cancelled';
            item.error = '';
            item.progressEl.removeAttribute('value');
            renderItem(item);
        }

        function removeItem(item: QueueItem): void {
            if (item.controller) {
                item.attempt++;
                item.controller.abort();
                item.controller = null;
            }
            revokeItemURL(item);
            item.row.remove();
            var idx = items.indexOf(item);
            if (idx >= 0) { items.splice(idx, 1); }
            syncListVisibility();
            root.dispatchEvent(new CustomEvent('wb:upload:change', { bubbles: true, detail: { count: items.length } }));
        }

        function startItem(item: QueueItem): void {
            if (lifecycle.signal.aborted) { return; }
            var myAttempt = ++item.attempt;
            if (item.controller) { item.controller.abort(); }
            var ctrl = new AbortController();
            item.controller = ctrl;
            item.status = 'uploading';
            item.error = '';
            // 默认不定进度（不设 value，避免伪造百分比）。
            item.progressEl.removeAttribute('value');
            renderItem(item);

            var transport = customTransport || defaultTransport;
            Promise.resolve().then(function () {
                return transport(item.file, {
                    root: root,
                    action: action,
                    field: field,
                    signal: ctrl.signal,
                    onProgress: function (loaded: number, total: number) {
                        if (item.attempt !== myAttempt || item.status !== 'uploading') { return; }
                        if (Number.isFinite(total) && total > 0 && Number.isFinite(loaded) && loaded >= 0) {
                            item.progressEl.max = total;
                            item.progressEl.value = Math.min(loaded, total);
                        }
                    }
                });
            }).then(function (result) {
                // 取消/重试后的迟到响应一律丢弃，不得回写覆盖当前状态。
                if (lifecycle.signal.aborted || item.attempt !== myAttempt) { return; }
                item.controller = null;
                if (result && result.ok) {
                    item.status = 'success';
                    item.error = '';
                } else {
                    item.status = 'error';
                    item.error = (result && result.message) || '';
                }
                renderItem(item);
                root.dispatchEvent(new CustomEvent('wb:upload:settled', {
                    bubbles: true,
                    detail: { uid: item.uid, name: item.file.name, status: item.status }
                }));
            }).catch(function (err: unknown) {
                if (lifecycle.signal.aborted || item.attempt !== myAttempt) { return; }
                item.controller = null;
                if (err && (err as { name?: string }).name === 'AbortError') { return; }
                item.status = 'error';
                item.error = err instanceof Error ? err.message : '';
                renderItem(item);
            });
        }

        function enqueue(files: FileList | File[] | null): void {
            if (!files) { return; }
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
                    file: file,
                    status: 'pending',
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

                // 前端体积提示仍尊重服务端权威：超过提示上限时给出可重试错误而不静默吞掉。
                if (maxBytes > 0 && file.size > maxBytes) {
                    item.status = 'error';
                    item.error = msg(root, 'size-limit', '超出服务端提示的上限') + ' (' + formatSize(maxBytes) + ')';
                    renderItem(item);
                    return;
                }
                renderItem(item);
                if (action || customTransport) {
                    startItem(item);
                }
            });
            root.dispatchEvent(new CustomEvent('wb:upload:change', { bubbles: true, detail: { count: items.length } }));
        }

        input.addEventListener('change', function () {
            if (input!.files && input!.files.length) {
                enqueue(input!.files);
                input!.value = '';
            }
        }, { signal: lifecycle.signal });

        if (drop) {
            drop.addEventListener('dragover', function (e) {
                e.preventDefault();
                drop!.classList.add('is-dragover');
            }, { signal: lifecycle.signal });
            drop.addEventListener('dragleave', function () {
                drop!.classList.remove('is-dragover');
            }, { signal: lifecycle.signal });
            drop.addEventListener('drop', function (e) {
                e.preventDefault();
                drop!.classList.remove('is-dragover');
                if (e.dataTransfer && e.dataTransfer.files) {
                    enqueue(e.dataTransfer.files);
                }
            }, { signal: lifecycle.signal });
        }

        WBUI.mount(root, 'UploadQueueLifecycle', function (owner) {
            owner.addEventListener('abort', function () {
                lifecycle.abort();
                items.forEach(function (it) {
                    it.attempt++;
                    if (it.controller) { it.controller.abort(); it.controller = null; }
                    revokeItemURL(it);
                });
                items.length = 0;
            }, { once: true });
        }, lifecycle.signal);
    }

    WBUI.uploadQueue = {
        setTransport: function (fn) { customTransport = fn; },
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
