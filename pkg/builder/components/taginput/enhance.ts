    // ---------- 标签输入：回车新增，× 删除，同步隐藏 input ----------
    function initTagInputs() {
        var els = document.querySelectorAll<HTMLElement>('[data-tag-input]');
        if (!els.length) return;
        els.forEach(function (el) {
            if (el.dataset.tiBound === '1') return;
            el.dataset.tiBound = '1';
            const input = el.querySelector<HTMLInputElement>('.sky-ti-input');
            if (!input) return;
            var sync = function () {
                var hidden = el.querySelector<HTMLInputElement>('input[type="hidden"]');
                if (!hidden) return;
                var vals: string[] = [];
                el.querySelectorAll<HTMLElement>('.sky-ti-text').forEach(function (t) {
                    vals.push((t.textContent || '').trim());
                });
                hidden.value = vals.join(',');
            };
            var addTag = function (text: string) {
                var v = text.trim();
                if (!v) return;
                var tag = document.createElement('span');
                tag.className = 'sky-ti-tag';
                var txt = document.createElement('span');
                txt.className = 'sky-ti-text';
                txt.textContent = v;
                var btn = document.createElement('button');
                btn.type = 'button';
                btn.className = 'sky-ti-x';
                btn.setAttribute('aria-label', '移除 ' + v);
                btn.textContent = '×';
                tag.appendChild(txt);
                tag.appendChild(btn);
                el.insertBefore(tag, input);
                sync();
            };
            input.addEventListener('keydown', function (e: KeyboardEvent) {
                if (e.key === 'Enter' && input.value.trim()) {
                    e.preventDefault();
                    addTag(input.value);
                    input.value = '';
                } else if (e.key === 'Backspace' && !input.value) {
                    // 输入框为空时退格删最后一个标签，是这类控件的惯例。
                    var tags = el.querySelectorAll<HTMLElement>('.sky-ti-tag');
                    if (tags.length) { tags[tags.length - 1].remove(); sync(); }
                }
            });
            el.addEventListener('click', function (e) {
                var t = e.target as HTMLElement;
                if (t.classList.contains('sky-ti-x')) {
                    var tag = t.closest('.sky-ti-tag');
                    if (tag) { tag.remove(); sync(); }
                }
            });
        });
    }
