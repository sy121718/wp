// audio 交互增强：接管原生 <audio> 播放、进度拖拽与黑胶/波形动效；无音频源时支持演示态计时。
function initAudioPlayers(): void {
    var roots = document.querySelectorAll<HTMLElement>('[data-audio-player]');
    if (!roots.length) return;

    function fmt(sec: number): string {
        var s = Math.max(0, Math.floor(sec || 0));
        var m = Math.floor(s / 60);
        var r = s % 60;
        return (m < 10 ? '0' : '') + m + ':' + (r < 10 ? '0' : '') + r;
    }

    roots.forEach(function (el) {
        if (el.dataset.audioBound === '1') return;
        el.dataset.audioBound = '1';

        var audio = el.querySelector<HTMLAudioElement>('.sky-au-native');
        var toggle = el.querySelector<HTMLButtonElement>('[data-au-toggle]');
        var seek = el.querySelector<HTMLInputElement>('[data-au-seek]');
        var timeEl = el.querySelector<HTMLElement>('[data-au-time]');
        if (!toggle || !seek || !timeEl) return;

        el.classList.add('is-enhanced');
        var loop = el.dataset.auLoop === '1';
        var demo = !audio || el.dataset.auDemo === '1';
        var playing = false;
        var demoDur = 45;
        var demoPos = 0;
        var timerId = 0;

        function render(cur: number, dur: number): void {
            var safeDur = dur > 0 && isFinite(dur) ? dur : demoDur;
            var pct = Math.max(0, Math.min(100, (cur / safeDur) * 100));
            seek!.value = pct.toFixed(1);
            timeEl!.textContent = fmt(cur) + ' / ' + fmt(safeDur);
        }

        function setPlaying(on: boolean): void {
            playing = on;
            el.classList.toggle('is-playing', on);
            toggle!.setAttribute('aria-pressed', on ? 'true' : 'false');
        }

        function stopDemoTimer(): void {
            if (timerId) {
                window.clearInterval(timerId);
                timerId = 0;
            }
        }

        function startDemoTimer(): void {
            stopDemoTimer();
            if (!playing || document.hidden) return;
            timerId = window.setInterval(function () {
                if (!el.isConnected) {
                    stopDemoTimer();
                    return;
                }
                demoPos += 0.25;
                if (demoPos >= demoDur) {
                    if (loop) demoPos = 0;
                    else {
                        demoPos = demoDur;
                        setPlaying(false);
                        stopDemoTimer();
                    }
                }
                render(demoPos, demoDur);
            }, 250);
        }

        if (demo) {
            render(0, demoDur);
            document.addEventListener('visibilitychange', function () {
                if (document.hidden) stopDemoTimer();
                else if (playing) startDemoTimer();
            });
            toggle.addEventListener('click', function () {
                setPlaying(!playing);
                if (playing) startDemoTimer();
                else stopDemoTimer();
            });
            seek.addEventListener('input', function () {
                var pct = parseFloat(seek!.value) || 0;
                demoPos = (pct / 100) * demoDur;
                render(demoPos, demoDur);
            });
            return;
        }

        var media = audio!;
        media.addEventListener('loadedmetadata', function () {
            render(media.currentTime, media.duration);
        });
        media.addEventListener('timeupdate', function () {
            render(media.currentTime, media.duration);
        });
        media.addEventListener('play', function () { setPlaying(true); });
        media.addEventListener('pause', function () { setPlaying(false); });
        media.addEventListener('ended', function () {
            if (!loop) setPlaying(false);
        });
        toggle.addEventListener('click', function () {
            if (media.paused) {
                media.play().catch(function () { setPlaying(false); });
            } else {
                media.pause();
            }
        });
        seek.addEventListener('input', function () {
            var dur = media.duration;
            if (dur > 0 && isFinite(dur)) {
                media.currentTime = ((parseFloat(seek!.value) || 0) / 100) * dur;
            }
        });
    });
}
