// balancepoll 交互增强：双选项投票后以自包含阻尼弹簧驱动横梁倾角。
function initBalancePoll(): void {
    var roots = document.querySelectorAll<HTMLElement>('[data-balancepoll]');
    if (!roots.length) return;

    var reduced = typeof window.matchMedia === 'function' &&
        window.matchMedia('(prefers-reduced-motion: reduce)').matches;

    roots.forEach(function (el) {
        if (el.dataset.balancepollBound === '1') return;
        el.dataset.balancepollBound = '1';

        const leftBtn = el.querySelector<HTMLButtonElement>('[data-side="left"]');
        const rightBtn = el.querySelector<HTMLButtonElement>('[data-side="right"]');
        const leftPctEl = el.querySelector<HTMLElement>('[data-pct="left"]');
        const rightPctEl = el.querySelector<HTMLElement>('[data-pct="right"]');
        const leftVotesEl = el.querySelector<HTMLElement>('[data-votes="left"]');
        const rightVotesEl = el.querySelector<HTMLElement>('[data-votes="right"]');
        const leftWeightsEl = el.querySelector<HTMLElement>('[data-side-weights="left"]');
        const rightWeightsEl = el.querySelector<HTMLElement>('[data-side-weights="right"]');

        var leftVotes = Math.max(0, parseInt(el.dataset.leftVotes || '0', 10) || 0);
        var rightVotes = Math.max(0, parseInt(el.dataset.rightVotes || '0', 10) || 0);
        var leftAdded = 0;
        var rightAdded = 0;

        function targetAngleDeg(): number {
            var total = leftVotes + rightVotes;
            if (total <= 0) return 0;
            var angle = ((rightVotes - leftVotes) / total) * 16;
            if (angle > 14) return 14;
            if (angle < -14) return -14;
            return angle;
        }

        // 自包含 240Hz 子步阻尼弹簧，避免静态发布页强依赖外置运行时。
        var curAngle = targetAngleDeg();
        var vel = 0;
        var goalAngle = curAngle;
        var rafId = 0;
        var lastTs = 0;
        var omega = (2 * Math.PI) / 0.44;
        var zeta = 0.62;

        function applyAngle(deg: number): void {
            el.style.setProperty('--bp-angle', deg.toFixed(3) + 'deg');
        }

        function stepSpring(ts: number): void {
            if (!lastTs) lastTs = ts;
            var dt = Math.min(0.064, Math.max(0.001, (ts - lastTs) / 1000));
            lastTs = ts;

            var sub = Math.max(1, Math.ceil(dt * 240));
            var h = dt / sub;
            for (var i = 0; i < sub; i++) {
                var acc = -omega * omega * (curAngle - goalAngle) - 2 * zeta * omega * vel;
                vel += acc * h;
                curAngle += vel * h;
            }
            applyAngle(curAngle);

            if (Math.abs(curAngle - goalAngle) < 0.015 && Math.abs(vel) < 0.05) {
                curAngle = goalAngle;
                vel = 0;
                rafId = 0;
                lastTs = 0;
                applyAngle(curAngle);
                return;
            }
            rafId = window.requestAnimationFrame(stepSpring);
        }

        function animateTo(nextGoal: number): void {
            goalAngle = nextGoal;
            if (reduced) {
                curAngle = goalAngle;
                vel = 0;
                applyAngle(curAngle);
                return;
            }
            if (!rafId) {
                lastTs = 0;
                rafId = window.requestAnimationFrame(stepSpring);
            }
        }

        function syncWeights(box: HTMLElement | null, pct: number, side: 'left' | 'right'): void {
            if (!box) return;
            var want = Math.max(1, Math.min(5, Math.round(pct / 20)));
            var cur = box.children.length;
            if (cur === want) return;
            while (box.children.length > want && box.lastElementChild) {
                box.removeChild(box.lastElementChild);
            }
            while (box.children.length < want) {
                var bar = document.createElement('span');
                bar.className = 'sky-bp-weight sky-bp-weight-' + side;
                box.appendChild(bar);
            }
        }

        function updateUI(activeSide: 'left' | 'right'): void {
            var total = leftVotes + rightVotes;
            var lp = total > 0 ? Math.round((leftVotes * 100) / total) : 50;
            var rp = 100 - lp;

            el.style.setProperty('--bp-left-pct', lp + '%');
            if (leftPctEl) leftPctEl.textContent = lp + '%';
            if (rightPctEl) rightPctEl.textContent = rp + '%';
            if (leftVotesEl) leftVotesEl.textContent = String(leftVotes);
            if (rightVotesEl) rightVotesEl.textContent = String(rightVotes);

            syncWeights(leftWeightsEl, lp, 'left');
            syncWeights(rightWeightsEl, rp, 'right');

            if (leftBtn) {
                var isLeft = activeSide === 'left';
                leftBtn.classList.toggle('is-voted', isLeft);
                leftBtn.setAttribute('aria-pressed', isLeft ? 'true' : 'false');
            }
            if (rightBtn) {
                var isRight = activeSide === 'right';
                rightBtn.classList.toggle('is-voted', isRight);
                rightBtn.setAttribute('aria-pressed', isRight ? 'true' : 'false');
            }

            // 投票瞬时给对应方向施加微小角速度脉冲，体现砝码落盘手感。
            if (!reduced) {
                vel += activeSide === 'left' ? -18 : 18;
            }
            animateTo(targetAngleDeg());

            el.dispatchEvent(new CustomEvent('sky:poll', {
                bubbles: true,
                detail: { side: activeSide, leftVotes: leftVotes, rightVotes: rightVotes, leftPct: lp, rightPct: rp }
            }));
        }

        if (leftBtn) {
            leftBtn.addEventListener('click', function () {
                if (leftAdded >= 20) return;
                leftAdded++;
                leftVotes++;
                updateUI('left');
            });
        }
        if (rightBtn) {
            rightBtn.addEventListener('click', function () {
                if (rightAdded >= 20) return;
                rightAdded++;
                rightVotes++;
                updateUI('right');
            });
        }
    });
}
