    // ---------- 图集灯箱：点击 [data-lightbox] 打开浮层大图 ----------
    function initLightboxes() {
        var links = document.querySelectorAll<HTMLAnchorElement>("[data-lightbox]");
        if (!links.length) return;

        var overlay: HTMLDivElement | null = null;
        var opener: HTMLAnchorElement | null = null;
        var scrollLocked = false;

        function lockBodyScroll() {
            if (scrollLocked) return;
            scrollLocked = true;
            var rootEl = document.documentElement;
            var count = parseInt(rootEl.dataset.skyScrollLock || '0', 10) || 0;
            if (count === 0) rootEl.dataset.skyPrevOverflow = document.body.style.overflow;
            rootEl.dataset.skyScrollLock = String(count + 1);
            document.body.style.overflow = "hidden";
        }

        function unlockBodyScroll() {
            if (!scrollLocked) return;
            scrollLocked = false;
            var rootEl = document.documentElement;
            var next = Math.max(0, (parseInt(rootEl.dataset.skyScrollLock || '0', 10) || 0) - 1);
            if (next === 0) {
                document.body.style.overflow = rootEl.dataset.skyPrevOverflow || "";
                delete rootEl.dataset.skyScrollLock;
                delete rootEl.dataset.skyPrevOverflow;
            } else {
                rootEl.dataset.skyScrollLock = String(next);
            }
        }

        function close() {
            if (!overlay) return;
            var current = overlay;
            overlay = null;
            document.removeEventListener("keydown", onKey);
            unlockBodyScroll();
            if (current.parentNode) current.parentNode.removeChild(current);
            if (opener) {
                opener.focus();
                opener = null;
            }
        }

        function onKey(e: KeyboardEvent) {
            if (!overlay) return;
            if (e.key === "Escape") {
                e.preventDefault();
                close();
                return;
            }
            if (e.key !== "Tab") return;
            var focusable = overlay.querySelectorAll<HTMLElement>("[data-lightbox-close], [data-lightbox-image]");
            if (!focusable.length) return;
            var first = focusable[0];
            var last = focusable[focusable.length - 1];
            if (e.shiftKey && document.activeElement === first) {
                e.preventDefault();
                last.focus();
            } else if (!e.shiftKey && document.activeElement === last) {
                e.preventDefault();
                first.focus();
            }
        }

        function open(a: HTMLAnchorElement, href: string) {
            if (overlay) close();
            opener = a;
            overlay = document.createElement("div");
            overlay.setAttribute("role", "dialog");
            overlay.setAttribute("aria-modal", "true");
            overlay.setAttribute("aria-label", "图片预览");
            overlay.setAttribute("data-lightbox-dialog", "");
            overlay.tabIndex = -1;
            overlay.style.cssText = "position:fixed;inset:0;z-index:9999;display:flex;align-items:center;justify-content:center;background:rgba(0,0,0,.86);cursor:zoom-out;padding:24px;";

            var closeButton = document.createElement("button");
            closeButton.type = "button";
            closeButton.setAttribute("aria-label", "关闭图片预览");
            closeButton.setAttribute("data-lightbox-close", "");
            closeButton.textContent = "×";
            closeButton.style.cssText = "position:absolute;top:12px;right:16px;z-index:1;color:#fff;background:transparent;border:0;font-size:32px;line-height:1;cursor:pointer;";
            closeButton.addEventListener("click", function(e) {
                e.stopPropagation();
                close();
            });

            var big = document.createElement("img");
            big.src = href;
            var inner = a.querySelector<HTMLImageElement>("img");
            big.alt = inner ? (inner.alt || "") : "";
            big.setAttribute("data-lightbox-image", "");
            big.tabIndex = 0;
            big.style.cssText = "max-width:100%;max-height:100%;object-fit:contain;";

            overlay.appendChild(closeButton);
            overlay.appendChild(big);
            overlay.addEventListener("click", function(e) {
                if (e.target === overlay) close();
            });
            document.body.appendChild(overlay);
            lockBodyScroll();
            document.addEventListener("keydown", onKey);
            closeButton.focus();
        }

        links.forEach(function(a: HTMLAnchorElement) {
            if (a.dataset.lightboxBound === "1") return;
            a.dataset.lightboxBound = "1";
            a.addEventListener("click", function(e: MouseEvent) {
                var href = a.getAttribute("href");
                if (!href) return;
                e.preventDefault();
                open(a, href);
            });
        });
    }
