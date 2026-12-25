/* cmd/ui-showcase 专用演示脚本：不进入生产 bundle。 */
(function () {
    'use strict';

    // 1. 筛选控件变更自动提交，保持 URL 可分享。
    var form = document.getElementById('sc-filter-form');
    if (form) {
        form.addEventListener('change', function (ev) {
            if (ev.target && ev.target.matches('select')) {
                form.requestSubmit ? form.requestSubmit() : form.submit();
            }
        });
    }

    // 2. 复制分享链接与源码（剪贴板拒绝时不误报成功，提供手动复制提示与选中）。
    function fallbackSelect(text, btn, orig) {
        var ta = document.createElement('textarea');
        ta.value = text;
        ta.setAttribute('readonly', '');
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.select();
        var copied = false;
        try { copied = document.execCommand('copy'); } catch (_) { copied = false; }
        if (copied) {
            ta.remove();
            btn.textContent = document.documentElement.lang === 'en-US' ? 'Copied' : '已复制';
            btn.classList.add('is-copied');
            setTimeout(function () {
                btn.textContent = orig;
                btn.classList.remove('is-copied');
            }, 1200);
            return;
        }
        ta.remove();
        var codeId = btn.getAttribute('data-sc-copy-code');
        if (codeId) {
            var codeEl = document.getElementById(codeId);
            if (codeEl && window.getSelection) {
                var range = document.createRange();
                range.selectNodeContents(codeEl);
                var sel = window.getSelection();
                sel.removeAllRanges();
                sel.addRange(range);
            }
        }
        btn.textContent = document.documentElement.lang === 'en-US' ? 'Copy blocked — select & copy manually' : '剪贴板已拒绝，请手动复制';
        setTimeout(function () { btn.textContent = orig; }, 2200);
    }

    function copyText(text, btn) {
        var orig = btn.textContent;
        var done = function () {
            btn.textContent = document.documentElement.lang === 'en-US' ? 'Copied' : '已复制';
            btn.classList.add('is-copied');
            setTimeout(function () {
                btn.textContent = orig;
                btn.classList.remove('is-copied');
            }, 1200);
        };
        if (navigator.clipboard && navigator.clipboard.writeText) {
            navigator.clipboard.writeText(text).then(done).catch(function () {
                fallbackSelect(text, btn, orig);
            });
        } else {
            fallbackSelect(text, btn, orig);
        }
    }

    document.addEventListener('click', function (ev) {
        var t = ev.target instanceof Element ? ev.target : null;
        if (!t) { return; }
        var shareBtn = t.closest('#sc-copy-url');
        if (shareBtn) {
            copyText(location.href, shareBtn);
            return;
        }
        var copyBtn = t.closest('[data-sc-copy-code]');
        if (copyBtn) {
            var el = document.getElementById(copyBtn.getAttribute('data-sc-copy-code'));
            if (el) { copyText(el.textContent || '', copyBtn); }
            return;
        }
        var toastBtn = t.closest('[data-sc-toast]');
        if (toastBtn && window.WBUI && window.WBUI.toast) {
            window.WBUI.toast(toastBtn.getAttribute('data-sc-toast'), {
                type: toastBtn.getAttribute('data-sc-toast-type') || 'info'
            });
            return;
        }
    });

    var isEN = document.documentElement.lang === 'en-US';

    // 3. 场景① 拆分按钮演示日志。
    document.addEventListener('click', function (ev) {
        var t = ev.target instanceof Element ? ev.target : null;
        if (!t) { return; }
        var primary = t.closest('#sc-split-full-wrap [data-split-primary]');
        if (primary) {
            var log = document.getElementById('sc-split-log');
            if (log) {
                log.textContent = (isEN ? 'Primary action: ' : '主操作触发：') + (primary.value || primary.textContent.trim());
            }
        }
    });
    document.addEventListener('wbui:split-change', function (ev) {
        var log = document.getElementById('sc-split-log');
        if (log && ev.detail) {
            log.textContent = (isEN ? 'Menu promoted primary: ' : '菜单切换主操作：') + ev.detail.label + ' (' + ev.detail.value + ')';
        }
    });

    // 4. 场景④ 乐观状态开关模拟（等待 / 成功 / 失败回滚 / 迟到乱序响应丢弃）。
    var swHost = document.getElementById('sc-opt-switch');
    var swInput = document.getElementById('sc-opt-switch-input');
    var swLog = document.getElementById('sc-opt-log');
    var swSeq = 0;

    function fireSwitch(mode) {
        if (!swHost || !swInput) { return; }
        var mySeq = ++swSeq;
        if (swLog) { swLog.textContent = 'seq=' + mySeq + ' pending (' + mode + ')…'; }
        swHost.dispatchEvent(new CustomEvent('wbui:switch-pending', { detail: { seq: mySeq } }));
        var body = new URLSearchParams();
        body.set('lang', document.documentElement.lang || 'zh-CN');
        body.set('delayMs', mode === 'stale' ? '600' : (mode === 'slow-ok' ? '450' : '300'));
        body.set('fail', mode === 'fail' ? '1' : '0');
        fetch('/showcase/switch-demo', { method: 'POST', body: body })
            .then(function (res) { return res.ok; })
            .then(function (ok) {
                var evtName = ok ? 'wbui:switch-ok' : 'wbui:switch-fail';
                swHost.dispatchEvent(new CustomEvent(evtName, {
                    detail: { seq: mySeq, checked: swInput.checked }
                }));
                if (swLog) {
                    var active = swHost.getAttribute('data-switch-seq');
                    if (active === String(mySeq)) {
                        swLog.textContent = isEN
                            ? ('seq=' + mySeq + (ok ? ' confirmed' : ' failed & rolled back'))
                            : ('seq=' + mySeq + (ok ? ' 已确认' : ' 失败已回滚'));
                    } else {
                        swLog.textContent = isEN
                            ? ('seq=' + mySeq + ' stale response ignored (active seq=' + active + ')')
                            : ('seq=' + mySeq + ' 迟到响应已丢弃（当前 seq=' + active + '）');
                    }
                }
            })
            .catch(function () {
                swHost.dispatchEvent(new CustomEvent('wbui:switch-fail', { detail: { seq: mySeq } }));
            });
    }

    if (swInput) {
        swInput.addEventListener('change', function () {
            var modeEl = document.getElementById('sc-opt-mode');
            var mode = modeEl ? modeEl.value : 'slow-ok';
            if (mode === 'stale') {
                // 先发一个慢请求（旧 seq，模拟失败），再立即发快请求（新 seq，成功）。
                fireSwitch('stale');
                setTimeout(function () { fireSwitch('slow-ok'); }, 60);
            } else {
                fireSwitch(mode);
            }
        });
    }

    // 5. 外部批量表单模拟提交提示（零数据库）。
    var extForm = document.getElementById('sc-ext-bulk-form');
    if (extForm) {
        extForm.addEventListener('submit', function (ev) {
            ev.preventDefault();
            var fd = new FormData(extForm);
            var ids = fd.getAll('ids');
            var log = document.getElementById('sc-bulk-log');
            if (log) {
                log.textContent = isEN
                    ? ('FormData ids = [' + ids.join(', ') + '] (' + ids.length + ' items)')
                    : ('FormData ids = [' + ids.join(', ') + ']（共 ' + ids.length + ' 项）');
            }
        });
    }

    // 6. 游标读数同步。
    var vernierEl = document.getElementById('sc-vernier-val');
    var vernierOut = document.getElementById('sc-vernier-out');
    if (vernierEl && vernierOut) {
        vernierEl.addEventListener('input', function () {
            vernierOut.textContent = vernierEl.value + '%';
        });
    }

    // 7. 减少动态效果模拟同步 WBUI.motion.prefersReduced（仅展示页）。
    if (document.documentElement.getAttribute('data-showcase-reduced') === '1' && window.WBUI && window.WBUI.motion) {
        window.WBUI.motion.prefersReduced = function () { return true; };
    }

    // 8. 第四期六个交互场景（仅展示页，零业务库）。
    var ivClear = document.getElementById('sc-iv-kw-clear');
    var ivKw = document.getElementById('sc-iv-kw');
    if (ivClear && ivKw) {
        ivClear.addEventListener('click', function () {
            ivKw.value = '';
            ivKw.dispatchEvent(new Event('input', { bubbles: true }));
            ivKw.focus();
        });
    }

    var ivRepForm = document.getElementById('sc-iv-repeat-form');
    if (ivRepForm) {
        ivRepForm.addEventListener('submit', function (ev) {
            ev.preventDefault();
            var fd = new FormData(ivRepForm);
            var log = document.getElementById('sc-iv-repeat-log');
            if (log) {
                log.textContent = 'sku=' + JSON.stringify(fd.getAll('sku')) + ' qty=' + JSON.stringify(fd.getAll('qty'));
            }
        });
    }

    var ivDateForm = document.getElementById('sc-iv-date-form');
    if (ivDateForm) {
        ivDateForm.addEventListener('submit', function (ev) {
            ev.preventDefault();
            var fd = new FormData(ivDateForm);
            var log = document.getElementById('sc-iv-date-log');
            if (log) {
                log.textContent = 'day=' + (fd.get('day') || '') + ' range1=[' + (fd.get('from') || '') + ', ' + (fd.get('to') || '') + '] range2=[' + (fd.get('bad_from') || '') + ', ' + (fd.get('bad_to') || '') + ']';
            }
        });
    }

    var ivUqMode = document.getElementById('sc-iv-uq-mode');
    if (ivUqMode) {
        var syncUqAction = function () {
            var host = document.querySelector('[data-upload-queue]');
            if (host) {
                host.setAttribute('data-uq-action', '/showcase/mock-upload?mode=' + encodeURIComponent(ivUqMode.value));
            }
        };
        ivUqMode.addEventListener('change', syncUqAction);
        document.addEventListener('wb:upload:settled', function (ev) {
            var log = document.getElementById('sc-iv-uq-log');
            if (log && ev.detail) {
                log.textContent = ev.detail.uid + ' (' + ev.detail.name + ') → ' + ev.detail.status;
            }
        });
        syncUqAction();
    }

    document.addEventListener('click', function (ev) {
        var t = ev.target instanceof Element ? ev.target : null;
        var stateBtn = t && t.closest ? t.closest('[data-sc-list-state]') : null;
        if (!stateBtn) { return; }
        var region = document.getElementById('sc-iv-list-region');
        if (!region) { return; }
        var st = stateBtn.getAttribute('data-sc-list-state');
        var refreshBar = region.querySelector('.ui-refresh-bar');
        var errBar = region.querySelector('.ui-inline-error');
        var panels = region.querySelectorAll('[data-sc-panel]');
        region.setAttribute('aria-busy', st === 'refresh' ? 'true' : 'false');
        if (refreshBar) { refreshBar.hidden = st !== 'refresh'; }
        if (errBar) { errBar.hidden = st !== 'error'; }
        panels.forEach(function (p) {
            var k = p.getAttribute('data-sc-panel');
            p.hidden = !(k === st || ((st === 'refresh' || st === 'error') && k === 'ready'));
        });
    });
})();
