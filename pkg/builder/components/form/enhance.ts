    // ---------- 核心表单复合输入增强：数字步进器、多标签胶囊输入、滑块数值回显 ----------
    function initFormControls() {
        // 1. 数字步进器（+/- 按钮）
        document.querySelectorAll<HTMLElement>('[data-form-stepper]').forEach(function (box) {
            if (box.dataset.formBound === '1') return;
            box.dataset.formBound = '1';
            const input = box.querySelector<HTMLInputElement>('input[type="number"]');
            if (!input) return;
            box.querySelectorAll<HTMLButtonElement>('[data-step-dir]').forEach(function (btn) {
                btn.addEventListener('click', function () {
                    if (input.disabled) return;
                    const dir = btn.getAttribute('data-step-dir');
                    if (dir === '1') {
                        input.stepUp();
                    } else {
                        input.stepDown();
                    }
                    input.dispatchEvent(new Event('input', { bubbles: true }));
                    input.dispatchEvent(new Event('change', { bubbles: true }));
                });
            });
        });

        // 2. 滑块实时数值标签同步
        document.querySelectorAll<HTMLInputElement>('input[data-form-range]').forEach(function (range) {
            if (range.dataset.formBound === '1') return;
            range.dataset.formBound = '1';
            const field = range.closest('.sky-form-field');
            const out = field ? field.querySelector<HTMLOutputElement>('.sky-form-range-val') : null;
            if (!out) return;
            const sync = function () { out.textContent = range.value; };
            range.addEventListener('input', sync);
            range.addEventListener('change', sync);
            sync();
        });

        // 3. 多标签逗号输入（回车/逗号成胶囊，退格/×移除，同步隐藏提交字段）
        document.querySelectorAll<HTMLElement>('[data-form-tags]').forEach(function (wrap) {
            if (wrap.dataset.formBound === '1') return;
            wrap.dataset.formBound = '1';
            const hidden = wrap.querySelector<HTMLInputElement>('input[type="hidden"]');
            const entry = wrap.querySelector<HTMLInputElement>('.sky-form-tags-entry');
            if (!hidden || !entry) return;
            const mustFill = entry.required || (hidden.value !== '' && entry.hasAttribute('data-orig-req'));
            if (entry.required) entry.setAttribute('data-orig-req', '1');

            const sync = function () {
                const vals: string[] = [];
                wrap.querySelectorAll<HTMLElement>('.sky-form-tag-text').forEach(function (t) {
                    const v = (t.textContent || '').trim();
                    if (v) vals.push(v);
                });
                hidden.value = vals.join(', ');
                if (mustFill || entry.hasAttribute('data-orig-req')) {
                    entry.required = vals.length === 0;
                }
                hidden.dispatchEvent(new Event('change', { bubbles: true }));
            };

            const addChip = function (raw: string) {
                raw.split(/[,，]/).forEach(function (part) {
                    const v = part.trim();
                    if (!v) return;
                    const exists = Array.from(wrap.querySelectorAll<HTMLElement>('.sky-form-tag-text'))
                        .some(function (el) { return (el.textContent || '').trim() === v; });
                    if (exists) return;
                    const chip = document.createElement('span');
                    chip.className = 'sky-form-tag-chip';
                    const txt = document.createElement('span');
                    txt.className = 'sky-form-tag-text';
                    txt.textContent = v;
                    const rm = document.createElement('button');
                    rm.type = 'button';
                    rm.className = 'sky-form-tag-x';
                    rm.setAttribute('aria-label', (wrap.dataset.removeLabel || '移除 {name}').replace('{name}', () => v));
                    rm.textContent = '×';
                    chip.appendChild(txt);
                    chip.appendChild(rm);
                    wrap.insertBefore(chip, entry);
                });
                sync();
            };

            if (hidden.value.trim()) {
                const init = hidden.value;
                hidden.value = '';
                addChip(init);
            }

            entry.addEventListener('keydown', function (e: KeyboardEvent) {
                if ((e.key === 'Enter' || e.key === ',') && entry.value.trim()) {
                    e.preventDefault();
                    addChip(entry.value);
                    entry.value = '';
                } else if (e.key === 'Backspace' && !entry.value) {
                    const chips = wrap.querySelectorAll<HTMLElement>('.sky-form-tag-chip');
                    if (chips.length) {
                        chips[chips.length - 1].remove();
                        sync();
                    }
                }
            });

            entry.addEventListener('blur', function () {
                if (entry.value.trim()) {
                    addChip(entry.value);
                    entry.value = '';
                }
            });

            wrap.addEventListener('click', function (e: MouseEvent) {
                const t = e.target as HTMLElement | null;
                if (t && t.classList.contains('sky-form-tag-x')) {
                    const chip = t.closest('.sky-form-tag-chip');
                    if (chip) {
                        chip.remove();
                        sync();
                    }
                } else if (t === wrap) {
                    entry.focus();
                }
            });
        });
    }
