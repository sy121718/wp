    // ---------- 弧面画廊：拖动 + 松手吸附 ----------
    // 几何（弧半径、每步张角、舞台高度、拖动换算基准）全部由构建期写进 CSS 变量，
    // 脚本只维护每张卡的「相对位置」--ag-off：拖动时按指针位移换算出小数偏移，
    // 松手吸附到最近的整数位。断点切换、主题覆盖都不需要脚本重算角度。
    //
    // 无 JS 时基态是横向滚动卡片行；就绪后加 data-ag-ready，CSS 才切到弧面排布。
    function initArcGalleries() {
        var roots = document.querySelectorAll<HTMLElement>('[data-arcgallery]');
        if (!roots.length) return;
        roots.forEach(function (root: HTMLElement) { initArcGallery(root); });
    }

    function initArcGallery(root: HTMLElement) {
        if (root.dataset.agBound === '1') return;
        root.dataset.agBound = '1';
        var trackEl = root.querySelector<HTMLElement>('.sky-ag-track');
        var items = [].slice.call(root.querySelectorAll<HTMLElement>('.sky-ag-item')) as HTMLElement[];
        var total = items.length;
        if (!trackEl || total === 0) return;
        // 判空后固定成非空绑定：闭包里再读同一个引用，避免二次判空与窄化丢失。
        const track: HTMLElement = trackEl;

        var reduce = !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
        var ioSupported = typeof IntersectionObserver !== 'undefined';
        // current 初始落在中间张，让弧面左右对称张开，不再出现左半边整片空白。
        var current = Math.floor((total - 1) / 2);
        var offset = 0;
        var pointerId: number | null = null;
        var startX = 0;
        var startOffset = 0;
        var dragged = false;
        var stacked = !reduce && ioSupported;
        if (stacked) {
            root.dataset.agStacked = '1';
        }

        // pitch 是相邻卡中心在这种弧度下的水平距（px）：构建期按半径与每步张角算好，
        // 脚本只读不算，断点切换时随样式变量一起更新。
        function pitch() {
            var p = parseFloat(getComputedStyle(root).getPropertyValue('--sky-ag-pitch')) || 0;
            if (p > 0) return p;
            var w = items[0] ? items[0].offsetWidth : 0;
            return Math.max(w, 1);
        }

        var savedTabIndexes = new WeakMap<HTMLElement, string | null>();
        function setItemTabOrder(el: HTMLElement, hidden: boolean) {
            var controls = [el].concat([].slice.call(el.querySelectorAll<HTMLElement>('a,button,input,textarea,select,[contenteditable],[tabindex]')) as HTMLElement[]);
            controls.forEach(function (node: HTMLElement) {
                if (hidden) {
                    if (!savedTabIndexes.has(node)) savedTabIndexes.set(node, node.getAttribute('tabindex'));
                    node.setAttribute('tabindex', '-1');
                } else if (savedTabIndexes.has(node)) {
                    var prior = savedTabIndexes.get(node);
                    if (prior === null || prior === undefined) node.removeAttribute('tabindex');
                    else node.setAttribute('tabindex', prior);
                    savedTabIndexes.delete(node);
                }
            });
        }

        function render() {
            // 就绪前画面还是横向滚动行（全部卡片可见），此时不应按弧排位置隐藏任何卡片；
            // 就绪后 arc 排布生效，舞台外（|相对位置| > 1.5）的卡片再退出 Tab 顺序与读屏焦点。
            var ready = root.dataset.agReady === '1';
            items.forEach(function (el: HTMLElement, i: number) {
                var rel = i - current - offset;
                var abs = Math.abs(rel);
                el.style.setProperty('--ag-off', String(Math.round(rel * 1000) / 1000));
                el.style.setProperty('--ag-abs', String(Math.round(abs * 1000) / 1000));
                el.style.setProperty('--ag-z', String(Math.max(1, 20 - Math.round(abs))));
                el.classList.toggle('is-center', abs < 0.5);
                if (!ready) return;
                var far = !stacked && abs > 1.5;
                el.setAttribute('aria-hidden', far ? 'true' : 'false');
                setItemTabOrder(el, far);
            });
            root.dataset.agCurrent = String(current);
        }

        // goTo 是唯一的落位入口：方向键、点按、自动播放、拖动松手都经过它。
        function goTo(index: number) {
            unfold();
            current = Math.max(0, Math.min(Math.round(index), total - 1));
            offset = 0;
            render();
        }

        function onPointerDown(e: PointerEvent) {
            if (e.pointerType === 'mouse' && e.button !== 0) return;
            unfold();
            pointerId = e.pointerId;
            startX = e.clientX;
            startOffset = offset;
            dragged = false;
            root.dataset.agDrag = '1';
            // 捕获在轨道上（监听器所在元素）：捕获到根节点会把 move 事件截走，
            // 轨道的 pointermove 就再也收不到了。
            if (track.setPointerCapture) track.setPointerCapture(e.pointerId);
            document.addEventListener('pointerup', endDrag);
        }

        function onPointerMove(e: PointerEvent) {
            if (pointerId === null || e.pointerId !== pointerId) return;
            var dx = e.clientX - startX;
            if (Math.abs(dx) > 8) dragged = true;
            // 向右拖 → 更靠前的卡片移到中间（offset 变小）。
            var next = startOffset - dx / pitch();
            // 两端各留半张的余量，松手吸附回边界。
            var min = -(current + 0.5);
            var max = total - 1 + 0.5 - current;
            offset = Math.max(min, Math.min(max, next));
            render();
            if (e.cancelable) e.preventDefault();
        }

        function endDrag(e: PointerEvent) {
            if (pointerId === null || e.pointerId !== pointerId) return;
            document.removeEventListener('pointerup', endDrag);
            if (track.hasPointerCapture && track.hasPointerCapture(e.pointerId)) track.releasePointerCapture(e.pointerId);
            pointerId = null;
            delete root.dataset.agDrag;
            // 过半张才换位：拖一点又拖回来的手势不会在相邻卡之间跳。
            goTo(current + Math.round(offset));
        }

        // 点非链接卡片把它落到中间（链接卡片保留作者意图，点击直接导航）；
        // 刚拖动过的那次 click 不当作点击。无链接时卡片本身是 <div>，不走这里之外的路径。
        track.addEventListener('click', function (e: Event) {
            if (dragged) {
                dragged = false;
                e.preventDefault();
                return;
            }
            var target = e.target as Element | null;
            var item = target && target.closest ? target.closest('.sky-ag-item') : null;
            if (!item) return;
            if (target && target.closest('a,button')) return;
            var index = items.indexOf(item as HTMLElement);
            if (index < 0 || Math.abs(index - current) < 0.5) return;
            e.preventDefault();
            goTo(index);
        });

        // 方向键是拖动的键盘等价路径：一次一张，落位与拖动共用 goTo。
        root.addEventListener('keydown', function (e: KeyboardEvent) {
            var t = e.target as Element | null;
            if (t && t.closest && t.closest('a,button,input,textarea,select,[contenteditable]')) return;
            if (e.key === 'ArrowLeft') { goTo(current - 1); e.preventDefault(); }
            else if (e.key === 'ArrowRight') { goTo(current + 1); e.preventDefault(); }
            else if (e.key === 'Home') { goTo(0); e.preventDefault(); }
            else if (e.key === 'End') { goTo(total - 1); e.preventDefault(); }
        });

        root.querySelectorAll<HTMLElement>('[data-ag-dir]').forEach(function (btn) {
            btn.addEventListener('click', function () {
                var step = parseInt(btn.dataset.agDir || '0', 10);
                if (!step) return;
                goTo(current + step);
            });
        });

        track.addEventListener('pointerdown', onPointerDown);
        track.addEventListener('pointermove', onPointerMove);
        track.addEventListener('pointerup', endDrag);
        track.addEventListener('pointercancel', endDrag);

        // 断点切换会改变卡片宽度（pitch 的换算基准）：重渲染一次落位。
        var resizeTimer: ReturnType<typeof setTimeout> | undefined;
        window.addEventListener('resize', function () {
            if (!root.isConnected) return;
            clearTimeout(resizeTimer);
            resizeTimer = setTimeout(function () { if (root.isConnected) render(); }, 150);
        });

        // 自动播放（悬停、聚焦或切后台标签页时暂停；堆叠未展开或减少动效时整体关闭）。
        var autoplay = parseFloat(root.dataset.agAutoplay || '0');
        var timer: ReturnType<typeof setInterval> | null = null;
        var hovered = false;
        var focused = false;
        var io: IntersectionObserver | null = null;
        function play() {
            if (!(autoplay > 0) || timer || hovered || focused || reduce || stacked || document.hidden) return;
            timer = setInterval(function () {
                if (!root.isConnected) { stop(); return; }
                goTo(current >= total - 1 ? 0 : current + 1);
            }, autoplay * 1000);
        }
        function stop() { if (timer) { clearInterval(timer); timer = null; } }
        function unfold() {
            if (!stacked) return;
            stacked = false;
            delete root.dataset.agStacked;
            if (io) {
                io.disconnect();
                io = null;
            }
            render();
            play();
        }
        if (autoplay > 0) {
            play();
            root.addEventListener('mouseenter', function () { hovered = true; stop(); });
            root.addEventListener('mouseleave', function () { hovered = false; play(); });
            root.addEventListener('focusin', function () { focused = true; stop(); });
            root.addEventListener('focusout', function (e: FocusEvent) {
                var nextTarget = e.relatedTarget as Node | null;
                if (nextTarget && root.contains(nextTarget)) return;
                focused = false;
                play();
            });
            document.addEventListener('visibilitychange', function () {
                if (!root.isConnected) { stop(); return; }
                if (document.hidden) stop(); else play();
            });
        }

        render();
        // data-ag-ready 之前 CSS 没有过渡：初始落位不该被当成一次切换播出。
        // 就绪帧里先以堆叠态提交一帧，再由 IntersectionObserver 在滑入视口时展开成弧面。
        requestAnimationFrame(function () {
            root.dataset.agReady = '1';
            render();
            if (stacked) {
                io = new IntersectionObserver(function (entries) {
                    if (entries.some(function (entry) { return entry.isIntersecting; })) {
                        requestAnimationFrame(unfold);
                    }
                }, { threshold: 0.22 });
                io.observe(root);
            }
        });
    }
