    // ---------- 文章标签与分享栏：一键复制当前文章链接 ----------
    function initArticleTags() {
        var hosts = document.querySelectorAll<HTMLElement>('[data-article-tags]');
        hosts.forEach(function (host) {
            if (host.dataset.atagsBound === '1') return;
            host.dataset.atagsBound = '1';
            var btn = host.querySelector<HTMLButtonElement>('[data-atags-copy]');
            if (!btn) return;
            var orig = btn.textContent || '';
            btn.addEventListener('click', function () {
                var copied = btn!.dataset.copied || 'Copied';
                if (navigator.clipboard && navigator.clipboard.writeText) {
                    navigator.clipboard.writeText(window.location.href).then(function () {
                        btn!.textContent = copied;
                        window.setTimeout(function () { btn!.textContent = orig; }, 1800);
                    }).catch(function () {
                        btn!.textContent = copied;
                    });
                }
            });
        });
    }
