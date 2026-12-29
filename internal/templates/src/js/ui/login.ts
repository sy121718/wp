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

    function isRecord(v: unknown): v is Record<string, unknown> {
        return v !== null && typeof v === 'object' && !Array.isArray(v);
    }

    function readStrictJSONEnvelope(resp: Response): Promise<{ ok: boolean; status: number; code: number; message: string; data: unknown } | null> {
        if (resp.redirected ||
            resp.headers.get('X-UI-Action') !== null ||
            !/^application\/json(?:;|$)/i.test(resp.headers.get('Content-Type') || '')) {
            return Promise.resolve(null);
        }
        return resp.json().then(function (raw: unknown) {
            if (!isRecord(raw) || raw['code'] !== resp.status || typeof raw['message'] !== 'string') {
                return null;
            }
            return {
                ok: resp.ok,
                status: resp.status,
                code: raw['code'],
                message: raw['message'],
                data: raw['data'],
            };
        }).catch(function () { return null; });
    }

    var refreshing = false;
    function refreshCaptcha(keepLoginError = false): void {
        if (refreshing) return;
        refreshing = true;
        captchaImg!.classList.add('is-refreshing');
        fetch('/api/captcha', { redirect: 'error', headers: { Accept: 'application/json' } })
            .then(function (resp): Promise<{ status: number; envelope: { ok: boolean; status: number; code: number; message: string; data: unknown } | null }> {
                if (resp.status === 429) {
                    return Promise.resolve({ status: 429, envelope: null });
                }
                return readStrictJSONEnvelope(resp).then(function (envelope) {
                    return { status: resp.status, envelope: envelope };
                });
            })
            .then(function (result) {
                if (result.status === 429) {
                    if (!keepLoginError) showError(msgOf(captchaImg!, 'msgBusy', '验证码刷新过于频繁，请稍后再试'));
                    return;
                }
                var env = result.envelope;
                if (!env || !env.ok || env.code !== 200 || !isRecord(env.data)) {
                    throw new Error('bad captcha envelope');
                }
                var img = env.data['captcha_image'];
                var id = env.data['captcha_id'];
                if (typeof img !== 'string' || !img.trim() || typeof id !== 'string' || !id.trim()) {
                    throw new Error('missing captcha fields');
                }
                // 图片与 ID 同时校验通过后一次更新，避免出现新图配旧 ID。
                captchaImg!.src = img;
                captchaIdInput!.value = id;
                var ttl = env.data['expire_seconds'];
                if ((typeof ttl === 'number' && Number.isFinite(ttl) && ttl > 0) ||
                    (typeof ttl === 'string' && /^\d+$/.test(ttl.trim()))) {
                    var ttlTpl = msgOf(captchaImg!, 'msgTtl', '点击刷新（%s 秒内有效）');
                    captchaImg!.title = ttlTpl.replace('%s', String(ttl).trim());
                }
            })
            .catch(function () {
                if (!keepLoginError) showError(msgOf(captchaImg!, 'msgFailed', '验证码加载失败，请重试'));
            })
            .finally(function () {
                refreshing = false;
                captchaImg!.classList.remove('is-refreshing');
            });
    }

    var initSrc = (captchaImg.getAttribute('src') || '').trim();
    if (!initSrc || initSrc === '#') refreshCaptcha();
    captchaImg.addEventListener('click', () => refreshCaptcha());

    const otp = document.getElementById('login-otp') as HTMLInputElement | null;
    const challenge = document.getElementById('login-challenge');
    const challengeRetry = document.getElementById('login-challenge-retry');
    function loadChallenge(): void {
        if (!challenge || !challengeRetry || (!challenge.hidden && challengeRetry.hidden)) return;
        challenge.hidden = false;
        challengeRetry.hidden = true;
        const script = document.createElement('script');
        script.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js';
        script.onerror = () => {
            script.remove();
            challengeRetry.hidden = false;
            showError(msgOf(formEl, 'msgHuman', '请先完成人机验证，若未加载请刷新页面'));
        };
        document.head.appendChild(script);
    }
    challengeRetry?.addEventListener('click', loadChallenge);

    function resetLoginProofs(): void {
        const captcha = document.getElementById('captcha') as HTMLInputElement | null;
        if (captcha) captcha.value = '';
        if (otp) otp.value = '';
        refreshCaptcha(true);
        if (challenge) {
            const widget = (window as Window & { turnstile?: { reset: () => void } }).turnstile;
            widget?.reset();
        }
    }

    var submitting = false;
    formEl.addEventListener('submit', function (e) {
        e.preventDefault();
        if (submitting || refreshing) return;
        const proof = challenge?.querySelector<HTMLInputElement>('input[name="cf-turnstile-response"]')?.value;
        if (challenge && !challenge.hidden && !proof) {
            showError(msgOf(formEl, 'msgHuman', '请先完成人机验证，若未加载请刷新页面'));
            return;
        }
        // 登录页不加载后台写入基座。只接受模板声明的本站路径，忽略响应与地址栏里的跳转目标。
        const path = formEl!.dataset.writeNext || '';
        if (!path.startsWith('/') || path.startsWith('//') || /[\\\s]/.test(path)) {
            showError(msgOf(formEl!, 'msgFailed', '登录失败'));
            return;
        }
        const next = new URL(path, window.location.href);
        if (next.origin !== window.location.origin) {
            showError(msgOf(formEl!, 'msgFailed', '登录失败'));
            return;
        }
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
            otp: otp?.value,
            challenge_token: proof,
        };
        fetch('/api/admin/login', {
            method: 'POST',
            redirect: 'error',
            headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
            body: JSON.stringify(payload),
        }).then(function (resp) {
            return readStrictJSONEnvelope(resp);
        }).then(function (env) {
            var data = env && isRecord(env.data) ? env.data : null;
            var token = data && typeof data['csrf_token'] === 'string' ? data['csrf_token'].trim() : '';
            if (!env || !env.ok || env.status !== 200 || env.code !== 200 || !token) {
                var errMsg = env && env.message.trim() ? env.message : msgOf(formEl!, 'msgFailed', '登录失败');
                showError(errMsg);
                // 仅对已核验协议的升级回执加载挑战。图形题尚未核销，不自动重放密码或动态码。
                if (env?.status === 428 && challenge?.hidden && challengeRetry) {
                    if (otp) otp.value = '';
                    loadChallenge();
                    return;
                }
                resetLoginProofs();
                return;
            }
            sessionStorage.setItem('csrf_token', token);
            window.location.href = next.href;
        }).catch(function () {
            showError(msgOf(formEl!, 'msgNetwork', '网络异常，请重试'));
            resetLoginProofs();
        }).finally(function () {
            submitting = false;
            setBusy(false);
        });
    });
})();
