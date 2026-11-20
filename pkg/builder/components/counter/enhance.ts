    // ---------- 计数器：视口进入时从 start 递增到 end ----------
    function initCounters() {
        var els = document.querySelectorAll<HTMLElement>('[data-counter]');
        if (!els.length) return;
        els.forEach(function (el) {
            var start = parseFloat(el.dataset.start || '0');
            var end = parseFloat(el.dataset.end || '0');
            var decimals = parseInt(el.dataset.decimals || '0', 10);
            var duration = parseFloat(el.dataset.duration || '2') * 1000;
            // const 保留判空窄化：animate/step 两层闭包仍读同一个 value。
            const value = el.querySelector<HTMLElement>('.sky-counter-value');
            if (!value) return;
            var done = false;
            // 用箭头函数：函数声明会丢失外层对 value 的判空窄化。
            const animate = () => {
                var t0: number | null = null;
                const step = (ts: number) => {
                    if (!t0) t0 = ts;
                    var p = Math.min((ts - t0) / duration, 1);
                    // easeOutCubic。
                    var eased = 1 - Math.pow(1 - p, 3);
                    value.textContent = (start + (end - start) * eased).toFixed(decimals);
                    if (p < 1) requestAnimationFrame(step);
                };
                requestAnimationFrame(step);
            };
            if ('IntersectionObserver' in window) {
                var io = new IntersectionObserver(function (entries) {
                    entries.forEach(function (e) {
                        if (e.isIntersecting && !done) { done = true; animate(); io.disconnect(); }
                    });
                }, { threshold: 0.3 });
                io.observe(el);
            } else {
                animate();
            }
        });
    }

