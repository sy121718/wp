// login.ts — 后台登录页：验证码刷新、主题切换、密码显隐、30天记住我与表单提交。
(function () {
    'use strict';
    var langDd = document.querySelector<HTMLDetailsElement>('[data-login-lang-dd]');
    if (langDd) {
        document.addEventListener('click', function (e) {
            if (langDd!.open && e.target instanceof Node && !langDd!.contains(e.target)) {
                langDd!.open = false;
            }
        });
        document.addEventListener('keydown', function (e) {
            if (e.key === 'Escape' && langDd!.open) {
                langDd!.open = false;
            }
        });
    }

    // 右上角浅/深主题切换，持久化键与 theme-boot.ts / themetoggle.ts 对齐（localStorage.theme）。
    var themeBtn = document.querySelector<HTMLButtonElement>('[data-login-theme-toggle]');
    function syncThemeButton(): void {
        if (!themeBtn) return;
        var dark = document.documentElement.getAttribute('data-theme') === 'dark';
        themeBtn.setAttribute('aria-pressed', dark ? 'true' : 'false');
    }
    if (themeBtn) {
        syncThemeButton();
        themeBtn.addEventListener('click', function () {
            var next = document.documentElement.getAttribute('data-theme') === 'dark' ? 'light' : 'dark';
            document.documentElement.setAttribute('data-theme', next);
            try { localStorage.setItem('theme', next); } catch (e) { /* 忽略隐私模式写入异常 */ }
            syncThemeButton();
        });
    }

    var captchaImg = document.getElementById('captcha-img') as HTMLImageElement | null;
    var captchaIdInput = document.getElementById('captcha-id') as HTMLInputElement | null;
    var msgEl = document.getElementById('login-msg');
    var formEl = document.getElementById('login-form') as HTMLFormElement | null;
    if (!captchaImg || !captchaIdInput || !msgEl || !formEl) return;

    var passwordInput = document.getElementById('password') as HTMLInputElement | null;
    var pwdToggleBtn = document.querySelector<HTMLButtonElement>('[data-login-pwd-toggle]');
    var rememberEl = document.getElementById('remember-me') as HTMLInputElement | null;
    var submitBtn = document.getElementById('login-submit') as HTMLButtonElement | null;

    function msgOf(el: HTMLElement | null, key: string, fallback: string): string {
        return (el && el.dataset && (el.dataset as Record<string, string | undefined>)[key]) || fallback;
    }

    function showError(text: string): void {
        msgEl!.textContent = text;
        msgEl!.classList.remove('is-shake');
        void (msgEl as HTMLElement).offsetWidth;
        msgEl!.classList.add('is-shake');
        (msgEl as HTMLElement).focus();
    }

    function setBusy(busy: boolean): void {
        if (!submitBtn) return;
        submitBtn.disabled = busy;
        submitBtn.classList.toggle('is-busy', busy);
        submitBtn.textContent = busy
            ? msgOf(submitBtn, 'labelBusy', '登录中…')
            : msgOf(submitBtn, 'labelIdle', '登 录');
    }

    if (pwdToggleBtn && passwordInput) {
        pwdToggleBtn.addEventListener('click', function () {
            var visible = passwordInput!.type === 'text';
            var nextVisible = !visible;
            passwordInput!.type = nextVisible ? 'text' : 'password';
            pwdToggleBtn!.classList.toggle('is-visible', nextVisible);
            pwdToggleBtn!.setAttribute('aria-pressed', nextVisible ? 'true' : 'false');
            var label = nextVisible
                ? msgOf(pwdToggleBtn, 'labelHide', '隐藏密码')
                : msgOf(pwdToggleBtn, 'labelShow', '显示密码');
            pwdToggleBtn!.setAttribute('aria-label', label);
            pwdToggleBtn!.title = label;
            passwordInput!.focus();
        });
    }

    var refreshing = false;
    function refreshCaptcha(): void {
        if (refreshing) return;
        refreshing = true;
        captchaImg!.classList.add('is-refreshing');
        fetch('/api/captcha')
            .then(function (resp) {
                if (resp.status === 429) {
                    showError(msgOf(captchaImg!, 'msgBusy', '验证码刷新过于频繁，请稍后再试'));
                    return null;
                }
                return resp.json();
            })
            .then(function (body) {
                if (!body) return;
                var data = (body && body.data) || {};
                if (data.captcha_image) captchaImg!.src = data.captcha_image;
                if (data.captcha_id) captchaIdInput!.value = data.captcha_id;
                if (data.expire_seconds) {
                    var ttlTpl = msgOf(captchaImg!, 'msgTtl', '点击刷新（%s 秒内有效）');
                    captchaImg!.title = ttlTpl.replace('%s', data.expire_seconds);
                }
            })
            .catch(function () {
                showError(msgOf(captchaImg!, 'msgFailed', '验证码加载失败，请重试'));
            })
            .finally(function () {
                refreshing = false;
                captchaImg!.classList.remove('is-refreshing');
            });
    }

    var initSrc = (captchaImg.getAttribute('src') || '').trim();
    if (!initSrc || initSrc === '#') refreshCaptcha();
    captchaImg.addEventListener('click', refreshCaptcha);

    var submitting = false;
    formEl.addEventListener('submit', function (e) {
        e.preventDefault();
        if (submitting) return;
        submitting = true;
        msgEl!.textContent = '';
        msgEl!.classList.remove('is-shake');
        setBusy(true);
        var username = document.getElementById('username') as HTMLInputElement | null;
        var captcha = document.getElementById('captcha') as HTMLInputElement | null;
        var payload = {
            username: username ? username.value.trim() : '',
            password: passwordInput ? passwordInput.value : '',
            captcha_id: captchaIdInput!.value,
            captcha: captcha ? captcha.value.trim() : '',
            remember_me: Boolean(rememberEl && rememberEl.checked),
        };
        fetch('/api/admin/login', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(payload),
        }).then(function (resp) {
            return resp.json().then(function (body) { return { ok: resp.ok, body: body }; });
        }).then(function (result) {
            if (!result.ok) {
                showError((result.body && result.body.message) || msgOf(formEl!, 'msgFailed', '登录失败'));
                if (captcha) captcha.value = '';
                refreshCaptcha();
                return;
            }
            var data = (result.body && result.body.data) || {};
            if (data.csrf_token) sessionStorage.setItem('csrf_token', data.csrf_token);
            window.location.href = '/admin';
        }).catch(function () {
            showError(msgOf(formEl!, 'msgNetwork', '网络异常，请重试'));
        }).finally(function () {
            submitting = false;
            setBusy(false);
        });
    });
})();
