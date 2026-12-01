    // ---------- 文章正文：顶部阅读进度条 ----------
    function initArticleReadingBars() {
        var hosts = document.querySelectorAll<HTMLElement>('[data-article-progress]');
        hosts.forEach(function (host) {
            if (host.dataset.acBound === '1') return;
            host.dataset.acBound = '1';
            var fill = host.querySelector<HTMLElement>('[data-ac-bar-fill]');
            var prose = host.querySelector<HTMLElement>('[data-ac-prose]');
            if (!fill || !prose) return;

            function update() {
                var rect = prose!.getBoundingClientRect();
                var total = Math.max(1, prose!.offsetHeight - window.innerHeight * 0.45);
                var passed = Math.max(0, -rect.top + window.innerHeight * 0.25);
                var ratio = Math.max(0, Math.min(1, passed / total));
                fill!.style.transform = 'scaleX(' + ratio.toFixed(3) + ')';
            }

            window.addEventListener('scroll', update, { passive: true });
            update();
        });
    }
