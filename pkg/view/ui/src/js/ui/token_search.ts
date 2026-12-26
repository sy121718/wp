/* ui/token_search.ts — 范围胶囊搜索（status:active 胶囊 + 退格两段防误删）与幽灵补全。 */
(function (global: WBUIGlobalHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-ui')?.dataset;

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;

    function initTokenSearch(scope: ParentNode): void {
        WBUI.each(WBUI.$$('[data-wb-token-search]', scope), function (host) {
            if (!WBUI.markOnce(host, 'TokenSearch')) return;
            const rawChips = host.querySelector<HTMLElement>('.wb-tok-chips');
            const rawInput = host.querySelector<HTMLInputElement>('.wb-tok-input');
            if (!rawChips || !rawInput) return;
            const chipsEl: HTMLElement = rawChips;
            const inputEl: HTMLInputElement = rawInput;
            const hiddenEl = host.querySelector<HTMLInputElement>('.wb-tok-hidden');

            function syncHidden(emitEvent: boolean): void {
                var tokens: string[] = [];
                chipsEl.querySelectorAll<HTMLElement>('.wb-tok-chip').forEach(function (c) {
                    var tok = c.getAttribute('data-token') || '';
                    if (tok) tokens.push(tok);
                });
                var tail = inputEl.value.trim();
                var full = tokens.concat(tail ? [tail] : []).join(' ');
                if (hiddenEl) hiddenEl.value = full;
                if (emitEvent) {
                    host.dispatchEvent(new CustomEvent('wb:tokenschange', {
                        bubbles: true,
                        detail: { tokens: tokens, text: tail, value: full }
                    }));
                }
            }

            function disarmAll(): void {
                chipsEl.querySelectorAll<HTMLElement>('.wb-tok-chip.is-armed').forEach(function (c) {
                    c.classList.remove('is-armed');
                });
            }

            function addChip(token: string): void {
                var idx = token.indexOf(':');
                if (idx <= 0 || idx >= token.length - 1) return;
                var k = token.slice(0, idx).trim();
                var v = token.slice(idx + 1).trim();
                if (!k || !v) return;

                const chip = document.createElement('span');
                chip.className = 'wb-tok-chip';
                chip.setAttribute('data-token', k + ':' + v);

                var em = document.createElement('em');
                em.textContent = k;
                var valSpan = document.createElement('span');
                valSpan.textContent = v;
                var delBtn = document.createElement('button');
                delBtn.type = 'button';
                delBtn.className = 'wb-tok-x';
                delBtn.setAttribute('aria-label', (uiWords?.uiRemoveNamed || '移除 {name}').replace('{name}', () => String(k + ':' + v)));
                delBtn.textContent = '×';
                delBtn.addEventListener('click', function () {
                    chip.remove();
                    syncHidden(true);
                    inputEl.focus();
                });

                chip.appendChild(em);
                chip.appendChild(valSpan);
                chip.appendChild(delBtn);
                chipsEl.appendChild(chip);
            }

            function consumeTokenFromInput(force: boolean): boolean {
                var raw = inputEl.value;
                var parts = raw.split(/\s+/);
                var consumed = false;
                var keep: string[] = [];
                for (var i = 0; i < parts.length; i++) {
                    var p = parts[i].trim();
                    if (!p) continue;
                    var isLast = i === parts.length - 1;
                    if ((!isLast || force || /\s$/.test(raw)) && /^[a-zA-Z0-9_-]+:\S+$/.test(p)) {
                        addChip(p);
                        consumed = true;
                    } else {
                        keep.push(p);
                    }
                }
                if (consumed) {
                    inputEl.value = keep.join(' ');
                    syncHidden(true);
                }
                return consumed;
            }

            // 回填初始 query 中的 key:value 胶囊。
            if (inputEl.value.trim()) {
                consumeTokenFromInput(true);
            }
            syncHidden(false);

            inputEl.addEventListener('input', function () {
                disarmAll();
                if (!consumeTokenFromInput(false)) {
                    syncHidden(false);
                }
            });

            inputEl.addEventListener('keydown', function (e: KeyboardEvent) {
                if (e.key === 'Enter' || e.key === ' ') {
                    if (consumeTokenFromInput(true)) {
                        e.preventDefault();
                    }
                    return;
                }
                if (e.key === 'Backspace' && inputEl.selectionStart === 0 && inputEl.selectionEnd === 0) {
                    var last = chipsEl.lastElementChild as HTMLElement | null;
                    if (!last) return;
                    e.preventDefault();
                    if (!last.classList.contains('is-armed')) {
                        disarmAll();
                        last.classList.add('is-armed');
                    } else {
                        last.remove();
                        syncHidden(true);
                    }
                    return;
                }
                disarmAll();
            });

            host.addEventListener('click', function (e: MouseEvent) {
                var target = e.target as Element | null;
                if (target && target.closest('.wb-tok-x')) return;
                inputEl.focus();
            });
        });
    }

    function initGhostComplete(scope: ParentNode): void {
        WBUI.each(WBUI.$$<HTMLInputElement>('[data-wb-ghost-complete]', scope), function (inputEl) {
            if (!WBUI.markOnce(inputEl, 'GhostComplete')) return;
            var rawList = inputEl.getAttribute('data-ghost-list') || '';
            var candidates = rawList.split(',').map(function (s) { return s.trim(); }).filter(Boolean);
            if (!candidates.length) return;

            var wrap = inputEl.parentElement;
            if (!wrap) return;
            if (!wrap.classList.contains('wb-ghost-wrap')) {
                wrap.classList.add('wb-ghost-wrap');
            }
            const mirror = document.createElement('span');
            mirror.className = 'wb-ghost-mirror';
            mirror.setAttribute('aria-hidden', 'true');
            const typedSpan = document.createElement('span');
            typedSpan.className = 'wb-ghost-typed';
            const hintSpan = document.createElement('span');
            hintSpan.className = 'wb-ghost-suffix';
            mirror.appendChild(typedSpan);
            mirror.appendChild(hintSpan);
            wrap.insertBefore(mirror, inputEl);

            var matches: string[] = [];
            var matchIdx = 0;
            var dismissed = false;

            function refresh(): void {
                var val = inputEl.value;
                if (!val || dismissed) {
                    matches = [];
                    typedSpan.textContent = '';
                    hintSpan.textContent = '';
                    return;
                }
                var lower = val.toLowerCase();
                matches = candidates.filter(function (c) {
                    return c.toLowerCase().indexOf(lower) === 0 && c !== val;
                });
                if (!matches.length) {
                    typedSpan.textContent = '';
                    hintSpan.textContent = '';
                    return;
                }
                if (matchIdx >= matches.length) matchIdx = 0;
                var picked = matches[matchIdx];
                typedSpan.textContent = val;
                hintSpan.textContent = picked.slice(val.length);
            }

            function accept(): boolean {
                if (!matches.length || dismissed) return false;
                var picked = matches[matchIdx] || '';
                if (!picked) return false;
                inputEl.value = picked;
                matches = [];
                typedSpan.textContent = '';
                hintSpan.textContent = '';
                inputEl.dispatchEvent(new Event('input', { bubbles: true }));
                return true;
            }

            inputEl.addEventListener('input', function () {
                dismissed = false;
                matchIdx = 0;
                refresh();
            });
            inputEl.addEventListener('blur', function () {
                typedSpan.textContent = '';
                hintSpan.textContent = '';
            });
            inputEl.addEventListener('focus', refresh);
            inputEl.addEventListener('keydown', function (e: KeyboardEvent) {
                if (e.key === 'Tab' && matches.length && !dismissed) {
                    e.preventDefault();
                    accept();
                    return;
                }
                if (e.key === 'ArrowRight' && matches.length && !dismissed &&
                    inputEl.selectionStart === inputEl.value.length) {
                    e.preventDefault();
                    accept();
                    return;
                }
                if ((e.key === 'ArrowDown' || e.key === 'ArrowUp') && matches.length > 1) {
                    e.preventDefault();
                    matchIdx = (matchIdx + (e.key === 'ArrowDown' ? 1 : -1) + matches.length) % matches.length;
                    refresh();
                    return;
                }
                if (e.key === 'Escape' && matches.length) {
                    dismissed = true;
                    refresh();
                }
            });
            refresh();
        });
    }

    WBUI.register(function (scope) {
        initTokenSearch(scope);
        initGhostComplete(scope);
    });
})(window as WBUIGlobalHost);
