    // ---------- 文章头部区：分享链接复制 ----------
    function initArticleHeaders() {
        var hosts = document.querySelectorAll<HTMLElement>('[data-article-header]');
        hosts.forEach(function (host) {
            if (host.dataset.ahBound === '1') return;
            host.dataset.ahBound = '1';
            var btn = host.querySelector<HTMLButtonElement>('[data-ah-share]');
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
