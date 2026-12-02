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
