    // ---------- 计数器：视口进入时从 start 递增到 end（含里程表滚轮模式） ----------
    function initCounters() {
        var els = document.querySelectorAll<HTMLElement>('[data-counter]');
        if (!els.length) return;
        function fmtVal(num: number, decimals: number, thousands: boolean): string {
            var raw = num.toFixed(decimals);
            if (!thousands) return raw;
            var parts = raw.split('.');
            parts[0] = parts[0].replace(/\B(?=(\d{3})+(?!\d))/g, ',');
            return parts.join('.');
        }
        var reduced = typeof window.matchMedia === 'function' &&
            window.matchMedia('(prefers-reduced-motion: reduce)').matches;

        els.forEach(function (el) {
            if (el.dataset.counterBound === '1') return;
            el.dataset.counterBound = '1';
            var start = parseFloat(el.dataset.start || '0');
            var end = parseFloat(el.dataset.end || '0');
            var decimals = parseInt(el.dataset.decimals || '0', 10);
            var duration = parseFloat(el.dataset.duration || '2') * 1000;
            var thousands = el.dataset.thousands === '1';
            var odometer = el.dataset.odometer === '1';
            // const 保留判空窄化：animate/step 两层闭包仍读同一个 value。
            const value = el.querySelector<HTMLElement>('.sky-counter-value');
            if (!value) return;
            var done = false;

            const animateOdometer = () => {
                var targetStr = fmtVal(end, decimals, thousands);
                if (reduced) {
                    value.textContent = targetStr;
                    return;
                }
                var tracks: Array<{ track: HTMLElement; targetDigit: number }> = [];
                var frag = document.createDocumentFragment();
                var durMs = Math.max(400, Math.min(2400, Math.round(duration * 0.6)));
                var digitIdx = 0;

                for (var i = 0; i < targetStr.length; i++) {
                    var ch = targetStr.charAt(i);
                    if (ch >= '0' && ch <= '9') {
                        var col = document.createElement('span');
                        col.className = 'sky-odo-col';
                        var track = document.createElement('span');
                        track.className = 'sky-odo-track';
                        track.style.setProperty('--odo-dur', durMs + 'ms');
                        track.style.setProperty('--odo-delay', (digitIdx * 55) + 'ms');
                        digitIdx++;
                        for (var d = 0; d <= 9; d++) {
                            var cell = document.createElement('span');
                            cell.textContent = String(d);
                            track.appendChild(cell);
                        }
                        col.appendChild(track);
                        frag.appendChild(col);
                        tracks.push({ track: track, targetDigit: parseInt(ch, 10) });
                    } else {
                        var sep = document.createElement('span');
                        sep.className = 'sky-odo-sep';
                        sep.textContent = ch;
                        frag.appendChild(sep);
                    }
                }
                value.textContent = '';
                value.appendChild(frag);
                requestAnimationFrame(function () {
                    tracks.forEach(function (item) {
                        item.track.style.setProperty('--odo-y', '-' + (item.targetDigit * 1.2) + 'em');
                    });
                });
            };

            const animate = () => {
                if (odometer) {
                    animateOdometer();
                    return;
                }
                if (reduced) {
                    value.textContent = fmtVal(end, decimals, thousands);
                    return;
                }
                var t0: number | null = null;
                const step = (ts: number) => {
                    if (!t0) t0 = ts;
                    var p = Math.min((ts - t0) / duration, 1);
                    // easeOutCubic。
                    var eased = 1 - Math.pow(1 - p, 3);
                    value.textContent = fmtVal(start + (end - start) * eased, decimals, thousands);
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
