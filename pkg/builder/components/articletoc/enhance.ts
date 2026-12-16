    // ---------- 文章目录：Scroll-Spy 高亮 + 平滑跳转 ----------
    function initArticleTocs() {
        var hosts = document.querySelectorAll<HTMLElement>('[data-article-toc]');
        hosts.forEach(function (host) {
            if (host.dataset.tocBound === '1') return;
            host.dataset.tocBound = '1';
            var links = [].slice.call(host.querySelectorAll<HTMLAnchorElement>('[data-toc-target]')) as HTMLAnchorElement[];
            if (!links.length) return;

            function setActive(id: string) {
                links.forEach(function (link) {
                    var on = (link.dataset.tocTarget || '') === id;
                    link.classList.toggle('is-active', on);
                });
            }

            links.forEach(function (link) {
                link.addEventListener('click', function (e: MouseEvent) {
                    var targetId = link.dataset.tocTarget || '';
                    var target = targetId ? document.getElementById(targetId) : null;
                    if (!target) return;
                    e.preventDefault();
                    setActive(targetId);
                    target.scrollIntoView({ behavior: 'smooth', block: 'start' });
                });
            });

            if (typeof IntersectionObserver !== 'undefined') {
                var targets: HTMLElement[] = [];
                links.forEach(function (link) {
                    var id = link.dataset.tocTarget || '';
                    var el = id ? document.getElementById(id) : null;
                    if (el) targets.push(el);
                });
                if (targets.length) {
                    var io = new IntersectionObserver(function (entries) {
                        entries.forEach(function (entry) {
                            if (entry.isIntersecting && entry.target.id) {
                                setActive(entry.target.id);
                            }
                        });
                    }, { rootMargin: '-15% 0px -70% 0px', threshold: 0.05 });
                    targets.forEach(function (el) { io.observe(el); });
                }
            }
        });
    }
