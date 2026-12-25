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
        var formEl = document.getElementById('theme-settings-form') as HTMLFormElement | null;
        if (!formEl) return;
        var form: HTMLFormElement = formEl;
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
        var projectId = form.getAttribute('data-project-id') || '';
        var FALLBACK_LABEL = '自定义';
        function optionExists(select: HTMLSelectElement, value: string): boolean {
            var opts = select.options || select.querySelectorAll('option');
            for (var i = 0; i < opts.length; i++) {
                if (((opts[i] as HTMLOptionElement).value || '') === value) return true;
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

        // 实时隔离预览 + 继承/覆盖标识 + 单项复位 + 放弃未保存变更。
        // 所有自定义属性只写入 [data-theme-preview-scope] 节点自身，绝不污染 :root 或后台外壳。
        var previewScope = typeof document.querySelector === 'function' ? document.querySelector<HTMLElement>('[data-theme-preview-scope]') : null;
        var discardBtn = typeof document.querySelector === 'function' ? document.querySelector<HTMLButtonElement>('[data-theme-discard]') : null;
        var initialSnapshot: Record<string, string> = Object.create(null);
        var tokenFields = Array.from(form.querySelectorAll<HTMLInputElement | HTMLSelectElement>('input[name*="."], select[name*="."]'));

        function safePreviewVal(v: string): string {
            var s = v.trim();
            if (!s) return '';
            // 仅允许安全的颜色、尺寸、字体名与数字关键字，防止注入。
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
            var dirty = false;
            tokenFields.forEach(function (el) {
                var name = el.getAttribute('name') || '';
                if (!name) return;
                if ((el.value || '') !== (initialSnapshot[name] || '')) dirty = true;
                syncFieldMeta(el);
                if (previewScope && PREVIEW_MAP[name]) {
                    var prop = PREVIEW_MAP[name];
                    var val = safePreviewVal(el.value || '');
                    if (val) previewScope.style.setProperty(prop, val);
                    else previewScope.style.removeProperty(prop);
                }
            });
            if (discardBtn) discardBtn.disabled = !dirty;
        }

        tokenFields.forEach(function (el) {
            var name = el.getAttribute('name') || '';
            if (!name) return;
            initialSnapshot[name] = el.value || '';
            var wrap = el.closest<HTMLElement>('.form-field');
            if (wrap) {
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
                        el.dispatchEvent(new Event('input', { bubbles: true }));
                        el.dispatchEvent(new Event('change', { bubbles: true }));
                        el.focus();
                    });
                    lbl.appendChild(reset);
                }
            }
            el.addEventListener('input', syncPreviewAndDirty);
            el.addEventListener('change', syncPreviewAndDirty);
        });

        if (discardBtn) {
            discardBtn.addEventListener('click', function () {
                tokenFields.forEach(function (el) {
                    var name = el.getAttribute('name') || '';
                    if (!name) return;
                    el.value = initialSnapshot[name] || '';
                    el.dispatchEvent(new Event('input', { bubbles: true }));
                });
                form.removeAttribute('data-dirty');
                syncPreviewAndDirty();
            });
        }

        syncPreviewAndDirty();

        var mbList = form.querySelector<HTMLElement>('[data-mb-custom-list]');
        var mbTpl = form.querySelector<HTMLTemplateElement>('[data-mb-custom-tpl]');
        var mbAddBtn = form.querySelector<HTMLButtonElement>('[data-mb-custom-add]');
        function syncMbAddBtn() {
            if (!mbList || !mbAddBtn) return;
            var count = mbList.querySelectorAll('[data-mb-custom-row]').length;
            mbAddBtn.disabled = count >= 4;
        }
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
                syncMbAddBtn();
            });
            listEl.addEventListener('click', function (e: Event) {
                var btn = e.target instanceof Element ? e.target.closest('[data-mb-custom-del]') : null;
                if (!btn) return;
                var row = btn.closest('[data-mb-custom-row]');
                if (row) row.remove();
                syncMbAddBtn();
            });
        }
    })();
