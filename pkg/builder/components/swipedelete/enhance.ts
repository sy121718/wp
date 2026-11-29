    // ---------- 滑动删除：左滑露出删除，滑过阈值即删除 ----------
    function initSwipeDeletes() {
        var els = document.querySelectorAll<HTMLElement>('[data-swipe-delete]');
        if (!els.length) return;
        els.forEach(function (el) {
            if (el.dataset.sdBound === '1') return;
            el.dataset.sdBound = '1';
            var rows = el.querySelectorAll<HTMLElement>('.sky-sd-item');
            var removeRow = function (row: HTMLElement) {
                row.classList.add('is-removing');
                window.setTimeout(function () {
                    if (row.parentNode) row.parentNode.removeChild(row);
                    el.dispatchEvent(new CustomEvent('sky:rowremoved', { bubbles: true, detail: { value: row.dataset.value } }));
                }, 220);
            };
            rows.forEach(function (row: HTMLElement) {
                var startX = 0;
                var dx = 0;
                var dragging = false;
                row.addEventListener('pointerdown', function (e: PointerEvent) {
                    if ((e.target as HTMLElement).closest('.sky-sd-del')) return;
                    startX = e.clientX;
                    dx = 0;
                    dragging = true;
                    row.classList.add('is-swiping');
                });
                row.addEventListener('pointermove', function (e: PointerEvent) {
                    if (!dragging) return;
                    dx = e.clientX - startX;
                    // 只允许左滑，最多 -96px。
                    var off = Math.max(-96, Math.min(0, dx));
                    row.style.setProperty('--sky-sd-off', off + 'px');
                });
                var end = function () {
                    if (!dragging) return;
                    dragging = false;
                    row.classList.remove('is-swiping');
                    if (dx < -72) {
                        removeRow(row);
                        return;
                    }
                    // 未过阈值：弹回。
                    row.style.setProperty('--sky-sd-off', '0px');
                    row.classList.toggle('is-open', dx < -32);
                };
                row.addEventListener('pointerup', end);
                row.addEventListener('pointercancel', end);
                var del = row.querySelector<HTMLElement>('.sky-sd-del');
                if (del) del.addEventListener('click', function () { removeRow(row); });
                row.addEventListener('keydown', function (e: KeyboardEvent) {
                    if (e.key === 'Delete' || e.key === 'Backspace') { removeRow(row); e.preventDefault(); }
                });
            });
        });
    }
