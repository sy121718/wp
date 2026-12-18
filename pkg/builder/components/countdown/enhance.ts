    // ---------- 倒计时：data-countdown 按 data-target 计算剩余时间 ----------
    function initCountdowns() {
        var els = document.querySelectorAll<HTMLElement>('[data-countdown]');
        if (!els.length) return;
        els.forEach(function (el) {
            if (el.dataset.cdBound === '1') return;
            el.dataset.cdBound = '1';
            // 缺失时沿用原语义：new Date(null) 等价于 1970（数字 0）。
            var targetAttr = el.getAttribute('data-target');
            var target = new Date(targetAttr === null ? 0 : targetAttr).getTime();
            if (isNaN(target)) return;
            // 服务端输出的是 "1"/"0"（见 countdown/jet.go ShowDaysData），
            // 这里原判 === 'true' 永不成立，ShowDays 一直等价于关闭。
            var showDaysAttr = el.getAttribute('data-show-days');
            var showDays = showDaysAttr === '1' || showDaysAttr === 'true';
            var flipMode = el.getAttribute('data-flip') === '1';
            var reduced = typeof window.matchMedia === 'function' &&
                window.matchMedia('(prefers-reduced-motion: reduce)').matches;
            var nums = el.querySelectorAll<HTMLElement>('.cd-num');
            if (!nums.length) return;
            var hasExpiredEl = !!el.querySelector('.cd-expired');
            var firstPaint = true;
            function pad(n: number) { return n < 10 ? '0' + n : '' + n; }
            function units(ms: number): number[] {
                var s = Math.max(0, Math.floor(ms / 1000));
                var d = Math.floor(s / 86400);
                var h = Math.floor((s % 86400) / 3600);
                var m = Math.floor((s % 3600) / 60);
                var sec = s % 60;
                return showDays ? [d, h, m, sec] : [d * 24 + h, m, sec];
            }
            var cdTimer: ReturnType<typeof setInterval> | null = null;
            function tick() {
                if (!el.isConnected) {
                    if (cdTimer) { clearInterval(cdTimer); cdTimer = null; }
                    return;
                }
                if (document.hidden) return;
                var diff = target - Date.now();
                var u = units(diff);
                for (var i = 0; i < nums.length && i < u.length; i++) {
                    var nextText = pad(u[i]);
                    if (nums[i].textContent !== nextText) {
                        nums[i].textContent = nextText;
                        if (flipMode && !firstPaint && !reduced) {
                            nums[i].classList.remove('is-flipping');
                            void nums[i].offsetWidth;
                            nums[i].classList.add('is-flipping');
                        }
                    }
                }
                firstPaint = false;
                if (hasExpiredEl) {
                    if (diff <= 0) el.setAttribute('data-cd-expired', '1');
                    else el.removeAttribute('data-cd-expired');
                }
            }
            tick();
            el.setAttribute('data-cd-ready', '1');
            cdTimer = setInterval(tick, 1000);
            document.addEventListener('visibilitychange', function () {
                if (!el.isConnected) {
                    if (cdTimer) { clearInterval(cdTimer); cdTimer = null; }
                    return;
                }
                if (!document.hidden) tick();
            });
        });
    }

