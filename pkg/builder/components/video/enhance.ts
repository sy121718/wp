    // ---------- 嵌入视频封面点击加载：点击后再创建 iframe，首屏零第三方脚本开销 ----------
    function initVideoFacades() {
        var nodes = document.querySelectorAll<HTMLElement>('[data-video-embed]');
        if (!nodes.length) return;
        nodes.forEach(function (facade) {
            if (facade.dataset.videoBound === '1') return;
            facade.dataset.videoBound = '1';
            function activate() {
                var src = facade.dataset.videoEmbed;
                if (!src) return;
                var iframe = document.createElement('iframe');
                iframe.src = src;
                iframe.allow = 'accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture';
                iframe.allowFullscreen = true;
                iframe.referrerPolicy = 'strict-origin-when-cross-origin';
                iframe.setAttribute('sandbox', 'allow-scripts allow-same-origin allow-presentation allow-popups');
                iframe.title = facade.dataset.videoTitle || '视频';
                var parent = facade.parentElement;
                if (parent) {
                    parent.replaceChild(iframe, facade);
                }
            }
            facade.addEventListener('click', function (e) {
                e.preventDefault();
                activate();
            });
        });
    }

    // ---------- 视频全屏毛玻璃灯箱播放 ----------
    function initVideoLightboxes() {
        var nodes = document.querySelectorAll<HTMLElement>('[data-video-lightbox]');
        if (!nodes.length) return;
        nodes.forEach(function (trigger) {
            if (trigger.dataset.videoLightboxBound === '1') return;
            trigger.dataset.videoLightboxBound = '1';
            function open() {
                var src = trigger.dataset.videoLightbox;
                if (!src) return;
                var kind = trigger.dataset.videoLightboxKind || 'video';
                var title = trigger.dataset.videoTitle || '视频';

                var overlay = document.createElement('div');
                overlay.setAttribute('data-sky-video-overlay', '');
                overlay.setAttribute('role', 'dialog');
                overlay.setAttribute('aria-modal', 'true');
                overlay.setAttribute('aria-label', title);
                overlay.style.cssText = 'position:fixed;inset:0;z-index:950;display:flex;align-items:center;justify-content:center;padding:24px;background:rgba(16,16,16,0.88);backdrop-filter:blur(20px);-webkit-backdrop-filter:blur(20px);';

                var closeBtn = document.createElement('button');
                closeBtn.type = 'button';
                closeBtn.setAttribute('aria-label', '关闭');
                closeBtn.textContent = '×';
                closeBtn.style.cssText = 'position:absolute;top:20px;right:24px;width:44px;height:44px;border-radius:999px;border:1px solid rgba(255,255,255,0.28);background:rgba(0,0,0,0.45);color:#fff;font-size:24px;line-height:1;cursor:pointer;display:flex;align-items:center;justify-content:center;';

                var box = document.createElement('div');
                box.style.cssText = 'width:min(1160px,92vw);aspect-ratio:16/9;max-height:84vh;border-radius:14px;overflow:hidden;background:#000;box-shadow:0 24px 64px rgba(0,0,0,0.55);';

                var player: HTMLVideoElement | HTMLIFrameElement;
                if (kind === 'embed') {
                    var iframe = document.createElement('iframe');
                    iframe.src = src;
                    iframe.allow = 'accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture';
                    iframe.allowFullscreen = true;
                    iframe.referrerPolicy = 'strict-origin-when-cross-origin';
                    iframe.setAttribute('sandbox', 'allow-scripts allow-same-origin allow-presentation allow-popups');
                    iframe.title = title;
                    iframe.style.cssText = 'width:100%;height:100%;border:0;display:block;';
                    player = iframe;
                } else {
                    var video = document.createElement('video');
                    video.src = src;
                    video.controls = true;
                    video.autoplay = true;
                    video.playsInline = true;
                    video.style.cssText = 'width:100%;height:100%;display:block;background:#000;';
                    player = video;
                }
                box.appendChild(player);
                overlay.appendChild(box);
                overlay.appendChild(closeBtn);
                document.body.appendChild(overlay);

                function close() {
                    if (player instanceof HTMLVideoElement) {
                        player.pause();
                    }
                    document.removeEventListener('keydown', onKey);
                    overlay.remove();
                }
                function onKey(ev: KeyboardEvent) {
                    if (ev.key !== 'Escape' && ev.key !== 'Esc') return;
                    if (!overlay.isConnected) {
                        document.removeEventListener('keydown', onKey);
                        return;
                    }
                    // 原生弹窗与图集/图片灯箱在更上层，由它们优先消费 Esc。
                    if (document.querySelector('dialog[open], [data-lightbox-dialog], .sky-lightbox[aria-modal="true"]')) return;
                    // 同一组件叠开多个灯箱时，一次 Esc 只关最上面一层。
                    var overlays = document.querySelectorAll('[data-sky-video-overlay]');
                    if (overlays.length && overlays[overlays.length - 1] !== overlay) return;
                    close();
                }
                document.addEventListener('keydown', onKey);
                closeBtn.addEventListener('click', close);
                overlay.addEventListener('click', function (ev) {
                    if (ev.target === overlay) close();
                });
            }
            trigger.addEventListener('click', function (e) {
                e.preventDefault();
                open();
            });
        });
    }

    // ---------- 循环演示视频无障碍暂停/恢复微钮 ----------
    function initVideoAmbientToggles() {
        var btns = document.querySelectorAll<HTMLButtonElement>('[data-video-ambient-toggle]');
        if (!btns.length) return;
        var reduced = false;
        try {
            reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
        } catch (_) {
            reduced = false;
        }
        btns.forEach(function (btn) {
            if (btn.dataset.videoAmbientBound === '1') return;
            btn.dataset.videoAmbientBound = '1';
            var frame = btn.closest('.sky-video-frame');
            const video = frame ? frame.querySelector<HTMLVideoElement>('video') : null;
            if (!video) return;

            var pauseLabel = btn.dataset.pauseLabel || '暂停动画';
            var playLabel = btn.dataset.playLabel || '播放视频';

            function sync(paused: boolean) {
                btn.setAttribute('aria-pressed', paused ? 'true' : 'false');
                btn.setAttribute('aria-label', paused ? playLabel : pauseLabel);
            }

            if (reduced && !video.paused) {
                video.pause();
                sync(true);
            } else {
                sync(video.paused);
            }

            btn.addEventListener('click', function () {
                if (video.paused) {
                    var p = video.play();
                    if (p && typeof p.catch === 'function') p.catch(function () {});
                    sync(false);
                } else {
                    video.pause();
                    sync(true);
                }
            });
        });
    }
