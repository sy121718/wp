// reaction 交互增强：点击胶囊叠加回应数、呈现连击倍率徽章与确定性散开粒子。
function initReaction(): void {
    var roots = document.querySelectorAll<HTMLElement>('[data-reaction]');
    if (!roots.length) return;

    var reduced = typeof window.matchMedia === 'function' &&
        window.matchMedia('(prefers-reduced-motion: reduce)').matches;

    // 预置 6 组散射轨道（dx, dy, rotate），避免无谓波动。
    var orbits: Array<[number, number, number]> = [
        [-22, -44, -18],
        [20, -48, 16],
        [0, -54, 6],
        [-30, -34, -24],
        [28, -36, 22],
        [8, -42, -10]
    ];

    roots.forEach(function (el) {
        if (el.dataset.reactionBound === '1') return;
        el.dataset.reactionBound = '1';

        var maxCombo = Math.max(1, Math.min(99, parseInt(el.dataset.maxCombo || '20', 10) || 20));
        const totalEl = el.querySelector<HTMLElement>('.sky-react-total-num');
        var pills = el.querySelectorAll<HTMLButtonElement>('.sky-react-pill');
        var burstSeq = 0;

        pills.forEach(function (pill) {
            var count = Math.max(0, parseInt(pill.dataset.count || '0', 10) || 0);
            var added = 0;
            var combo = 0;
            var comboTimer = 0;
            var emoji = pill.dataset.emoji || '👍';
            const countEl = pill.querySelector<HTMLElement>('.sky-react-count');
            const comboEl = pill.querySelector<HTMLElement>('.sky-react-combo');

            function spawnBursts(): void {
                if (reduced) return;
                for (var i = 0; i < 2; i++) {
                    var idx = (burstSeq + i * 2) % orbits.length;
                    var orb = orbits[idx];
                    const dot = document.createElement('span');
                    dot.className = 'sky-react-burst';
                    dot.setAttribute('aria-hidden', 'true');
                    dot.textContent = emoji;
                    dot.style.setProperty('--rx', orb[0] + 'px');
                    dot.style.setProperty('--ry', orb[1] + 'px');
                    dot.style.setProperty('--rr', orb[2] + 'deg');
                    pill.appendChild(dot);
                    window.setTimeout(function () {
                        if (dot.parentNode) dot.parentNode.removeChild(dot);
                    }, 680);
                }
                burstSeq++;
            }

            pill.addEventListener('click', function () {
                if (added >= maxCombo) return;
                added++;
                count++;
                combo++;

                if (countEl) countEl.textContent = String(count);
                if (totalEl) {
                    var curTotal = parseInt(totalEl.textContent || '0', 10) || 0;
                    totalEl.textContent = String(curTotal + 1);
                }

                pill.classList.add('is-active');
                pill.setAttribute('aria-pressed', 'true');

                if (!reduced) {
                    pill.classList.remove('is-pop');
                    void pill.offsetWidth;
                    pill.classList.add('is-pop');
                }

                if (comboEl) {
                    if (combo >= 2) {
                        comboEl.textContent = '×' + combo;
                        comboEl.classList.add('is-show');
                    }
                    if (comboTimer) window.clearTimeout(comboTimer);
                    comboTimer = window.setTimeout(function () {
                        combo = 0;
                        comboEl.classList.remove('is-show');
                    }, 1200);
                }

                spawnBursts();

                el.dispatchEvent(new CustomEvent('sky:reaction', {
                    bubbles: true,
                    detail: { emoji: emoji, count: count, combo: combo }
                }));
            });
        });
    });
}
