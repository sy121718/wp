// login.ts — 后台登录页：验证码刷新与登录表单提交（原内联脚本迁移为模块资产）。
(function () {
    'use strict';
    var captchaImg = document.getElementById('captcha-img') as HTMLImageElement | null;
    var captchaIdInput = document.getElementById('captcha-id') as HTMLInputElement | null;
    var msgEl = document.getElementById('login-msg');
    var formEl = document.getElementById('login-form') as HTMLFormElement | null;
    if (!captchaImg || !captchaIdInput || !msgEl || !formEl) return;
    function msgOf(el: HTMLElement | null, key: string, fallback: string): string {
        return (el && el.dataset && (el.dataset as Record<string, string | undefined>)[key]) || fallback;
    }

    var refreshing = false;
    function refreshCaptcha(): void {
        if (refreshing) return;
        refreshing = true;
        fetch('/api/captcha')
            .then(function (resp) {
                if (resp.status === 429) {
                    msgEl!.textContent = msgOf(captchaImg!, 'msgBusy', '验证码刷新过于频繁，请稍后再试');
                    (msgEl as HTMLElement).focus();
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
                msgEl!.textContent = msgOf(captchaImg!, 'msgFailed', '验证码加载失败，请重试');
                (msgEl as HTMLElement).focus();
            })
            .finally(function () { refreshing = false; });
    }

    if (!captchaImg.getAttribute('src')) refreshCaptcha();
    captchaImg.addEventListener('click', refreshCaptcha);

    formEl.addEventListener('submit', function (e) {
        e.preventDefault();
        msgEl!.textContent = '';
        var username = document.getElementById('username') as HTMLInputElement | null;
        var password = document.getElementById('password') as HTMLInputElement | null;
        var captcha = document.getElementById('captcha') as HTMLInputElement | null;
        var payload = {
            username: username ? username.value.trim() : '',
            password: password ? password.value : '',
            captcha_id: captchaIdInput!.value,
            captcha: captcha ? captcha.value.trim() : '',
        };
        fetch('/api/admin/login', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(payload),
        }).then(function (resp) {
            return resp.json().then(function (body) { return { ok: resp.ok, body: body }; });
        }).then(function (result) {
            if (!result.ok) {
                msgEl!.textContent = (result.body && result.body.message) || msgOf(formEl!, 'msgFailed', '登录失败');
                (msgEl as HTMLElement).focus();
                if (captcha) captcha.value = '';
                refreshCaptcha();
                return;
            }
            var data = (result.body && result.body.data) || {};
            if (data.csrf_token) sessionStorage.setItem('csrf_token', data.csrf_token);
            window.location.href = '/admin';
        }).catch(function () {
            msgEl!.textContent = msgOf(formEl!, 'msgNetwork', '网络异常，请重试');
        });
    });
})();
