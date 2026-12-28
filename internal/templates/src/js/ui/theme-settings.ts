// theme-settings.ts — 主题设置页表单回显与结构模板槽位联动（原内联脚本迁移为模块资产）。
(function () {
        // 同一页不重复初始化：本模板若被整块换入，旧实例的节点已随 DOM 消失，
        // 新实例照常跑一遍（标记挂在 form 上，跟着被换掉）；同页再执行则直接退出。
        var rawForm = document.getElementById('theme-settings-form');
        if (rawForm && rawForm.getAttribute('data-theme-settings-ready') === '1') return;
        if (rawForm) rawForm.setAttribute('data-theme-settings-ready', '1');
        var raw = document.getElementById('theme-settings-json');
        if (!raw) return;
        var ts: Record<string, unknown> = {};
        try { ts = JSON.parse(raw.textContent || '{}') || {}; } catch (e) { ts = {}; }
        // 沿点分路径取内嵌 JSON 值：colors.primary → ts.colors.primary
        function lookup(obj: unknown, path: string): string {
            var cur: any = obj;
            var parts = path.split('.');
            for (var i = 0; i < parts.length; i++) {
                if (cur == null) return '';
                cur = cur[parts[i]];
            }
            return (cur == null) ? '' : String(cur);
        }
        var formEl = document.getElementById('theme-settings-form');
        if (!formEl) return;
        var form: HTMLElement = formEl;
        // 四个结构模板槽位：name 对应 headerTemplateId / footerTemplateId / announcementTemplateId / popupTemplateId。
        var templateSlots = ['headerTemplateId', 'footerTemplateId', 'announcementTemplateId', 'popupTemplateId'];
        var fields = form.querySelectorAll<HTMLInputElement | HTMLSelectElement>('input[name*="."], select[name*="."], select[name="headerTemplateId"], select[name="footerTemplateId"], select[name="announcementTemplateId"], select[name="popupTemplateId"]');
        for (var i = 0; i < fields.length; i++) {
            var el: HTMLInputElement | HTMLSelectElement = fields[i];
            var key = el.getAttribute('name');
            if (!key) continue;
            var v = lookup(ts, key);
            if (v !== '') {
                if (el.tagName === 'SELECT') {
                    var opt = (el as HTMLSelectElement).querySelector('option[value="' + v + '"]');
                    if (opt) el.value = v;
                } else {
                    el.value = v;
                }
            }
        }
        if (window.WBUI && window.WBUI.select && typeof window.WBUI.select.sync === 'function') {
            window.WBUI.select.sync(form);
        }
        var projectId = form.getAttribute('data-project-id') || '';
        var FALLBACK_LABEL = '自定义';
        function optionExists(select: HTMLSelectElement, value: string): boolean {
            var opts = select.options || select.querySelectorAll('option');
            for (var i = 0; i < opts.length; i++) {
                if (((opts[i] as HTMLOptionElement).value || '') === value) return !opts[i].hasAttribute('data-unavailable');
            }
            return false;
        }
        function buildWorkbenchURL(id: string, entityType: string): string {
            return '/workbench?template=' + encodeURIComponent(id) +
                '&entityType=' + encodeURIComponent(entityType || '') +
                '&projectId=' + encodeURIComponent(projectId);
        }
        function syncCustomize(select: HTMLSelectElement): void {
            var host = form.querySelector<HTMLElement>('[data-block-customize="' + (select.getAttribute('name') || '') + '"]');
            if (!host) return;
            var entityType = host.getAttribute('data-entity-type') || '';
            var current = host.querySelector<HTMLElement>('[data-block-customize-link], [data-block-customize-empty]');
            var label = (current && current.textContent) || FALLBACK_LABEL;
            var value = select.value || '';
            var id = (value && optionExists(select, value)) ? value : '';
            var cls = current ? current.className : 'btn btn-sm btn-secondary';
            var want = id ? 'a' : 'button';
            var node = current;
            if (!node || node.tagName.toLowerCase() !== want) {
                node = document.createElement(want) as HTMLElement;
                node.className = cls;
                node.textContent = label;
                host.innerHTML = '';
                host.appendChild(node);
            }
            if (id) {
                node.removeAttribute('type');
                node.setAttribute('data-block-customize-link', '');
                node.removeAttribute('data-block-customize-empty');
                node.setAttribute('href', buildWorkbenchURL(id, entityType));
                node.removeAttribute('disabled');
                node.removeAttribute('aria-disabled');
                node.removeAttribute('title');
            } else {
                node.setAttribute('type', 'button');
                node.setAttribute('data-block-customize-empty', '');
                node.removeAttribute('data-block-customize-link');
                node.removeAttribute('href');
                node.setAttribute('disabled', '');
                node.setAttribute('aria-disabled', 'true');
                node.setAttribute('title', host.getAttribute('data-customize-empty-title') || '');
            }
        }
        var slotSelects: HTMLSelectElement[] = [];
        for (var s = 0; s < templateSlots.length; s++) {
            var sel = form.querySelector<HTMLSelectElement>('select[name="' + templateSlots[s] + '"]');
            if (!sel) continue;
            slotSelects.push(sel);
            (function (current: HTMLSelectElement) {
                current.addEventListener('change', function () { syncCustomize(current); });
            })(sel);
        }
        for (var k = 0; k < slotSelects.length; k++) syncCustomize(slotSelects[k]);

        // 实时隔离预览 + 继承/覆盖标识 + 单项复位 + 全表单基线/放弃未保存变更。
        // 所有自定义属性只写入 [data-theme-preview-scope] 节点自身，绝不污染 :root 或后台外壳。
        var previewScope = typeof document.querySelector === 'function' ? document.querySelector<HTMLElement>('[data-theme-preview-scope]') : null;
        var discardBtn = typeof document.querySelector === 'function' ? document.querySelector<HTMLButtonElement>('[data-theme-discard]') : null;
        var tokenSelector = 'input, select';
        var trackedSelector = 'input, select, textarea';

        function isTokenControl(el: Element): el is HTMLInputElement | HTMLSelectElement {
            var tag = el.tagName;
            if (tag !== 'INPUT' && tag !== 'SELECT') return false;
            var name = el.getAttribute('name') || '';
            return name.indexOf('.') >= 0;
        }

        function isTrackedControl(el: Element): el is HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement {
            var tag = el.tagName;
            if (tag !== 'INPUT' && tag !== 'SELECT' && tag !== 'TEXTAREA') return false;
            var name = el.getAttribute('name') || '';
            if (!name || name === 'csrf_token') return false;
            if (tag === 'INPUT' && (el as HTMLInputElement).type === 'hidden') return false;
            return true;
        }

        function snapshotForm(): string {
            var parts: string[] = [];
            var controls = Array.from(form.querySelectorAll<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>(trackedSelector));
            controls.forEach(function (el) {
                if (!isTrackedControl(el)) return;
                var name = el.getAttribute('name') || '';
                if (el.tagName === 'INPUT') {
                    var tp = ((el as HTMLInputElement).type || '').toLowerCase();
                    if (tp === 'checkbox' || tp === 'radio') {
                        parts.push(name + ':' + (el.value || '') + '=' + ((el as HTMLInputElement).checked ? '1' : '0'));
                        return;
                    }
                }
                parts.push(name + '=' + (el.value || ''));
            });
            return parts.join('\n');
        }

        function captureControlStates(): Array<{ name: string; value: string; checked: boolean; kind: string }> {
            var out: Array<{ name: string; value: string; checked: boolean; kind: string }> = [];
            var controls = Array.from(form.querySelectorAll<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>(trackedSelector));
            controls.forEach(function (el) {
                if (!isTrackedControl(el)) return;
                var tp = el.tagName === 'INPUT' ? ((el as HTMLInputElement).type || '').toLowerCase() : el.tagName.toLowerCase();
                out.push({
                    name: el.getAttribute('name') || '',
                    value: el.value || '',
                    checked: el.tagName === 'INPUT' && !!(el as HTMLInputElement).checked,
                    kind: tp
                });
            });
            return out;
        }

        // 若公共守卫先于本脚本初始化，回显完成后同步一次未编辑初始基线。
        if (form.getAttribute('data-dirty') !== '1' && window.WBUI && window.WBUI.dirty && typeof window.WBUI.dirty.clear === 'function' && form instanceof HTMLFormElement) {
            window.WBUI.dirty.clear(form);
        }
        var baselineSnap = snapshotForm();
        var baselineStates = captureControlStates();
        var baselineMbHTML = '';
        var baselineFontHTML = '';
        var mbListInit = form.querySelector<HTMLElement>('[data-mb-custom-list]');
        var fontListInit = form.querySelector<HTMLElement>('[data-font-list]');
        if (mbListInit) baselineMbHTML = mbListInit.innerHTML;
        if (fontListInit) baselineFontHTML = fontListInit.innerHTML;
        var inflightSnap: string | null = null;
        var inflightStates: Array<{ name: string; value: string; checked: boolean; kind: string }> | null = null;
        var inflightMbHTML: string | null = null;
        var inflightFontHTML: string | null = null;
        var inflightStarted = false;
        var candidateSnap: string | null = null;
        var candidateStates: Array<{ name: string; value: string; checked: boolean; kind: string }> | null = null;
        var candidateMbHTML: string | null = null;
        var candidateFontHTML: string | null = null;

        function safePreviewVal(v: string): string {
            var s = v.trim();
            if (!s) return '';
            if (/[;{}<>()\\]|url\s*\(|expression/i.test(s)) return '';
            return s;
        }

        var PREVIEW_MAP: Record<string, string> = {
            'colors.primary': '--tp-primary',
            'colors.background': '--tp-bg',
            'colors.surface': '--tp-surface',
            'colors.text': '--tp-text',
            'colors.heading': '--tp-heading',
            'colors.border': '--tp-border',
            'typography.heading.color': '--tp-heading',
            'typography.heading.size': '--tp-heading-size',
            'typography.heading.weight': '--tp-heading-weight',
            'typography.body.color': '--tp-text',
            'typography.body.size': '--tp-body-size',
            'typography.link.color': '--tp-link',
            'button.background': '--tp-btn-bg',
            'button.color': '--tp-btn-color',
            'button.radius': '--tp-btn-radius',
            'button.px': '--tp-btn-px',
            'button.py': '--tp-btn-py',
            'button.weight': '--tp-btn-weight',
            'surface.radius': '--tp-card-radius',
            'surface.cardRadius': '--tp-card-radius'
        };

        function syncFieldMeta(el: HTMLInputElement | HTMLSelectElement): void {
            var wrap = el.closest<HTMLElement>('.form-field');
            if (!wrap) return;
            var empty = (el.value || '').trim() === '';
            wrap.dataset.themeState = empty ? 'inherited' : 'override';
            var reset = wrap.querySelector<HTMLButtonElement>('[data-theme-field-reset]');
            if (reset) { reset.hidden = empty; }
        }

        function syncPreviewAndDirty(): void {
            var tokenFields = Array.from(form.querySelectorAll<HTMLInputElement | HTMLSelectElement>(tokenSelector)).filter(isTokenControl);
            tokenFields.forEach(function (el) {
                var name = el.getAttribute('name') || '';
                if (!name) return;
                syncFieldMeta(el);
                if (previewScope && PREVIEW_MAP[name]) {
                    var prop = PREVIEW_MAP[name];
                    var val = safePreviewVal(el.value || '');
                    if (val) previewScope.style.setProperty(prop, val);
                    else previewScope.style.removeProperty(prop);
                }
            });
            var dirty = snapshotForm() !== baselineSnap;
            if (discardBtn) discardBtn.disabled = !dirty;
            if (dirty) form.setAttribute('data-dirty', '1');
            else form.removeAttribute('data-dirty');
        }

        function bindTokenReset(el: HTMLInputElement | HTMLSelectElement): void {
            var name = el.getAttribute('name') || '';
            if (!name) return;
            var wrap = el.closest<HTMLElement>('.form-field');
            if (!wrap) return;
            var lbl = wrap.querySelector('label.form-label');
            if (lbl && !wrap.querySelector('[data-theme-field-reset]')) {
                var reset = document.createElement('button');
                reset.type = 'button';
                reset.className = 'theme-field-reset';
                reset.setAttribute('data-theme-field-reset', name);
                reset.setAttribute('aria-label', '复位为继承：' + (lbl.textContent || name).trim());
                reset.textContent = '× 复位';
                reset.hidden = (el.value || '').trim() === '';
                reset.addEventListener('click', function () {
                    el.value = '';
                    if (el.tagName === 'SELECT' && window.WBUI && window.WBUI.select && typeof window.WBUI.select.sync === 'function') {
                        window.WBUI.select.sync(el);
                    }
                    el.dispatchEvent(new Event('input', { bubbles: true }));
                    el.dispatchEvent(new Event('change', { bubbles: true }));
                    el.focus();
                });
                lbl.appendChild(reset);
            }
        }

        Array.from(form.querySelectorAll<HTMLInputElement | HTMLSelectElement>(tokenSelector)).filter(isTokenControl).forEach(bindTokenReset);

        form.addEventListener('input', syncPreviewAndDirty);
        form.addEventListener('change', syncPreviewAndDirty);

        var mbList = form.querySelector<HTMLElement>('[data-mb-custom-list]');
        var mbTpl = form.querySelector<HTMLTemplateElement>('[data-mb-custom-tpl]');
        var mbAddBtn = form.querySelector<HTMLButtonElement>('[data-mb-custom-add]');
        function syncMbAddBtn(): void {
            if (!mbList || !mbAddBtn) return;
            var count = mbList.querySelectorAll('[data-mb-custom-row]').length;
            mbAddBtn.disabled = count >= 4;
        }
        function notifyStructureChanged(): void {
            syncMbAddBtn();
            syncPreviewAndDirty();
            if (typeof form.dispatchEvent === 'function' && typeof Event === 'function') {
                form.dispatchEvent(new Event('change', { bubbles: true }));
            }
        }

        function clearCandidate(): void {
            candidateSnap = null;
            candidateStates = null;
            candidateMbHTML = null;
            candidateFontHTML = null;
        }

        function promoteCandidate(): void {
            if (candidateSnap === null) return;
            inflightSnap = candidateSnap;
            inflightStates = candidateStates;
            inflightMbHTML = candidateMbHTML;
            inflightFontHTML = candidateFontHTML;
            inflightStarted = true;
            clearCandidate();
        }

        function clearInflight(): void {
            inflightSnap = null;
            inflightStates = null;
            inflightMbHTML = null;
            inflightFontHTML = null;
            inflightStarted = false;
            clearCandidate();
        }

        // 保存期间锁定待确认快照：前端 cancel/preventDefault 的提交绝不污染基线；
        // 有写基座时仅在 request.ts 实际接受请求（同步置 aria-busy="true"）后才提升为在途快照。
        // 注意：DOM 事件监听器之间浏览器会清空微任务队列，不能用 queueMicrotask 探测后续 document 监听器设置的 aria-busy。
        if (typeof MutationObserver === 'function') {
            new MutationObserver(function () {
                if (form.hasAttribute('aria-busy')) {
                    if (inflightSnap === null && candidateSnap !== null) promoteCandidate();
                } else if (inflightSnap !== null) {
                    clearInflight();
                    syncPreviewAndDirty();
                }
            }).observe(form, { attributes: true, attributeFilter: ['aria-busy'] });
        }
        form.addEventListener('submit', function () {
            if (inflightSnap !== null || form.hasAttribute('aria-busy')) return;
            var m = form.querySelector<HTMLElement>('[data-mb-custom-list]');
            var f = form.querySelector<HTMLElement>('[data-font-list]');
            candidateSnap = snapshotForm();
            candidateStates = captureControlStates();
            candidateMbHTML = m ? m.innerHTML : null;
            candidateFontHTML = f ? f.innerHTML : null;
            var hasWriteBase = !!(window.WBUI && window.WBUI.writeBase);
            if (!hasWriteBase || typeof MutationObserver !== 'function') {
                promoteCandidate();
            }
        });
        form.addEventListener('write:start', function (ev) {
            if (ev.target !== form) return;
            if (inflightSnap === null && candidateSnap !== null) promoteCandidate();
            inflightStarted = true;
        });
        form.addEventListener('write:success', function (ev) {
            if (ev.target !== form) return;
            if (inflightSnap === null && candidateSnap !== null) promoteCandidate();
            if (inflightSnap !== null) {
                baselineSnap = inflightSnap;
                baselineStates = inflightStates || captureControlStates();
                if (inflightMbHTML !== null) baselineMbHTML = inflightMbHTML;
                if (inflightFontHTML !== null) baselineFontHTML = inflightFontHTML;
            } else {
                baselineSnap = snapshotForm();
                baselineStates = captureControlStates();
                var m = form.querySelector<HTMLElement>('[data-mb-custom-list]');
                var f = form.querySelector<HTMLElement>('[data-font-list]');
                if (m) baselineMbHTML = m.innerHTML;
                if (f) baselineFontHTML = f.innerHTML;
            }
            clearInflight();
            syncPreviewAndDirty();
        });
        form.addEventListener('write:error', function (ev) {
            if (ev.target !== form) return;
            clearInflight();
            syncPreviewAndDirty();
        });
        if (typeof document.addEventListener === 'function') {
            document.addEventListener('wb:request-end', function () {
                // 仅在本次提交已进入 writeBase 请求且已结束（未触发 write:success）时清理待确认快照。
                if (inflightStarted && inflightSnap !== null && !form.hasAttribute('aria-busy')) {
                    clearInflight();
                    syncPreviewAndDirty();
                }
            });
        }

        if (discardBtn) {
            discardBtn.addEventListener('click', function () {
                var m = form.querySelector<HTMLElement>('[data-mb-custom-list]');
                var f = form.querySelector<HTMLElement>('[data-font-list]');
                if (window.WBUI && typeof window.WBUI.dispose === 'function') {
                    if (m) window.WBUI.dispose(m);
                    if (f) window.WBUI.dispose(f);
                }
                if (m) { m.innerHTML = baselineMbHTML; }
                if (f) { f.innerHTML = baselineFontHTML; }
                var controls = Array.from(form.querySelectorAll<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>(trackedSelector)).filter(isTrackedControl);
                var counts: Record<string, number> = Object.create(null);
                controls.forEach(function (el) {
                    var name = el.getAttribute('name') || '';
                    var idx = counts[name] || 0;
                    counts[name] = idx + 1;
                    var tp = el.tagName === 'INPUT' ? ((el as HTMLInputElement).type || '').toLowerCase() : el.tagName.toLowerCase();
                    var sameName = baselineStates.filter(function (s) { return s.name === name && s.kind === tp; });
                    var saved = sameName[idx];
                    if (tp === 'checkbox' || tp === 'radio') {
                        (el as HTMLInputElement).checked = saved ? saved.checked : false;
                    } else {
                        el.value = saved ? saved.value : '';
                    }
                });
                for (var sk = 0; sk < slotSelects.length; sk++) syncCustomize(slotSelects[sk]);
                if (window.WBUI && typeof window.WBUI.scan === 'function') {
                    if (m) window.WBUI.scan(m);
                    if (f) window.WBUI.scan(f);
                }
                if (window.WBUI && window.WBUI.select && typeof window.WBUI.select.sync === 'function') {
                    window.WBUI.select.sync(form);
                }
                notifyStructureChanged();
            });
        }

        syncPreviewAndDirty();

        if (mbList && mbTpl && mbAddBtn) {
            var listEl: HTMLElement = mbList;
            var tplEl: HTMLTemplateElement = mbTpl;
            syncMbAddBtn();
            mbAddBtn.addEventListener('click', function () {
                if (listEl.querySelectorAll('[data-mb-custom-row]').length >= 4) return;
                var frag = tplEl.content.cloneNode(true) as DocumentFragment;
                var row = frag.querySelector('[data-mb-custom-row]');
                listEl.appendChild(frag);
                if (row && window.WBUI && typeof window.WBUI.scan === 'function') {
                    window.WBUI.scan(row);
                }
                notifyStructureChanged();
            });
            listEl.addEventListener('click', function (e: Event) {
                var btn = e.target instanceof Element ? e.target.closest('[data-mb-custom-del]') : null;
                if (!btn) return;
                var row = btn.closest('[data-mb-custom-row]');
                if (row) {
                    if (window.WBUI && typeof window.WBUI.dispose === 'function') {
                        window.WBUI.dispose(row);
                    }
                    row.remove();
                }
                notifyStructureChanged();
            });
        }
    })();
