// matrixdigits 交互增强：多读数切换时按列错峰刷新 5×7 点阵像素。
function initMatrixDigits(): void {
    var els = document.querySelectorAll<HTMLElement>('[data-matrixdigits]');
    if (!els.length) return;

    var font5x7: Record<string, number[]> = {
        ' ': [0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00],
        '0': [0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E],
        '1': [0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E],
        '2': [0x0E, 0x11, 0x01, 0x06, 0x08, 0x10, 0x1F],
        '3': [0x1F, 0x02, 0x04, 0x06, 0x01, 0x11, 0x0E],
        '4': [0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02],
        '5': [0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E],
        '6': [0x06, 0x08, 0x10, 0x1E, 0x11, 0x11, 0x0E],
        '7': [0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08],
        '8': [0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E],
        '9': [0x0E, 0x11, 0x11, 0x0F, 0x01, 0x02, 0x0C],
        'A': [0x0E, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11],
        'B': [0x1E, 0x11, 0x11, 0x1E, 0x11, 0x11, 0x1E],
        'C': [0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E],
        'D': [0x1C, 0x12, 0x11, 0x11, 0x11, 0x12, 0x1C],
        'E': [0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F],
        'F': [0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10],
        'G': [0x0E, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0F],
        'H': [0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11],
        'I': [0x0E, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E],
        'J': [0x07, 0x02, 0x02, 0x02, 0x02, 0x12, 0x0C],
        'K': [0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11],
        'L': [0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F],
        'M': [0x11, 0x1B, 0x15, 0x15, 0x11, 0x11, 0x11],
        'N': [0x11, 0x19, 0x15, 0x13, 0x11, 0x11, 0x11],
        'O': [0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E],
        'P': [0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10],
        'Q': [0x0E, 0x11, 0x11, 0x11, 0x15, 0x12, 0x0D],
        'R': [0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11],
        'S': [0x0F, 0x10, 0x10, 0x0E, 0x01, 0x01, 0x1E],
        'T': [0x1F, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04],
        'U': [0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E],
        'V': [0x11, 0x11, 0x11, 0x11, 0x11, 0x0A, 0x04],
        'W': [0x11, 0x11, 0x11, 0x15, 0x15, 0x1B, 0x11],
        'X': [0x11, 0x11, 0x0A, 0x04, 0x0A, 0x11, 0x11],
        'Y': [0x11, 0x11, 0x0A, 0x04, 0x04, 0x04, 0x04],
        'Z': [0x1F, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1F],
        '.': [0x00, 0x00, 0x00, 0x00, 0x00, 0x0C, 0x0C],
        ':': [0x00, 0x0C, 0x0C, 0x00, 0x0C, 0x0C, 0x00],
        '%': [0x19, 0x19, 0x02, 0x04, 0x08, 0x13, 0x13],
        '+': [0x00, 0x04, 0x04, 0x1F, 0x04, 0x04, 0x00],
        '-': [0x00, 0x00, 0x00, 0x1F, 0x00, 0x00, 0x00],
        '/': [0x01, 0x02, 0x02, 0x04, 0x08, 0x08, 0x10]
    };

    function parseList(raw: string | undefined): string[] {
        if (!raw) return [];
        try {
            var arr: unknown = JSON.parse(raw);
            if (!Array.isArray(arr)) return [];
            var out: string[] = [];
            for (var i = 0; i < arr.length; i++) {
                if (typeof arr[i] === 'string' && arr[i].trim() !== '') {
                    out.push(arr[i].toUpperCase());
                }
            }
            return out;
        } catch {
            return [];
        }
    }

    els.forEach(function (el) {
        if (el.dataset.matrixBound === '1') return;
        el.dataset.matrixBound = '1';

        const rawScreen = el.querySelector<HTMLElement>('.sky-md-screen');
        const mode = el.dataset.mdMode === 'splitflap' ? 'splitflap' : 'led';
        const rawGrid = el.querySelector<HTMLElement>(mode === 'splitflap' ? '.sky-md-flaps' : '.sky-md-grid');
        if (!rawScreen || !rawGrid) return;
        const screenEl: HTMLElement = rawScreen;
        const gridEl: HTMLElement = rawGrid;

        var isClock = el.dataset.mdSource === 'clock';
        var readings = parseList(el.dataset.readings);
        if (!isClock && readings.length <= 1) return;

        var interval = Math.max(1000, Math.min(15000, parseInt(el.dataset.interval || '2800', 10) || 2800));
        var autoPlay = el.dataset.autoplay === '1';
        var pagers = el.querySelectorAll<HTMLButtonElement>('.sky-md-pager');
        var cur = 0;
        var timerId = 0;
        var visible = false;
        var mq = skyReducedMotion();
        var reducedMotion = !!(mq && mq.matches);

        function makeFlap(ch: string, idx: number): HTMLElement {
            var span = document.createElement('span');
            span.className = 'sky-md-flap';
            span.style.setProperty('--flap-i', String(idx));
            var top = document.createElement('span');
            top.className = 'sky-md-flap-half sky-md-flap-top';
            var topB = document.createElement('b');
            topB.textContent = ch;
            top.appendChild(topB);
            var bot = document.createElement('span');
            bot.className = 'sky-md-flap-half sky-md-flap-bot';
            var botB = document.createElement('b');
            botB.textContent = ch;
            bot.appendChild(botB);
            span.appendChild(top);
            span.appendChild(bot);
            return span;
        }

        function renderFlaps(text: string): void {
            screenEl.setAttribute('aria-label', text);
            var chars = Array.from(text);
            var existing = gridEl.querySelectorAll<HTMLElement>('.sky-md-flap');
            if (existing.length !== chars.length) {
                var frag = document.createDocumentFragment();
                for (var i = 0; i < chars.length; i++) {
                    frag.appendChild(makeFlap(chars[i], i));
                }
                gridEl.textContent = '';
                gridEl.appendChild(frag);
                existing = gridEl.querySelectorAll<HTMLElement>('.sky-md-flap');
            }
            for (var c = 0; c < chars.length; c++) {
                (function (flap, nextCh, idx) {
                    const topB = flap.querySelector('.sky-md-flap-top b');
                    const botB = flap.querySelector('.sky-md-flap-bot b');
                    if (!topB || !botB || topB.textContent === nextCh) return;
                    if (reducedMotion) {
                        topB.textContent = nextCh;
                        botB.textContent = nextCh;
                        return;
                    }
                    window.setTimeout(function () {
                        flap.classList.remove('is-flipping');
                        void flap.offsetWidth;
                        flap.classList.add('is-flipping');
                        window.setTimeout(function () {
                            topB.textContent = nextCh;
                            botB.textContent = nextCh;
                        }, 180);
                    }, idx * 35);
                })(existing[c], chars[c], c);
            }
        }

        function renderText(text: string): void {
            if (mode === 'splitflap') {
                renderFlaps(text);
                return;
            }
            screenEl.setAttribute('aria-label', text);
            var chars = Array.from(text);
            var existing = gridEl.querySelectorAll<HTMLElement>('.sky-md-char');

            if (existing.length === chars.length) {
                for (var c = 0; c < chars.length; c++) {
                    var rows = font5x7[chars[c]] || font5x7[' '];
                    var dots = existing[c].children;
                    for (var r = 0; r < 7; r++) {
                        var bits = rows[r] || 0;
                        for (var k = 0; k < 5; k++) {
                            var dot = dots[r * 5 + k];
                            if (dot) dot.classList.toggle('is-on', (bits & (1 << (4 - k))) !== 0);
                        }
                    }
                }
                return;
            }

            var frag = document.createDocumentFragment();
            for (var ci = 0; ci < chars.length; ci++) {
                var chRows = font5x7[chars[ci]] || font5x7[' '];
                var charSpan = document.createElement('span');
                charSpan.className = 'sky-md-char';
                for (var ri = 0; ri < 7; ri++) {
                    var b = chRows[ri] || 0;
                    for (var ki = 0; ki < 5; ki++) {
                        var d = document.createElement('span');
                        d.className = 'sky-md-dot' + ((b & (1 << (4 - ki))) !== 0 ? ' is-on' : '');
                        charSpan.appendChild(d);
                    }
                }
                frag.appendChild(charSpan);
            }
            gridEl.textContent = '';
            gridEl.appendChild(frag);
        }

        function go(nextIdx: number): void {
            cur = ((nextIdx % readings.length) + readings.length) % readings.length;
            renderText(readings[cur]);
            pagers.forEach(function (btn, idx) {
                var on = idx === cur;
                btn.classList.toggle('is-active', on);
                btn.setAttribute('aria-pressed', on ? 'true' : 'false');
            });
        }

        function stopTimer(): void {
            if (timerId) {
                window.clearInterval(timerId);
                timerId = 0;
            }
        }

        function formatNow(): string {
            var fmt = el.dataset.mdFmt || '';
            var tz = (el.dataset.mdTz || '').trim();
            var opts: Intl.DateTimeFormatOptions = {
                hour: '2-digit',
                minute: '2-digit',
                hour12: false
            };
            if (fmt !== 'hhmm') opts.second = '2-digit';
            if (tz) opts.timeZone = tz;
            try {
                var parts = new Intl.DateTimeFormat('en-GB', opts).formatToParts(new Date());
                var map: Record<string, string> = {};
                for (var i = 0; i < parts.length; i++) map[parts[i].type] = parts[i].value;
                var hh = map.hour === '24' ? '00' : (map.hour || '00');
                var mm = map.minute || '00';
                return fmt === 'hhmm' ? (hh + ':' + mm) : (hh + ':' + mm + ':' + (map.second || '00'));
            } catch {
                var d = new Date();
                var p = (n: number) => (n < 10 ? '0' + n : String(n));
                return fmt === 'hhmm' ? (p(d.getHours()) + ':' + p(d.getMinutes())) : (p(d.getHours()) + ':' + p(d.getMinutes()) + ':' + p(d.getSeconds()));
            }
        }

        function startTimer(): void {
            stopTimer();
            if (isClock) {
                if (!visible || document.hidden) return;
                renderText(formatNow());
                timerId = window.setInterval(function () {
                    if (!el.isConnected) {
                        stopTimer();
                        return;
                    }
                    renderText(formatNow());
                }, 1000);
                return;
            }
            if (!autoPlay || !visible || document.hidden) return;
            timerId = window.setInterval(function () {
                if (!el.isConnected) {
                    stopTimer();
                    return;
                }
                go(cur + 1);
            }, interval);
        }

        document.addEventListener('visibilitychange', function () {
            if (document.hidden) stopTimer();
            else startTimer();
        });

        if (!isClock) {
            screenEl.addEventListener('click', function () {
                go(cur + 1);
                startTimer();
            });
        }

        pagers.forEach(function (btn) {
            btn.addEventListener('click', function () {
                var idx = parseInt(btn.dataset.mdIdx || '0', 10) || 0;
                go(idx);
                startTimer();
            });
        });

        skyTrackViewport(el, inView => {
            visible = inView;
            if (visible) startTimer();
            else stopTimer();
        });
    });
}
