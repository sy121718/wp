    // ---------- 导航移动端悬浮菜单：视口边缘防裁切 ----------
    function initNavMenus() {
        function clampFloatingList(nav: HTMLElement) {
            var list = nav.querySelector<HTMLElement>('.sky-nav-list');
            if (!list) return;
            list.style.removeProperty('--sky-nav-shift');
            var cs = getComputedStyle(list);
            if (cs.display === 'none' || cs.position !== 'absolute') return;
            var r = list.getBoundingClientRect();
            if (r.width === 0) return;
            var pad = 16;
            var vw = document.documentElement.clientWidth || window.innerWidth;
            var shift = 0;
            if (r.left < pad) shift = pad - r.left;
            else if (r.right > vw - pad) shift = (vw - pad) - r.right;
            if (Math.abs(shift) > 0.5) {
                list.style.setProperty('--sky-nav-shift', shift.toFixed(1) + 'px');
            }
        }

        function syncAllOpen() {
            document.querySelectorAll<HTMLInputElement>('.sky-nav-toggle:checked').forEach(function (inp) {
                var nav = inp.closest<HTMLElement>('.sky-nav');
                if (nav) clampFloatingList(nav);
            });
        }

        syncAllOpen();
        if (document.documentElement.dataset.skyNavBound !== '1') {
            document.documentElement.dataset.skyNavBound = '1';
            document.addEventListener('change', function (e: Event) {
                var target = e.target as HTMLInputElement | null;
                if (!target || !target.classList || !target.classList.contains('sky-nav-toggle')) return;
                var nav = target.closest<HTMLElement>('.sky-nav');
                if (!nav) return;
                if (target.checked) clampFloatingList(nav);
                else {
                    var list = nav.querySelector<HTMLElement>('.sky-nav-list');
                    if (list) list.style.removeProperty('--sky-nav-shift');
                }
            });
            window.addEventListener('resize', syncAllOpen);
        }
    }
