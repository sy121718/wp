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

    // 灯箱只在访客触发时实例化。关闭时移除播放器，重新打开从头播放。
    function initVideoLightboxes() {
        document.querySelectorAll<HTMLElement>('[data-video-lightbox]').forEach(trigger => {
            const template = trigger.parentElement?.querySelector<HTMLTemplateElement>('template[data-video-dialog]');
            const src = trigger.dataset.videoLightbox;
            if (!template || !src || trigger.dataset.videoLightboxBound) return;
            trigger.dataset.videoLightboxBound = '1';
            trigger.addEventListener('click', () => {
                const content = document.importNode(template.content, true);
                const dialog = content.querySelector('dialog');
                const player = content.querySelector<HTMLVideoElement | HTMLIFrameElement>('video,iframe');
                if (!dialog || !player) return;
                player.src = src;
                template.after(content);
                skyBindDialog(dialog, { closeSelector: '.sky-video-close' });
                dialog.addEventListener('close', () => {
                    if (player instanceof HTMLVideoElement) player.pause();
                    dialog.remove();
                }, { once: true });
                skyOpenDialog(dialog, trigger.querySelector('button'));
            });
        });
    }

    // ---------- 循环演示视频无障碍暂停/恢复微钮 ----------
    function initVideoAmbientToggles() {
        var btns = document.querySelectorAll<HTMLButtonElement>('[data-video-ambient-toggle]');
        if (!btns.length) return;
        var reduced = !!(skyReducedMotion()?.matches);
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
