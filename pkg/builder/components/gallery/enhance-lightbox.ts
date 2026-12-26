    // ---------- 图集灯箱：点击 [data-lightbox] 打开浮层大图 ----------
    // 原生 <dialog> + showModal()；Esc / 遮罩 / 关闭按钮 / 滚动锁 / 焦点归还
    // 统一交给站点共享控制器 skyLightboxDialog，这里只搭灯箱内容。
    function initLightboxes() {
        var links = document.querySelectorAll<HTMLAnchorElement>("[data-lightbox]");
        if (!links.length) return;

        function openLightbox(a: HTMLAnchorElement, href: string) {
            var dialog = document.createElement("dialog");
            dialog.style.cssText = "position:fixed;inset:0;z-index:9999;margin:0;padding:24px;border:0;box-sizing:border-box;width:100%;height:100%;max-width:none;max-height:none;align-items:center;justify-content:center;background:rgba(0,0,0,.86);cursor:zoom-out;";

            var closeButton = document.createElement("button");
            closeButton.type = "button";
            closeButton.setAttribute("aria-label", a.dataset.closeLabel || "关闭图片预览");
            closeButton.setAttribute("data-lightbox-close", "");
            closeButton.textContent = "×";
            closeButton.style.cssText = "position:absolute;top:12px;right:16px;z-index:1;color:#fff;background:transparent;border:0;font-size:32px;line-height:1;cursor:pointer;";

            var big = document.createElement("img");
            big.src = href;
            var inner = a.querySelector<HTMLImageElement>("img");
            big.alt = inner ? (inner.alt || "") : "";
            big.setAttribute("data-lightbox-image", "");
            big.tabIndex = 0;
            big.style.cssText = "max-width:100%;max-height:100%;object-fit:contain;";

            dialog.appendChild(closeButton);
            dialog.appendChild(big);
            document.body.appendChild(dialog);

            var ctl = skyLightboxDialog(dialog, {
                lockScroll: true,
                onClose: function () {
                    if (dialog.parentNode) dialog.parentNode.removeChild(dialog);
                },
            });
            ctl.open(a);
            // 打开态才撑满视口：未 open 的 <dialog> 保持 UA 的 display:none。
            dialog.style.display = "flex";
        }

        links.forEach(function (a: HTMLAnchorElement) {
            if (a.dataset.lightboxBound === "1") return;
            a.dataset.lightboxBound = "1";
            a.addEventListener("click", function (e: MouseEvent) {
                var href = a.getAttribute("href");
                if (!href) return;
                e.preventDefault();
                openLightbox(a, href);
            });
        });
    }
