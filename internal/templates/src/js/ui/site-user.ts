/* 会话与私有事实来自站点读取基座；写入只消费 写基座已交换到本表单的 Jet 回执。 */

/** 一则在途的资料/设备读取。 */
interface UserPrivateRead {
    work: Promise<unknown>;
    /** 已作废：新写入完成后，旧读取不得再回填。 */
    obsolete?: boolean;
}

type UserSessionFact = import('./browser-contracts.generated.d.ts').SiteSessionResp;
type UserAccountFact = import('./browser-contracts.generated.d.ts').AccountResp;
type UserDeviceFact = import('./browser-contracts.generated.d.ts').SiteDevice;

/** 表单上的编辑代际。 */
interface SiteUserForm extends HTMLFormElement {
    _userEdit?: number;
    _userSentEdit?: number;
}

/** `site:action` 的 detail。 */
interface SiteActionDetail {
    instanceId?: string;
    part: string;
}

/** `site:data:error` 的 detail。 */
interface SiteDataErrorDetail {
    status?: number;
    message?: string;
}

(function (global: WBUITemplatesHost) {
    'use strict';
    var siteData = global.WPSiteData;
    var runtime = global.WBUI as WBUIRuntime | undefined;
    if (global.__wpSiteUserReady || !siteData || !runtime?.writeBase) return;
    var publicModes = ['login', 'register', 'forgot', 'reset'];
    var privateModes = ['account', 'profile', 'preference', 'password', 'sessions'];
    var pendingPrivate = new Map<string, UserPrivateRead>(), sessionChange: object | null = null;
    function owner(node: Element | null): SiteUserRoot | null { return node?.closest?.('[data-user-form]') || null; }
    // 仅在收到服务端要求追加验证的错误回执后加载。多表单共用脚本，各自持有回执。
    interface ChallengeAPI {
        render(node: HTMLElement, options: Record<string, string>): string;
        remove(id: string): void;
        reset(id: string): void;
    }
    const challengeHost = global as typeof global & {turnstile?: ChallengeAPI};
    let loading: Promise<ChallengeAPI> | undefined;
    function loadChallenge(): Promise<ChallengeAPI> {
        if (challengeHost.turnstile) return Promise.resolve(challengeHost.turnstile);
        if (!loading) {
            loading = new Promise<ChallengeAPI>((resolve, reject) => {
                const script = document.createElement('script');
                script.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
                function failed(): void { script.remove(); loading = undefined; reject(new Error()); }
                script.onerror = failed;
                script.onload = () => challengeHost.turnstile ? resolve(challengeHost.turnstile) : failed();
                document.head.appendChild(script);
            });
        }
        return loading;
    }
    const challenges = new WeakMap<HTMLFormElement, {id?:string}>();
    function clearChallenge(form: HTMLFormElement): void {
        const prior = challenges.get(form);
        if (!prior) return;
        challenges.delete(form);
        if (prior.id) challengeHost.turnstile?.remove(prior.id);
        const box = form.querySelector<HTMLElement>('[data-user-challenge]');
        if (box) box.hidden = true;
        const retry = form.querySelector<HTMLButtonElement>('[data-user-challenge-retry]');
        if (retry) { retry.hidden = true; retry.onclick = null; }
    }
    function mountChallenge(form: HTMLFormElement, key: string, action: string): void {
        const box = form.querySelector<HTMLElement>('[data-user-challenge]');
        const retry = form.querySelector<HTMLButtonElement>('[data-user-challenge-retry]');
        const field = box?.dataset.userChallenge;
        if (!box || !field || !retry || !form.isConnected || form.closest<HTMLElement>('[data-user-section]')?.hidden) return;
        clearChallenge(form);
        const current: {id?:string} = {};
        challenges.set(form, current);
        retry.onclick = () => mountChallenge(form, key, action);
        loadChallenge().then(api => {
            if (challenges.get(form) !== current || !form.isConnected || form.closest<HTMLElement>('[data-user-section]')?.hidden) return;
            box.hidden = false;
            current.id = api.render(box, {sitekey:key, action, size:'flexible', 'response-field-name':field});
        }).catch(() => {
            if (challenges.get(form) === current && form.isConnected) retry.hidden = false;
        });
    }
    global.document.addEventListener('write:error', event => {
        const form = event.target as HTMLFormElement;
        if (!owner(form) || global.WPSitePreview?.active || !form.matches('form[data-user-flow][data-write-session="visitor"]')) return;
        const flow = form.getAttribute('data-user-flow');
        if ((flow !== 'login' && flow !== 'register') || form.getAttribute('action') !== '/api/site/user/ui/' + flow) return;
        const detail = (event as CustomEvent).detail;
        const key = detail?.challengeKey;
        if (detail?.status === 428 && typeof key === 'string' && /^[a-zA-Z0-9_-]{1,256}$/.test(key)) {
            mountChallenge(form, key, flow === 'login' ? 'site_login' : 'register');
        } else {
            const current = challenges.get(form);
            if (current?.id) challengeHost.turnstile?.reset(current.id);
        }
    });
    global.document.addEventListener('wb:before-swap', event => {
        const target = event.target as Element;
        target.querySelectorAll?.<HTMLFormElement>('form[data-user-flow]').forEach(clearChallenge);
    });
    function writeText(root: Element, selector: string, value: unknown): void { var node = root.querySelector(selector); if (node) node.textContent = value == null ? '' : String(value); }
    function time(value: unknown): string {
        if (typeof value !== 'number' || !Number.isFinite(value)) return '—';
        var date = new Date(value);
        return Number.isNaN(date.getTime()) ? '—' : new Intl.DateTimeFormat(global.document.documentElement.lang || undefined, {dateStyle:'medium', timeStyle:'short'}).format(date);
    }
    function enable(root: SiteUserRoot): void {
        global.accountExtras?.enable(root);
        var blocked = !root._userReady || root._userChecking || (!root._userPreviewState && !global.WPSiteSession?.csrfToken) ||
            root._userPreviewState === 'loading' || root._userPreviewState === 'submitting';
        root.querySelectorAll<HTMLFieldSetElement>('[data-user-fields]').forEach(function (fieldset) {
            var mode = fieldset.closest('[data-user-section]')?.getAttribute('data-user-section') || '';
            fieldset.disabled = !!blocked || (privateModes.includes(mode) && (!root._userAuthenticated || (['profile','preference'].includes(mode) && !root._userAccountReady)));
        });
    }
    function read(root: SiteUserRoot, kind: string, endpoint: string, view: string): void {
        var node = root.querySelector('[data-user-' + kind + '-read]');
        if (!node) return;
        var prior = pendingPrivate.get(endpoint);
        if (prior?.obsolete) {
            var mode = root.getAttribute('data-user-active');
            prior.work.then(function () { if (root.isConnected && root._userAuthenticated && root.getAttribute('data-user-active') === mode) read(root, kind, endpoint, view); });
            return;
        }
        node.setAttribute('data-site-read', '/api/site/user/' + endpoint);
        node.setAttribute('data-site-view', view);
        var current: UserPrivateRead = { work: siteData!.refresh(node) as Promise<unknown> };
        pendingPrivate.set(endpoint, current);
        current.work.finally(function () { if (pendingPrivate.get(endpoint) === current) pendingPrivate.delete(endpoint); });
    }
    function show(root: SiteUserRoot, mode: string, focus: boolean): void {
        if (privateModes.indexOf(mode) >= 0 && !root._userAuthenticated) mode = 'login';
        if (!root.querySelector('[data-user-section="' + mode + '"]')) return;
        root.querySelectorAll<HTMLFormElement>('form[data-user-flow]').forEach(form => {
            if (form.getAttribute('data-user-flow') !== mode) clearChallenge(form);
        });
        if (mode !== 'account') global.accountExtras?.clear(root);
        root.setAttribute('data-user-active', mode);
        var permitted = publicModes.indexOf(mode) >= 0 || !!root._userAuthenticated;
        root.querySelectorAll<HTMLElement>('[data-user-section]').forEach(function (section) { section.hidden = !permitted || section.getAttribute('data-user-section') !== mode; });
        var guest = root.querySelector<HTMLElement>('[data-user-guest]');
        if (guest) guest.hidden = !!permitted;
        var title = root.querySelector('[data-user-mode-title="' + mode + '"]');
        if (title && root.getAttribute('data-user-auto-title') !== 'false') writeText(root, '[data-user-title]', title.textContent);
        if (root._userAuthenticated && ['account','profile','preference'].indexOf(mode) >= 0) read(root, 'account', 'account', 'userAccount');
        if (root._userAuthenticated && mode === 'sessions') read(root, 'devices', 'sessions', 'userDevices');
        if (focus) {
            var active = root.querySelector<HTMLElement>('[data-user-section="' + mode + '"]');
            var input = active && active.querySelector<HTMLElement>('input:not([type="hidden"]), button');
            if (input && !active!.hidden) input.focus();
        }
        if (root._userPreviewState) applyPreviewState(root);
    }
    function flowLabel(root: Element, key: string): string {
        var node = root.querySelector('[data-user-flow-label="' + key + '"]');
        return node ? node.textContent || '' : '';
    }
    function registerStep(root: Element, verification: boolean, focus = true): void {
        var entry = root.querySelector<HTMLElement>('[data-user-register-entry]');
        if (entry) entry.hidden = verification;
        root.querySelectorAll<HTMLFormElement>('[data-user-register-verify], [data-user-register-resend]').forEach(function (form) { form.hidden = !verification; });
        root.querySelectorAll<HTMLElement>('[data-user-register-step]').forEach(function (button) { button.hidden = (button.getAttribute('data-user-register-step') === 'verify') === verification; });
        if (verification && focus) {
            var verify = root.querySelector('[data-user-register-verify]');
            var code = verify && verify.querySelector<HTMLElement>('[name="key"]');
            if (code && code.focus) code.focus();
        }
    }
    function hasAccountKey(data: UserAccountFact, key: string): key is keyof UserAccountFact {
        return Object.hasOwn(data, key);
    }
    function fillForm(form: HTMLFormElement, data: UserAccountFact): void {
        if (form.hasAttribute('data-user-dirty')) return;
        form.querySelectorAll<HTMLInputElement>('input[name],select[name],textarea[name]').forEach(function (input) {
            var key = input.getAttribute('data-user-field') || input.name;
            if (!hasAccountKey(data, key)) return;
            if (input.type === 'checkbox') input.checked = data[key] === true;
            else input.value = data[key] == null ? '' : String(data[key]);
        });
    }
    function notice(root: SiteUserRoot, message: string): void {
        root._userNotice = message;
        writeText(root, '[data-site-status]', message);
        root.querySelector('[data-site-status]')?.setAttribute('data-tone', 'info');
    }
    function forgetPrivate(root: SiteUserRoot): void {
        global.accountExtras?.clear(root);
        delete root._userSubject;
        root._userAuthenticated = root._userAccountReady = false;
        pendingPrivate.forEach(function (reading) { reading.obsolete = true; });
        root.querySelectorAll<HTMLFormElement>('[data-user-section="profile"] form, [data-user-section="preference"] form, [data-user-section="password"] form').forEach(function (form) {
            form.reset();
            // hidden 的 value 同时也是默认值，reset() 不能清掉上个主体回填的语言和时区。
            form.querySelectorAll<HTMLInputElement>('input[type="hidden"]').forEach(function (input) { input.value = ''; });
            form.removeAttribute('data-user-dirty');
        });
        root.querySelectorAll('[data-user-value]').forEach(function (node) { node.textContent = ''; });
        root.querySelector('[data-user-device-list]')?.replaceChildren();
        root.querySelectorAll('[data-user-account-read], [data-user-devices-read]').forEach(function (node) {
            node.removeAttribute('data-site-read');
            node.removeAttribute('data-site-view');
            node.replaceWith(node.cloneNode(false));
        });
    }
    function confirmSession(source: SiteUserRoot, login: boolean): void {
        // 同页共用访客身份，先收起旧主体；只有发起登录的组件可以执行作者的成功动作。
        var roots = global.document.querySelectorAll<SiteUserRoot>('[data-user-form][data-site-read]');
        var change = sessionChange = {};
        roots.forEach(function (root) {
            root._userChecking = true;
            root._userAfterLogin = login && root === source;
            delete root._userPendingPart;
            if (root._userAuthenticated) forgetPrivate(root);
            show(root, root.getAttribute('data-user-active') || root.getAttribute('data-user-form') || '', false);
            enable(root);
        });
        // 基座按 URL 合并在途 GET：先丢弃旧会话轮询，再确认新会话，不等待无关资料读取。
        var busy = global.document.querySelector('[data-site-read="/api/site/user/session"][aria-busy="true"]');
        var previous = busy ? siteData!.refresh(source) as Promise<unknown> : Promise.resolve();
        previous.then(function () {
            if (sessionChange !== change) return;
            sessionChange = null;
            roots.forEach(function (root) { siteData!.refresh(root); });
        });
    }
    function nextURL(raw: string | null): string {
        if (!raw || raw.charAt(0) !== '/' || raw.charAt(1) === '/' || /[\\\x00-\x20]/.test(raw)) return '';
        var url = new URL(raw, global.location.href);
        // 导航继续使用已经核对来源的完整 URL，不让规范化后的路径再被当成新地址解析。
        return url.origin === global.location.origin ? url.href : '';
    }
    function renderSession(root: SiteUserRoot, data: UserSessionFact): void {
        if (sessionChange) return;
        var first = !root._userReady;
        var afterLogin = root._userAfterLogin;
        delete root._userAfterLogin;
        root._userChecking = typeof data?.authenticated !== 'boolean' || typeof data.subject !== 'string' || (data.authenticated && !data.subject) || (!root._userPreviewState && !global.WPSiteSession?.csrfToken);
        root._userReady = !root._userChecking;
        var authenticated = !!root._userReady && !!data.authenticated;
        var signedIn = authenticated && !root._userAuthenticated;
        if (root._userAuthenticated && (!authenticated || root._userSubject !== data.subject)) forgetPrivate(root);
        root._userAuthenticated = authenticated;
        root._userSubject = authenticated ? data.subject : '';
        var mode = root.getAttribute('data-user-active') || root.getAttribute('data-user-form') || 'login';
        if (first && root._userReady && !root._userPreviewState) {
            var params = new URLSearchParams(global.location.search);
            root.querySelectorAll<HTMLInputElement>('[data-user-section="reset"] [name="key"], [data-user-section="reset"] [name="email"]').forEach(function (input) { input.value = params.get(input.name) || ''; });
            if (params.get('key') && params.get('email')) mode = 'reset';
        }
        // 同页每个实例都跟随真实会话；导航与作者成功动作仍只属于发起实例。
        if ((first || afterLogin || signedIn) && authenticated && ['login','register'].includes(mode)) mode = 'account';
        var pendingPart = root._userPendingPart;
        delete root._userPendingPart;
        if (pendingPart && authenticated) mode = pendingPart;
        enable(root);
        if (afterLogin && authenticated) {
            var action = root.querySelector('[data-component-action="authenticated"]');
            if (action) {
                if (global.WPSiteActions?.run(root, 'authenticated')) return;
                notice(root, previewLabel(root, 'action-unavailable'));
            } else {
                var next = nextURL(root.getAttribute('data-user-next'));
                if (next) { global.location.assign(next); return; }
            }
        }
        show(root, mode, false);
        if (pendingPart && authenticated) {
            var targetPart = root.querySelector<HTMLElement>('[data-user-section="' + mode + '"]');
            if (targetPart && targetPart.focus) targetPart.focus({preventScroll:true});
        }
        if (!root._userPreviewState) notice(root, root._userNotice || '');
        var retry = root.querySelector<HTMLElement>('[data-user-retry]');
        if (retry) retry.hidden = !!root._userReady;
    }
    function renderAccount(node: Element, data: UserAccountFact | null | undefined): void {
        var root = owner(node);
        if (!root?._userAuthenticated || !node.hasAttribute('data-site-read') || pendingPrivate.get('account')?.obsolete || !data) return;
        root.querySelectorAll('[data-user-value]').forEach(function (target) {
            var key = target.getAttribute('data-user-value') || '';
            var value: unknown = hasAccountKey(data, key) ? data[key] : undefined;
            if (key === 'displayName') value = data.displayName || data.nickname || data.username;
            if (key === 'registeredAt' || key === 'lastLoginTime') value = time(value);
            target.textContent = value == null ? '' : String(value);
        });
        root.querySelectorAll<HTMLFormElement>('[data-user-section="profile"] form, [data-user-section="preference"] form').forEach(function (form) { fillForm(form, data); });
        root._userAccountReady=true;enable(root);
    }
    function renderDevices(node: Element, devices: UserDeviceFact[] | null | undefined): void {
        const root = owner(node);
        const host = root && root.querySelector<HTMLElement>('[data-user-devices]');
        if (!host || !root!._userAuthenticated || !node.hasAttribute('data-site-read') || pendingPrivate.get('sessions')?.obsolete || !Array.isArray(devices)) return;
        const list = host.querySelector('[data-user-device-list]'), template = host.querySelector<HTMLTemplateElement>('template[data-user-device]');
        if (!list || !template) return;
        list.replaceChildren();
        devices.forEach(function (device) {
            var row = template.content.firstElementChild!.cloneNode(true) as HTMLElement;
            writeText(row, '[data-device-agent]', device.userAgent || host.getAttribute('data-label-unknown'));
            writeText(row, '[data-device-meta]', [device.ip, device.location, host.getAttribute('data-label-active') + ' ' + time(device.lastActiveAt), host.getAttribute('data-label-created') + ' ' + time(device.createdAt)].filter(Boolean).join(' · '));
            row.querySelector<HTMLElement>('[data-device-current]')!.hidden = !device.current;
            var form = row.querySelector<HTMLFormElement>('form')!;
            form.hidden = !!device.current;
            form.querySelector<HTMLInputElement>('[name="id"]')!.value = device.id;
            list.appendChild(row);
        });
        host.querySelector<HTMLElement>('[data-user-empty]')!.hidden = devices.length !== 0;
        enable(root);
    }
    siteData!.register('userSession', function (node, data) {
        if (!data || typeof data !== 'object' || !('authenticated' in data) || typeof data.authenticated !== 'boolean' || !('subject' in data) || typeof data.subject !== 'string') return;
        renderSession(node as SiteUserRoot, {authenticated: data.authenticated, subject:data.subject});
    });
    siteData!.register('userAccount', function (node, data) {
        if (!data || typeof data !== 'object' || !('username' in data) || typeof data.username !== 'string') return;
        renderAccount(node, data as UserAccountFact);
    });
    siteData!.register('userDevices', function (node, data) {
        if (Array.isArray(data)) renderDevices(node, data);
    });

    function previewLabel(root: Element, state: string): string {
        var label = root.querySelector('[data-user-preview-label="' + state + '"]');
        return label ? label.textContent || '' : '';
    }
    function applyPreviewState(root: SiteUserRoot): void {
        var state = root._userPreviewState || '', mode = root.getAttribute('data-user-active') || '';
        root.setAttribute('data-user-state', state);
        var section = root.querySelector('[data-user-section="' + mode + '"]');
        var globalStatus = root.querySelector('[data-site-status]');
        var formStatus = section && section.querySelector('[data-write-status]');
        var result = section && section.querySelector('[data-user-result]');
        var error = ['validation-error','service-error','forbidden'].indexOf(state) >= 0;
        var message = previewLabel(root, state);
        if (globalStatus) {
            globalStatus.textContent = ['loading','empty','service-error','forbidden'].indexOf(state) >= 0 ? message : '';
            globalStatus.setAttribute('data-tone', error ? 'error' : 'info');
        }
        if (formStatus) {
            formStatus.textContent = ['validation-error','submitting'].indexOf(state) >= 0 ? message : '';
            formStatus.setAttribute('data-tone', error ? 'error' : 'info');
        }
        if (result) result.textContent = state === 'success' ? message : '';
        enable(root);
    }
    function previewAccount(empty: boolean): UserAccountFact {
        return {userId:0,status:1,avatar:'',emailVerified:false,lastLoginIp:'',lastLoginLocation:'',username:empty?'':'preview-user',nickname:empty?'':'Alex',displayName:empty?'':'Alex',email:empty?'':'preview@example.invalid',registeredAt:1714521600000,lastLoginTime:1714521600000,
            firstName:'',lastName:'',birthday:'',phone:'',website:'',company:'',country:'',province:'',city:'',postcode:'',gender:0,address:'',bio:'',profileLocale:'',profileTimezone:'',
            theme:'system',locale:'',pageSize:20,timezone:'Asia/Shanghai',profileVisibility:'private',emailNotify:true,smsNotify:false,showOnline:false};
    }
    var previewStates = ['default','loading','empty','unauthenticated','validation-error','service-error','submitting','success','forbidden'];
    siteData!.registerPreview('userSession', function (rawRoot, state) {
        var root = rawRoot as SiteUserRoot;
        root._userPreviewState = state;
        var mode = root.getAttribute('data-user-active') || root.getAttribute('data-user-form') || 'account';
        if (!root._userReady && state === 'success') { mode = 'account'; root.setAttribute('data-user-active', mode); }
        renderSession(root, {subject:'preview-subject',authenticated:state !== 'unauthenticated' && state !== 'forbidden' && (state === 'success' || privateModes.indexOf(mode) >= 0)});
        applyPreviewState(root);
    }, previewStates);
    siteData!.registerPreview('userAccount', function (node, state) {
        renderAccount(node, previewAccount(state === 'empty'));
    }, previewStates);
    siteData!.registerPreview('userDevices', function (node, state) {
        renderDevices(node, state === 'empty' ? [] : [{id:'preview-current-device',current:true,userAgent:'Desktop · Preview',ip:'192.0.2.10',location:'',lastActiveAt:1714521600000,createdAt:1714521600000},
            {id:'preview-other-device',current:false,userAgent:'Mobile · Preview',ip:'192.0.2.20',location:'',lastActiveAt:1714521600000,createdAt:1714521600000}]);
    }, previewStates);
    global.document.addEventListener('click', function (event) {
        var target = event.target as Element;
        var retry=target.closest('[data-user-retry]');if(retry){var retryRoot=owner(retry);if(retryRoot)siteData!.refresh(retryRoot);return;}
        var step = target.closest('[data-user-register-step]');
        if (step) { var stepRoot = owner(step); if (stepRoot) registerStep(stepRoot, step.getAttribute('data-user-register-step') === 'verify'); return; }
        var button = target.closest('[data-user-mode]'), root = owner(button);
        if (root) {
            delete root._userAfterLogin;
            delete root._userPendingPart;
            notice(root, '');
            show(root, (button as Element).getAttribute('data-user-mode') || '', true);
        }
    });
    global.document.addEventListener('site:data:error', function (event) {
        var e = event as CustomEvent<SiteDataErrorDetail>;
        var root = owner(event.target as Element);
        if (!root || sessionChange) return;
        if (event.target !== root) {
            var view = (event.target as Element).getAttribute('data-site-view');
            if (!root._userAuthenticated || !view || pendingPrivate.get(view === 'userDevices' ? 'sessions' : 'account')?.obsolete) return;
        }
        if (event.target === root) {
            delete root._userAfterLogin;
            delete root._userPendingPart;
        }
        writeText(root, '[data-site-status]', e.detail?.message);
        root.querySelector('[data-site-status]')?.setAttribute('data-tone', 'error');
        var retry = root.querySelector<HTMLElement>('[data-user-retry]');
        if (retry) retry.hidden = false;
    });
    global.document.addEventListener('input', function (event) {
        var form = (event.target as Element).closest<HTMLFormElement>('form');
        if (!form || !owner(form)) return;
        form.setAttribute('data-user-dirty', 'true');
        (form as SiteUserForm)._userEdit = ((form as SiteUserForm)._userEdit || 0) + 1;
    });
    global.document.addEventListener('submit', function (event) {
        var form = event.target as HTMLFormElement;
        // 只记录编辑代数，不读取提交正文；响应到达期间新输入的值仍是未保存的。
        if (form.matches?.('form[data-user-flow]') && owner(form) && !form.hasAttribute('aria-busy')) (form as SiteUserForm)._userSentEdit = (form as SiteUserForm)._userEdit;
    }, true);
    global.document.addEventListener('site:action', function (event) {
        var e = event as CustomEvent<SiteActionDetail>;
        var root = owner(event.target as Element), detail = e.detail;
        if (!root || !detail || root.getAttribute('data-component-instance') !== detail.instanceId || publicModes.concat(privateModes).indexOf(detail.part) < 0) return;
        if (privateModes.indexOf(detail.part) >= 0 && !root._userAuthenticated && !root._userPreviewState) {
            root._userPendingPart = detail.part;
            // 局部动作已尝试显示该片段；未确认会话时不能短暂露出私有视图。
            show(root, root.getAttribute('data-user-active') || 'login', false);
            siteData!.refresh(root);
            return;
        }
        show(root, detail.part, false);
        var part = root.querySelector<HTMLElement>('[data-user-section="' + root.getAttribute('data-user-active') + '"]');
        if (part && part.focus) part.focus({preventScroll:true});
    });
    function carryEmail(form: HTMLFormElement, target: Element | null): void {
        var email = target?.querySelector<HTMLInputElement>('[name="email"]');
        if (email && !target!.hasAttribute('data-user-dirty') && (form as SiteUserForm)._userEdit === (form as SiteUserForm)._userSentEdit) {
            email.value = form.querySelector<HTMLInputElement>('[name="email"]')!.value;
        }
    }
    global.document.addEventListener('write:success', function (event) {
        var form = event.target as HTMLFormElement, root = owner(form);
        if (!root || !form.matches('form[data-user-flow][data-write-session="visitor"]') || !form.matches('form[data-write][method="post"]') || !form.getAttribute('action')?.startsWith('/api/site/user/ui/') || global.WPSitePreview?.active) return;
        var receipt = form.querySelector('[data-user-result] > [data-user-receipt][role="status"]');
        if (!receipt || receipt.closest('form') !== form) return;
        var flow = form.getAttribute('data-user-flow');
        var section = form.closest<HTMLElement>('[data-user-section]');
        if (!section) return;
        // 请求发出后访客可能已经切换表单：会话照实重读，提示与导航不能抢回当前界面。
        clearChallenge(form);
        var visible = !section.hidden;
        switch (flow) {
        case 'login':
            confirmSession(root, visible);
            break;
        case 'register': {
            var queued = receipt.getAttribute('data-user-mail-queued');
            if (queued !== 'true' && queued !== 'false') return;
            carryEmail(form, root.querySelector('[data-user-register-resend]'));
            registerStep(root, true, visible);
            if (visible) notice(root, flowLabel(root, queued === 'true' ? 'activation-sent' : 'activation-mail-failed'));
            break;
        }
        case 'activate':
            registerStep(root, false);
            if (visible) { show(root, 'login', false); notice(root, flowLabel(root, 'activated')); }
            break;
        case 'resend':
            if (visible) notice(root, flowLabel(root, 'activation-sent'));
            break;
        case 'forgot': {
            var reset = root.querySelector<HTMLFormElement>('[data-user-section="reset"] form');
            carryEmail(form, reset);
            if (visible) {
                show(root, 'reset', false);
                reset?.querySelector<HTMLElement>('[name="key"]')?.focus();
                notice(root, flowLabel(root, 'reset-sent'));
            }
            break;
        }
        case 'reset':
        case 'logout':
        case 'password':
            if (visible) { show(root, 'login', false); notice(root, (receipt.textContent || '').trim()); }
            confirmSession(root, false);
            break;
        case 'profile':
        case 'preference':
        case 'revoke':
        case 'revoke-others': {
            // 同一路旧读取不能覆盖已确认的修改；设备和资料互不等待。
            var devices = ['revoke','revoke-others'].includes(flow || '');
            var prior = pendingPrivate.get(devices ? 'sessions' : 'account');
            if (prior) prior.obsolete = true;
            if ((form as SiteUserForm)._userEdit === (form as SiteUserForm)._userSentEdit) form.removeAttribute('data-user-dirty');
            var active = root.getAttribute('data-user-active') || '';
            if (root._userAuthenticated && (devices ? active === 'sessions' : ['account','profile','preference'].includes(active))) show(root, active, false);
            return;
        }
        default:
            return;
        }
        if ((form as SiteUserForm)._userEdit === (form as SiteUserForm)._userSentEdit) {
            form.removeAttribute('data-user-dirty');
            form.querySelectorAll<HTMLInputElement>('input[type="password"], input[name="key"]').forEach(function (input) { input.value = ''; });
        }
    });
    global.__wpSiteUserReady=true;
})(window as WBUITemplatesHost);
