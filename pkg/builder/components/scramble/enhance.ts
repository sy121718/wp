// scramble 交互增强：视口触发字符逐个落定解码，不可见时自动暂停轮播。
function initScramble(): void {
    var els = document.querySelectorAll<HTMLElement>('[data-scramble]');
    if (!els.length) return;

    var asciiPool = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789#$%&*+';
    var widePool = '◇◆◈◎△▽□■※✦✧';
    var mq = skyReducedMotion();
    var reduced = !!(mq && mq.matches);

    function parsePhrases(raw: string | undefined): string[] {
        if (!raw) return [];
        try {
            var parsed: unknown = JSON.parse(raw);
            if (!Array.isArray(parsed)) return [];
            var out: string[] = [];
            for (var i = 0; i < parsed.length; i++) {
                if (typeof parsed[i] === 'string' && parsed[i].trim() !== '') {
                    out.push(parsed[i]);
                }
            }
            return out;
        } catch {
            return [];
        }
    }

    function glyphFor(ch: string, seed: number): string {
        if (ch === ' ' || ch === '\t') return ch;
        var code = ch.charCodeAt(0);
        if (code <= 127) {
            return asciiPool.charAt(seed % asciiPool.length);
        }
        return widePool.charAt(seed % widePool.length);
    }

    els.forEach(function (el) {
        if (el.dataset.scrambleBound === '1') return;
        el.dataset.scrambleBound = '1';

        const rawTextEl = el.querySelector<HTMLElement>('.sky-scr-text');
        if (!rawTextEl) return;
        const textEl: HTMLElement = rawTextEl;

        var phrases = parsePhrases(el.dataset.phrases);
        if (!phrases.length) {
            var fallback = (textEl.textContent || '').trim();
            if (!fallback) return;
            phrases = [fallback];
        }
        var speed = Math.max(200, Math.min(4000, parseInt(el.dataset.speed || '700', 10) || 700));
        var interval = Math.max(800, Math.min(15000, parseInt(el.dataset.interval || '2800', 10) || 2800));
        var loop = el.dataset.loop === '1';
        var mode = el.dataset.scrambleMode || 'scramble';

        var idx = 0;
        var rafId = 0;
        var timerId = 0;
        var swapId = 0;
        var visible = false;
        var hasPlayedOnce = false;
        var tick = 0;

        function clearRun(): void {
            if (rafId) {
                window.cancelAnimationFrame(rafId);
                rafId = 0;
            }
            if (swapId) {
                window.clearTimeout(swapId);
                swapId = 0;
            }
        }

        function clearTimer(): void {
            if (timerId) {
                window.clearTimeout(timerId);
                timerId = 0;
            }
        }

        function scheduleNext(): void {
            clearTimer();
            if (!visible || document.hidden || phrases.length <= 1) return;
            if (!loop && idx >= phrases.length - 1) return;
            timerId = window.setTimeout(function () {
                idx = (idx + 1) % phrases.length;
                playPhrase(phrases[idx]);
            }, interval);
        }

        function playPhrase(target: string): void {
            clearRun();
            clearTimer();
            if (reduced) {
                textEl.textContent = target;
                scheduleNext();
                return;
            }
            if (mode === 'roll' || mode === 'fade') {
                if (textEl.textContent === target && !hasPlayedOnce) {
                    scheduleNext();
                    return;
                }
                var outCls = mode === 'roll' ? 'is-roll-out' : 'is-fade-out';
                textEl.classList.add(outCls);
                swapId = window.setTimeout(function () {
                    textEl.classList.remove(outCls);
                    textEl.textContent = target;
                    if (mode === 'roll') {
                        textEl.classList.add('is-roll-in');
                        void textEl.offsetWidth;
                        textEl.classList.remove('is-roll-in');
                    }
                    swapId = 0;
                    scheduleNext();
                }, 220);
                return;
            }
            var chars = Array.from(target);

            var t0 = 0;
            var lastSwap = 0;

            const step = (ts: number) => {
                if (!t0) t0 = ts;
                var elapsed = ts - t0;
                var progress = Math.min(1, elapsed / speed);
                var locked = Math.floor(progress * chars.length);

                if (progress >= 1) {
                    textEl.textContent = target;
                    rafId = 0;
                    scheduleNext();
                    return;
                }

                // 每 ~36ms 刷新一次未锁定乱码位，避免 120Hz 过高闪频。
                if (!lastSwap || ts - lastSwap >= 36) {
                    lastSwap = ts;
                    tick++;
                    var frag = document.createDocumentFragment();
                    if (locked > 0) {
                        frag.appendChild(document.createTextNode(chars.slice(0, locked).join('')));
                    }
                    var span = document.createElement('span');
                    span.className = 'sky-scr-glyph';
                    var rest = '';
                    // 仅向后揭示 2~3 个正在解码中的占位字符，保持句长收敛。
                    var tailEnd = Math.min(chars.length, locked + 3);
                    for (var i = locked; i < tailEnd; i++) {
                        rest += glyphFor(chars[i], tick + i * 7);
                    }
                    span.textContent = rest;
                    frag.appendChild(span);
                    textEl.textContent = '';
                    textEl.appendChild(frag);
                }

                rafId = window.requestAnimationFrame(step);
            };

            rafId = window.requestAnimationFrame(step);
        }

        el.addEventListener('click', function () {
            if (phrases.length > 1) {
                idx = (idx + 1) % phrases.length;
            }
            visible = true;
            playPhrase(phrases[idx]);
        });

        document.addEventListener('visibilitychange', function () {
            if (document.hidden) clearTimer();
            else if (visible && !rafId && !swapId && !timerId) scheduleNext();
        });

        skyTrackViewport(el, inView => {
            visible = inView;
            if (!visible) {
                clearTimer();
            } else if (!hasPlayedOnce) {
                hasPlayedOnce = true;
                if (mode === 'roll' || mode === 'fade') scheduleNext();
                else playPhrase(phrases[idx]);
            } else if (!rafId && !swapId && !timerId) {
                scheduleNext();
            }
        });
    });
}
