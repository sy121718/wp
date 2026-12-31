// theme-settings.ts — 主题设置页表单回显与结构模板槽位联动（原内联脚本迁移为模块资产）。
(function () {
        // 同一页不重复初始化：本模板若被整块换入，旧实例的节点已随 DOM 消失，
        // 新实例照常跑一遍（标记挂在 form 上，跟着被换掉）；同页再执行则直接退出。
        var rawForm = document.getElementById('theme-settings-form');
        if (rawForm && rawForm.getAttribute('data-theme-settings-ready') === '1') return;
        if (rawForm) rawForm.setAttribute('data-theme-settings-ready', '1');
        var raw = document.getElementById('theme-settings-json');
        if (!raw) return;
        const ts: Record<string, unknown> = JSON.parse(raw.textContent || '{}') || {};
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
        type ThemeControl = HTMLInputElement | HTMLSelectElement;
        function controlPath(el: ThemeControl): string {
            return el.getAttribute('data-theme-path') || el.getAttribute('name') || '';
        }
        function setField(el: ThemeControl, value: string): void {
            if (el.tagName === 'SELECT' && !Array.from((el as HTMLSelectElement).options).some(item => item.value === value)) {
                // 结构候选只能来自服务端。设计字段保留内置预设中未列出的档位，如 240ms、2px。
                if (!isTokenControl(el) || !value) return;
                el.appendChild(new Option(value, value));
            }
            el.value = value;
        }
        for (var i = 0; i < fields.length; i++) {
            var el: HTMLInputElement | HTMLSelectElement = fields[i];
            const value = lookup(ts, controlPath(el));
            if (value !== '') setField(el, value);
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
            if (/^(?:rgb|hsl)a?\([0-9.,% /+-]+\)$/i.test(s) && CSS.supports('color', s)) return s;
            if (/[;{}<>()\\]|url\s*\(|expression/i.test(s)) return '';
            return s;
        }

        var PREVIEW_MAP: Record<string, string> = {
            'colors.primary': '--tp-primary',
            'colors.secondary': '--tp-secondary',
            'colors.accent': '--tp-accent',
            'colors.background': '--tp-bg',
            'colors.surface': '--tp-surface',
            'colors.text': '--tp-text',
            'colors.heading': '--tp-heading',
            'colors.border': '--tp-border',
            'typography.heading.color': '--tp-heading-ink',
            'typography.heading.spacing': '--tp-heading-gap',
            'typography.heading.font': '--tp-heading-font',
            'typography.heading.size': '--tp-heading-size',
            'typography.heading.weight': '--tp-heading-weight',
            'typography.body.color': '--tp-body-ink',
            'typography.body.font': '--tp-body-font',
            'typography.body.line': '--tp-body-line',
            'typography.body.size': '--tp-body-size',
            'typography.link.color': '--tp-link',
            'typography.link.hover': '--tp-link-hover',
            'button.background': '--tp-btn-bg',
            'button.hoverBg': '--tp-btn-hover',
            'button.hoverColor': '--tp-btn-hover-ink',
            'button.borderColor': '--tp-btn-border',
            'button.borderWidth': '--tp-btn-width',
            'button.borderStyle': '--tp-btn-style',
            'button.color': '--tp-btn-color',
            'button.radius': '--tp-btn-radius',
            'button.px': '--tp-btn-px',
            'button.py': '--tp-btn-py',
            'button.weight': '--tp-btn-weight',
            'surface.radius': '--tp-card-radius',
            'surface.borderWidth': '--tp-card-width',
            'surface.borderColor': '--tp-card-border',
            'motion.duration': '--tp-duration'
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
            if (previewScope) {
                for (const select of slotSelects) {
                    const label = previewScope.querySelector<HTMLElement>('[data-theme-slot="' + select.name + '"]');
                    if (label) label.textContent = select.selectedOptions[0]?.textContent || '';
                }
            }
            for (const [btn, values] of presets) {
                const active = presetFields.every(el => el.value === (values[controlPath(el)] || ''));
                btn.setAttribute('aria-pressed', String(active));
            }
            var dirty = snapshotForm() !== baselineSnap;
            if (discardBtn) discardBtn.disabled = !dirty;
            if (dirty) form.setAttribute('data-dirty', '1');
            else form.removeAttribute('data-dirty');
        }

        function bindTokenReset(el: HTMLInputElement | HTMLSelectElement): void {
            var name = el.getAttribute('name') || '';
            if (!name || form.tagName !== 'FORM') return;
            if (el.tagName === 'SELECT' && !optionExists(el as HTMLSelectElement, '')) return;
            var wrap = el.closest<HTMLElement>('.form-field');
            if (!wrap) return;
            var lbl = wrap.querySelector('label.form-label');
            if (lbl && !wrap.querySelector('[data-theme-field-reset]')) {
                var reset = document.createElement('button');
                reset.type = 'button';
                reset.className = 'theme-field-reset';
                reset.setAttribute('data-theme-field-reset', name);
                const label = form.getAttribute('data-theme-reset') || '×';
                reset.setAttribute('aria-label', label + ' ' + (lbl.textContent || name).trim());
                reset.textContent = label;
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

        const tokenFields = Array.from(form.querySelectorAll<ThemeControl>(tokenSelector)).filter(isTokenControl);
        tokenFields.forEach(bindTokenReset);
        const presets = new Map<HTMLButtonElement, Record<string, string>>();
        const presetPaths = new Set<string>();
        const source = document.getElementById('theme-design-presets');
        if (source && form.tagName === 'FORM') {
            const valuesByKey = new Map<string, Record<string, string>>();
            const defs: unknown = JSON.parse(source.textContent || '[]');
            if (Array.isArray(defs)) for (const d of defs) {
                if (!d || typeof d.key !== 'string' || !d.values || typeof d.values !== 'object' ||
                    !Object.values(d.values).every(v => typeof v === 'string')) continue;
                valuesByKey.set(d.key, d.values);
                Object.keys(d.values).forEach(key => presetPaths.add(key));
            }
            const panel = source.closest<HTMLElement>('[data-theme-presets]');
            panel?.querySelectorAll<HTMLButtonElement>('[data-theme-preset]').forEach(btn => {
                const values = valuesByKey.get(btn.dataset.themePreset || '');
                if (!values) { btn.disabled = true; return; }
                presets.set(btn, values);
                const chips = btn.querySelector('.theme-preset-chips');
                for (const key of ['colors.background', 'colors.primary', 'colors.secondary', 'colors.accent']) {
                    const color = values[key];
                    if (!color || !chips) continue;
                    const chip = document.createElement('span');
                    chip.style.backgroundColor = safePreviewVal(color);
                    chips.appendChild(chip);
                }
                btn.addEventListener('click', () => {
                    for (const el of presetFields) setField(el, values[controlPath(el)] || '');
                    syncThemeWidgets();
                });
            });
            if (panel && presets.size) panel.hidden = false;
        }
        // 旧配色可能同时指定排版文字色，会盖住新预设的标题和正文色。
        for (const key of ['typography.heading.color', 'typography.body.color', 'typography.link.color',
            'typography.link.hoverColor', 'surface.borderColor', 'button.hoverColor']) presetPaths.add(key);
        const presetFields = tokenFields.filter(el => presetPaths.has(controlPath(el)));

        function syncThemeWidgets(): void {
            tokenFields.forEach(el => {
                if (el.hasAttribute('data-color-field')) el.dispatchEvent(new Event('input'));
            });
            window.WBUI?.select?.sync?.(form);
            notifyStructureChanged();
        }

        const card = previewScope?.closest('[data-theme-preview-card]');
        card?.querySelectorAll<HTMLElement>('[data-theme-widths], [data-theme-nav]').forEach(group => { group.hidden = false; });
        const widths = card?.querySelectorAll<HTMLButtonElement>('[data-theme-width]');
        widths?.forEach(btn => btn.addEventListener('click', () => {
            if (previewScope) previewScope.dataset.width = btn.dataset.themeWidth;
            widths.forEach(item => item.setAttribute('aria-pressed', String(item === btn)));
        }));
        card?.querySelectorAll<HTMLButtonElement>('[data-theme-jump]').forEach(btn => btn.addEventListener('click', () => {
            const field = Array.from(fields).find(el => el.name === btn.dataset.themeJump);
            const group = field?.closest('details');
            if (!group) return;
            group.open = true;
            group.querySelector('summary')?.focus({ preventScroll: true });
            group.scrollIntoView({ block: 'start' });
        }));

        // 草稿预览独立于保存协议。设备切换只改变视口，避免重复编译和重置滚动。
        function bindPagePreview(panel: HTMLDialogElement, owner: HTMLFormElement, sample: HTMLElement): void {
            const page = panel.querySelector<HTMLSelectElement>('[data-theme-page]');
            const endpoint = page?.dataset.themeEndpoint;
            const picker = panel.querySelector<HTMLElement>('[data-theme-picker]');
            const viewport = panel.querySelector<HTMLElement>('[data-theme-viewport]');
            const frame = panel.querySelector<HTMLIFrameElement>('[data-theme-frame]');
            const loading = panel.querySelector<HTMLElement>('[data-theme-loading]');
            const error = panel.querySelector<HTMLElement>('[data-theme-error]');
            const expand = panel.querySelector<HTMLButtonElement>('[data-theme-expand]');
            if (!page || !endpoint || !picker || !viewport || !frame || !loading || !error || !expand) return;
            picker.hidden = false;

            const layout = () => {
                const available = viewport.clientWidth;
                if (!available) return;
                const width = sample.dataset.width === 'phone' ? 390 : 1280;
                const scale = Math.min(1, available / width);
                frame.style.width = width + 'px';
                frame.style.height = Math.ceil(viewport.clientHeight / scale) + 'px';
                frame.style.transform = 'scale(' + scale + ') translateX(-50%)';
            };
            new ResizeObserver(layout).observe(viewport);
            panel.querySelectorAll('[data-theme-width]').forEach(btn => btn.addEventListener('click', layout));

            const expandText = expand.textContent;
            const setExpanded = (modal: boolean) => {
                if (panel.matches(':modal') === modal) return;
                panel.close();
                if (modal) panel.showModal();
                else panel.show();
                expand.textContent = modal ? expand.dataset.collapse || expandText : expandText;
                expand.setAttribute('aria-expanded', String(modal));
                expand.focus({ preventScroll: true });
                layout();
            };
            expand.addEventListener('click', () => setExpanded(!panel.matches(':modal')));
            panel.addEventListener('cancel', ev => {
                ev.preventDefault();
                setExpanded(false);
            });

            let timer: number | undefined;
            let active: AbortController | undefined;
            const render = async (id: string, request: AbortController) => {
                const current = () => active === request && page.value === id && owner.isConnected && panel.isConnected;
                const timeout = window.setTimeout(() => request.abort(), 30000);
                try {
                    const body = new FormData(owner);
                    body.set('previewPageId', id);
                    const token = window.WBUI?.pageToken?.('input') || String(body.get('csrf_token') || '');
                    if (!token) throw new Error('缺少预览请求凭据');
                    body.set('csrf_token', token);
                    const response = await fetch(endpoint, {
                        method: 'POST', body, mode: 'same-origin', credentials: 'same-origin', redirect: 'error', cache: 'no-store',
                        signal: request.signal, headers: { Accept: 'text/html', 'X-CSRF-Token': token },
                    });
                    if (!current()) return;
                    if (response.status !== 200 || response.headers.get('X-Theme-Preview') !== '1' ||
                        response.headers.get('Content-Type')?.split(';')[0]?.trim().toLowerCase() !== 'text/html') {
                        throw new Error('页面预览响应无效');
                    }
                    const html = await response.text();
                    if (!current()) return;
                    if (!html.trim() || request.signal.aborted) throw new Error('页面预览不可用');
                    frame.srcdoc = html;
                    viewport.hidden = false;
                    layout();
                } catch {
                    if (!current()) return;
                    frame.removeAttribute('srcdoc');
                    viewport.hidden = true;
                    error.hidden = false;
                } finally {
                    window.clearTimeout(timeout);
                    if (current()) {
                        loading.hidden = true;
                        viewport.removeAttribute('aria-busy');
                        active = undefined;
                    }
                }
            };
            const schedule = (delay: number) => {
                // 输入发生时立即淘汰旧请求，防止其在防抖窗口内返回并覆盖当前页面。
                window.clearTimeout(timer);
                active?.abort();
                active = undefined;
                error.hidden = true;
                const id = page.value;
                loading.hidden = !id;
                if (!id) {
                    viewport.removeAttribute('aria-busy');
                    return;
                }
                viewport.hidden = false;
                viewport.setAttribute('aria-busy', 'true');
                const request = new AbortController();
                active = request;
                timer = window.setTimeout(() => { void render(id, request); }, delay);
            };
            const selectPage = () => {
                const real = !!page.value;
                if (!real) setExpanded(false);
                sample.hidden = real;
                panel.querySelectorAll<HTMLElement>('[data-theme-sample]').forEach(el => { el.hidden = real; });
                panel.querySelectorAll<HTMLElement>('[data-theme-real]').forEach(el => { el.hidden = !real; });
                frame.removeAttribute('srcdoc');
                schedule(0);
            };
            const onEdit = () => { if (page.value) schedule(360); };
            owner.addEventListener('input', onEdit);
            owner.addEventListener('change', onEdit);
            page.addEventListener('change', selectPage);
            panel.querySelector('[data-theme-retry]')?.addEventListener('click', () => schedule(0));
            if (page.value) selectPage();
        }
        if (card?.tagName === 'DIALOG' && previewScope && form.tagName === 'FORM') {
            bindPagePreview(card as HTMLDialogElement, form as HTMLFormElement, previewScope);
        }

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
                syncThemeWidgets();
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

// 接管只发送选择条件和预览摘要，服务端重新计算变更，浏览器不提交文档。
(function () {
    const el = document.getElementById('theme-design-reset') as HTMLDetailsElement | null;
    if (!el || el.dataset.ready) return;
    const root = el;
    root.dataset.ready = '1';
    const get = <T extends HTMLElement = HTMLElement>(s:string) => root.querySelector<T>(s)!;
    const msg = (key:string) => get('[data-msg="'+key+'"]').textContent || '';
    const field = (key:string) => get<HTMLSelectElement>('[data-dr="'+key+'"]');
    const site = field('Site'), scope = field('Scope'), target = field('Target'), mode = field('Mode');
    const inputs = get<HTMLFieldSetElement>('[data-dr-inputs]');
    const preview = get<HTMLButtonElement>('[data-dr-preview]'), apply = get<HTMLButtonElement>('[data-dr-apply]');
    const refresh = get<HTMLButtonElement>('[data-dr-refresh]');
    const status = get('[data-dr-status]'), result = get('[data-dr-result]'), history = get('[data-dr-history]');
    const frame = get<HTMLIFrameElement>('iframe');
    type Target = {id:string; name:string; kind:string; siteId?:string};
    type Catalog = {sites:Target[]; pages:Target[]; templates:Target[]; history:{id:string;scope:string;targetName?:string;siteId?:string;affected:number;created:number;restored:boolean}[]};
    type Preview = {digest:string;affected:number;changed:number;protected:number;unknown:number;components:number;documents:{name:string;paths:string[]}[]|null;preview?:string;previewName?:string};
    let catalog:Catalog | undefined;
    let digest = '';
    let previewSelection = '';
    let revision = 0;
    let busy = false;
    const pages = () => ['site','page','kind'].includes(scope.value);
    function clear() {
        revision++;
        digest = '';
        previewSelection = '';
        result.hidden = true;
        apply.disabled = true;
        status.textContent = '';
        frame.removeAttribute('srcdoc');
    }
    function setOptions(select:HTMLSelectElement, rows:Target[]) {
        const old = select.value;
        select.replaceChildren(...rows.map(r=>new Option(r.name,r.id)));
        if (rows.some(r=>r.id===old)) select.value = old;
    }
    function targets() {
        if (!catalog) return;
        site.parentElement!.hidden = !pages();
        target.parentElement!.hidden = scope.value==='site';
        get('[data-dr-shared]').hidden = pages();
        const list = (catalog.pages || []).filter(x=>x.siteId===site.value);
        const kinds = [...new Set(list.map(x=>x.kind))].map(k=>({name:k,kind:k,id:k}));
        setOptions(target, pages() ? (scope.value==='kind' ? kinds : list) :
            (catalog.templates || []).filter(x=>scope.value==='template'||scope.value===x.kind));
    }
    function showMode() {
        get('[data-dr-force]').hidden = !['custom','full'].includes(mode.value);
        get('[data-dr-fill]').hidden = mode.value!=='fill';
        get('[data-dr-smart]').hidden = mode.value!=='smart';
    }
    function showCatalog(data:Catalog) {
        catalog = data;
        setOptions(site,data.sites || []);
        targets();
        showMode();
        history.replaceChildren();
        for (const row of data.history || []) {
            const p = document.createElement('p');
            const kind = Array.from(scope.options).find(x=>x.value===row.scope)?.text || row.scope;
            const name = (data.sites || []).find(x=>x.id===row.siteId)?.name || '';
            p.textContent = [new Date(row.created).toLocaleString(), name, kind, row.targetName, row.affected].filter(Boolean).join(' · ');
            if (row.restored) p.append(' · '+msg('Restored'));
            else {
                const undo = document.createElement('button');
                undo.type='button'; undo.className='btn btn-sm'; undo.textContent=msg('Undo');
                undo.onclick=()=>confirmWrite(undo, 'AskUndo', () => {
                    if (catalog === data && !row.restored) void run('restore',{snapshot:row.id});
                });
                p.append(undo);
            }
            history.append(p);
        }
    }
    function showPreview(data:Preview) {
        const docs=data.documents || [];
        const stats={Count:data.affected,Nodes:data.components,Changed:data.changed,Protected:data.protected,Unknown:data.unknown};
        for (const [key,value] of Object.entries(stats)) get('[data-stat="'+key+'"]').textContent=String(value);
        const diff=get('[data-dr-diff]');
        diff.replaceChildren();
        for (const doc of docs) {
            const group=document.createElement('details'), label=document.createElement('summary');
            label.textContent=doc.name+' · '+doc.paths.length;
            group.append(label);
            group.ontoggle=()=>{
                if (!group.open||group.childElementCount>1) return;
                for (const path of doc.paths) {
                    const line=document.createElement('div'); line.textContent=path; group.append(line);
                }
            };
            diff.append(group);
        }
        get('figure').hidden=!data.preview;
        if (data.preview) {
            get('figcaption strong').textContent=data.previewName || '';
            frame.srcdoc=data.preview;
        }
        status.textContent=data.changed ? '' : msg('Empty');
        result.hidden=false;
        digest=data.changed ? data.digest : '';
    }
    async function post<T>(action:string, payload:object):Promise<T> {
        const token=window.WBUI?.pageToken?.('input') || document.querySelector<HTMLInputElement>('#theme-settings-form input[name="csrf_token"]')?.value || '';
        const response=await fetch(root.dataset.endpoint!,{
            method:'POST',mode:'same-origin',credentials:'same-origin',cache:'no-store',redirect:'error',
            headers:{'Content-Type':'application/json',Accept:'application/json','X-CSRF-Token':token},
            body:JSON.stringify({themeId:root.dataset.themeId,action,...payload})
        });
        const reply=await response.json();
        if (!response.ok || reply?.code!==response.status || !reply.data) throw typeof reply?.message==='string' ? reply.message : msg('Fail');
        return reply.data;
    }
    async function run(action:string,payload:object={}) {
        if (busy) return;
        busy=true;
        clear();
        inputs.disabled=preview.disabled=refresh.disabled=true;
        status.textContent=msg('Busy');
        try {
            if (action==='preview') {
                const request = revision;
                const selection = selectionKey();
                const data = await post<Preview>(action,payload);
                if (root.isConnected && request === revision && selection === selectionKey()) {
                    previewSelection = selection;
                    showPreview(data);
                } else {
                    clear();
                }
            }
            else {
                if (action!=='catalog') {
                    await post(action,payload);
                    status.textContent=msg(action==='apply'?'Done':'Back');
                    catalog=undefined;
                    history.replaceChildren();
                } else status.textContent='';
                showCatalog(await post<Catalog>('catalog',{}));
            }
        } catch (err) {
            status.textContent=typeof err==='string' ? err : msg('Fail');
        } finally {
            busy=false;
            inputs.disabled=preview.disabled=!catalog;
            refresh.disabled=false;
            apply.disabled=!digest;
        }
    }
    function selection() {
        return {
            scope:scope.value, siteId:pages()?site.value:'', target:scope.value==='site'?'':target.value,
            mode:mode.value, component:field('Component').value.trim(),
            groups:Array.from(inputs.querySelectorAll<HTMLInputElement>('[data-group]:checked')).map(x=>x.dataset.group!),
            importedOnly:get<HTMLInputElement>('[data-import-only]').checked
        };
    }
    const selectionKey = () => JSON.stringify([root.dataset.themeId, root.dataset.endpoint, selection()]);
    // 模态框等待期间，刷新、输入、替换面板或新确认都会使旧操作失效。
    function confirmWrite(button:HTMLButtonElement, prompt:'Confirm'|'AskUndo', accept:()=>void) {
        if (busy || button.disabled || !root.open || !root.contains(button)) return;
        if (!window.WBUI?.confirm) { status.textContent=msg('Fail'); return; }
        const request = ++revision;
        const key = selectionKey();
        const expected = digest;
        window.WBUI.confirm(msg(prompt), () => {
            if (request !== revision || busy || button.disabled || !root.isConnected || !root.open || !root.contains(button)) return;
            revision++;
            if (key !== selectionKey() || expected !== digest) { clear(); return; }
            accept();
        }, {danger:true, onCancel:()=>{ if (request===revision) revision++; }});
    }
    function submit(commit:boolean) {
        if (busy || !catalog) return;
        const values=selection();
        if ((pages()&&!values.siteId)||(values.scope!=='site'&&!values.target)||!values.groups.length) {
            clear();status.textContent=msg('NoTarget');return;
        }
        if (!commit) { void run('preview',{...values,digest:''}); return; }
        if (!digest || previewSelection !== selectionKey()) { clear(); return; }
        confirmWrite(apply,'Confirm',()=>void run('apply',{...values,digest}));
    }
    root.addEventListener('toggle',()=>{
        if (!root.open) { clear(); return; }
        if (!catalog) void run('catalog');
    });
    inputs.addEventListener('input',clear);
    inputs.addEventListener('change',event=>{
        clear();
        if (event.target===scope||event.target===site) targets();
        if (event.target===mode && (mode.value==='full' || mode.value==='smart')) {
            for (const box of Array.from(inputs.querySelectorAll<HTMLInputElement>('[data-group]'))) {
                box.checked = mode.value==='full' || box.defaultChecked;
            }
        }
        if (mode.value==='full' && event.target instanceof HTMLInputElement && event.target.hasAttribute('data-group')) {
            mode.value='custom';
        }
        showMode();
    });
    preview.onclick=()=>submit(false);
    apply.onclick=()=>submit(true);
    refresh.onclick=()=>void run('catalog');
})();
