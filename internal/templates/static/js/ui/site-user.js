/* 会话与私有事实来自站点读取基座；写入只消费 HTMX 已交换到本表单的 Jet 回执。 */
(function (global) {
    'use strict';
    if (global.__wpSiteUserReady || !global.WPSiteData || !global.WBUI?.writeBase) return;
    var publicModes = ['login', 'register', 'forgot', 'reset'];
    var privateModes = ['account', 'profile', 'preference', 'password', 'sessions'];
    var pendingPrivate = new Map(), sessionChange;
    function owner(node) { return node?.closest?.('[data-user-form]'); }
    function writeText(root, selector, value) { var node = root.querySelector(selector); if (node) node.textContent = value == null ? '' : String(value); }
    function time(value) {
        if (typeof value !== 'number' || !Number.isFinite(value)) return '—';
        var date = new Date(value);
        return Number.isNaN(date.getTime()) ? '—' : new Intl.DateTimeFormat(global.document.documentElement.lang || undefined, {dateStyle:'medium', timeStyle:'short'}).format(date);
    }
    function enable(root) {
        var blocked = !root._userReady || root._userChecking || (!root._userPreviewState && !global.WPSiteSession?.csrfToken) ||
            root._userPreviewState === 'loading' || root._userPreviewState === 'submitting';
        root.querySelectorAll('[data-user-fields]').forEach(function (fieldset) {
            var mode = fieldset.closest('[data-user-section]')?.getAttribute('data-user-section');
            fieldset.disabled = !!blocked || (privateModes.includes(mode) && (!root._userAuthenticated || (['profile','preference'].includes(mode) && !root._userAccountReady)));
        });
    }
    function read(root, kind, endpoint, view) {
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
        var current = {work:global.WPSiteData.refresh(node)};
        pendingPrivate.set(endpoint, current);
        current.work.finally(function () { if (pendingPrivate.get(endpoint) === current) pendingPrivate.delete(endpoint); });
    }
    function show(root, mode, focus) {
        if (privateModes.indexOf(mode) >= 0 && !root._userAuthenticated) mode = 'login';
        if (!root.querySelector('[data-user-section="' + mode + '"]')) return;
        root.setAttribute('data-user-active', mode);
        var permitted = publicModes.indexOf(mode) >= 0 || root._userAuthenticated;
        root.querySelectorAll('[data-user-section]').forEach(function (section) { section.hidden = !permitted || section.getAttribute('data-user-section') !== mode; });
        var guest = root.querySelector('[data-user-guest]');
        if (guest) guest.hidden = !!permitted;
        var title = root.querySelector('[data-user-mode-title="' + mode + '"]');
        if (title && root.getAttribute('data-user-auto-title') !== 'false') writeText(root, '[data-user-title]', title.textContent);
        if (root._userAuthenticated && ['account','profile','preference'].indexOf(mode) >= 0) read(root, 'account', 'account', 'userAccount');
        if (root._userAuthenticated && mode === 'sessions') read(root, 'devices', 'sessions', 'userDevices');
        if (focus) {
            var active = root.querySelector('[data-user-section="' + mode + '"]');
            var input = active && active.querySelector('input:not([type="hidden"]), button');
            if (input && !active.hidden) input.focus();
        }
        if (root._userPreviewState) applyPreviewState(root);
    }
    function flowLabel(root, key) {
        var node = root.querySelector('[data-user-flow-label="' + key + '"]');
        return node ? node.textContent : '';
    }
    function registerStep(root, verification, focus = true) {
        var entry = root.querySelector('[data-user-register-entry]');
        if (entry) entry.hidden = verification;
        root.querySelectorAll('[data-user-register-verify], [data-user-register-resend]').forEach(function (form) { form.hidden = !verification; });
        root.querySelectorAll('[data-user-register-step]').forEach(function (button) { button.hidden = (button.getAttribute('data-user-register-step') === 'verify') === verification; });
        if (verification && focus) {
            var verify = root.querySelector('[data-user-register-verify]');
            var code = verify && verify.querySelector('[name="key"]');
            if (code && code.focus) code.focus();
        }
    }
    function fillForm(form, data) {
        if (form.hasAttribute('data-user-dirty')) return;
        form.querySelectorAll('input[name],select[name],textarea[name]').forEach(function (input) {
            var key=input.getAttribute('data-user-field') || input.name;
            if (!Object.prototype.hasOwnProperty.call(data, key)) return;
            if (input.type === 'checkbox') input.checked = data[key] === true;
            else input.value = data[key] == null ? '' : String(data[key]);
        });
    }
    function notice(root, message) {
        root._userNotice = message;
        writeText(root, '[data-site-status]', message);
        root.querySelector('[data-site-status]')?.setAttribute('data-tone', 'info');
    }
    function forgetPrivate(root) {
        root._userAuthenticated = root._userAccountReady = false;
        pendingPrivate.forEach(function (reading) { reading.obsolete = true; });
        root.querySelectorAll('[data-user-section="profile"] form, [data-user-section="preference"] form, [data-user-section="password"] form').forEach(function (form) {
            form.reset();
            // hidden 的 value 同时也是默认值，reset() 不能清掉上个主体回填的语言和时区。
            form.querySelectorAll('input[type="hidden"]').forEach(function (input) { input.value = ''; });
            form.removeAttribute('data-user-dirty');
        });
        root.querySelectorAll('[data-user-value]').forEach(function (node) { node.textContent = ''; });
        root.querySelector('[data-user-device-list]')?.replaceChildren();
        root.querySelectorAll('[data-user-account-read], [data-user-devices-read]').forEach(function (node) {
            node.removeAttribute('data-site-read');
            node.removeAttribute('data-site-view');
        });
    }
    function confirmSession(source, login) {
        // 同页共用访客身份，先收起旧主体；只有发起登录的组件可以执行作者的成功动作。
        var roots = global.document.querySelectorAll('[data-user-form][data-site-read]');
        var change = sessionChange = {};
        roots.forEach(function (root) {
            root._userChecking = true;
            root._userAfterLogin = login && root === source;
            delete root._userPendingPart;
            if (root._userAuthenticated) forgetPrivate(root);
            show(root, root.getAttribute('data-user-active') || root.getAttribute('data-user-form'), false);
            enable(root);
        });
        // 基座按 URL 合并在途 GET：先丢弃旧会话轮询，再确认新会话，不等待无关资料读取。
        var busy = global.document.querySelector('[data-site-read="/api/site/user/session"][aria-busy="true"]');
        var previous = busy ? global.WPSiteData.refresh(source) : Promise.resolve();
        previous.then(function () {
            if (sessionChange !== change) return;
            sessionChange = null;
            roots.forEach(function (root) { global.WPSiteData.refresh(root); });
        });
    }
    function nextURL(raw) {
        if (!raw || raw.charAt(0) !== '/' || raw.charAt(1) === '/' || /[\\\x00-\x20]/.test(raw)) return '';
        var url = new URL(raw, global.location.href);
        // 导航继续使用已经核对来源的完整 URL，不让规范化后的路径再被当成新地址解析。
        return url.origin === global.location.origin ? url.href : '';
    }
    function renderSession(root, data) {
        if (sessionChange) return;
        var first = !root._userReady;
        var afterLogin = root._userAfterLogin;
        delete root._userAfterLogin;
        root._userChecking = typeof data?.authenticated !== 'boolean' || (!root._userPreviewState && !global.WPSiteSession?.csrfToken);
        root._userReady = !root._userChecking;
        var authenticated = root._userReady && data.authenticated;
        if (!authenticated && root._userAuthenticated) forgetPrivate(root);
        root._userAuthenticated = authenticated;
        var mode = root.getAttribute('data-user-active') || root.getAttribute('data-user-form') || 'login';
        if (first && root._userReady && !root._userPreviewState) {
            var params = new URLSearchParams(global.location.search);
            root.querySelectorAll('[data-user-section="reset"] [name="key"], [data-user-section="reset"] [name="email"]').forEach(function (input) { input.value = params.get(input.name) || ''; });
            if (params.get('key') && params.get('email')) mode = 'reset';
        }
        if ((first || afterLogin) && authenticated && ['login','register'].includes(mode)) mode = 'account';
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
            var targetPart = root.querySelector('[data-user-section="' + mode + '"]');
            if (targetPart && targetPart.focus) targetPart.focus({preventScroll:true});
        }
        if (!root._userPreviewState) notice(root, root._userNotice || '');
        var retry = root.querySelector('[data-user-retry]');
        if (retry) retry.hidden = root._userReady;
    }
    function renderAccount(node, data) {
        var root = owner(node);
        if (!root?._userAuthenticated || !node.hasAttribute('data-site-read') || pendingPrivate.get('account')?.obsolete || !data) return;
        root.querySelectorAll('[data-user-value]').forEach(function (target) {
            var key = target.getAttribute('data-user-value'), value = data[key];
            if (key === 'displayName') value = data.displayName || data.nickname || data.username;
            if (key === 'registeredAt' || key === 'lastLoginTime') value = time(value);
            target.textContent = value == null ? '' : String(value);
        });
        root.querySelectorAll('[data-user-section="profile"] form, [data-user-section="preference"] form').forEach(function (form) { fillForm(form, data); });
        root._userAccountReady=true;enable(root);
    }
    function renderDevices(node, devices) {
        var root = owner(node), host = root && root.querySelector('[data-user-devices]');
        if (!host || !root._userAuthenticated || !node.hasAttribute('data-site-read') || pendingPrivate.get('sessions')?.obsolete || !Array.isArray(devices)) return;
        var list = host.querySelector('[data-user-device-list]'), template = host.querySelector('template[data-user-device]');
        if (!list || !template) return;
        list.replaceChildren();
        devices.forEach(function (device) {
            var row = template.content.firstElementChild.cloneNode(true);
            writeText(row, '[data-device-agent]', device.userAgent || host.getAttribute('data-label-unknown'));
            writeText(row, '[data-device-meta]', [device.ip, device.location, host.getAttribute('data-label-active') + ' ' + time(device.lastActiveAt), host.getAttribute('data-label-created') + ' ' + time(device.createdAt)].filter(Boolean).join(' · '));
            row.querySelector('[data-device-current]').hidden = !device.current;
            var form = row.querySelector('form');
            form.hidden = !!device.current;
            form.querySelector('[name="id"]').value = device.id;
            list.appendChild(row);
        });
        host.querySelector('[data-user-empty]').hidden = devices.length !== 0;
        enable(root);
        // 行内撤销表单从 template 克隆；只把新插入的设备列表交给 HTMX 认领。
        if (devices.length) list.dispatchEvent(new CustomEvent('wb:rescan', {bubbles:true, detail:{el:list}}));
    }
    global.WPSiteData.register('userSession', renderSession);
    global.WPSiteData.register('userAccount', renderAccount);
    global.WPSiteData.register('userDevices', renderDevices);

    function previewLabel(root, state) {
        var label = root.querySelector('[data-user-preview-label="' + state + '"]');
        return label ? label.textContent : '';
    }
    function applyPreviewState(root) {
        var state = root._userPreviewState, mode = root.getAttribute('data-user-active');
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
    function previewAccount(empty) {
        return {username:empty?'':'preview-user',nickname:empty?'':'Alex',displayName:empty?'':'Alex',email:empty?'':'preview@example.invalid',registeredAt:1714521600000,lastLoginTime:1714521600000,
            firstName:'',lastName:'',birthday:'',phone:'',website:'',company:'',country:'',province:'',city:'',postcode:'',gender:0,address:'',bio:'',profileLocale:'',profileTimezone:'',
            theme:'system',locale:'',pageSize:20,timezone:'Asia/Shanghai',profileVisibility:'private',emailNotify:true,smsNotify:false,showOnline:false};
    }
    var previewStates = ['default','loading','empty','unauthenticated','validation-error','service-error','submitting','success','forbidden'];
    global.WPSiteData.registerPreview('userSession', function (root, state) {
        root._userPreviewState = state;
        var mode = root.getAttribute('data-user-active') || root.getAttribute('data-user-form') || 'account';
        if (!root._userReady && state === 'success') { mode = 'account'; root.setAttribute('data-user-active', mode); }
        renderSession(root, {authenticated:state !== 'unauthenticated' && state !== 'forbidden' && (state === 'success' || privateModes.indexOf(mode) >= 0)});
        applyPreviewState(root);
    }, previewStates);
    global.WPSiteData.registerPreview('userAccount', function (node, state) {
        renderAccount(node, previewAccount(state === 'empty'));
    }, previewStates);
    global.WPSiteData.registerPreview('userDevices', function (node, state) {
        renderDevices(node, state === 'empty' ? [] : [{id:'preview-current-device',current:true,userAgent:'Desktop · Preview',ip:'192.0.2.10',location:'',lastActiveAt:1714521600000,createdAt:1714521600000},
            {id:'preview-other-device',current:false,userAgent:'Mobile · Preview',ip:'192.0.2.20',location:'',lastActiveAt:1714521600000,createdAt:1714521600000}]);
    }, previewStates);
    global.document.addEventListener('click', function (event) {
        var retry=event.target.closest('[data-user-retry]');if(retry){var retryRoot=owner(retry);if(retryRoot)global.WPSiteData.refresh(retryRoot);return;}
        var step = event.target.closest('[data-user-register-step]');
        if (step) { var stepRoot = owner(step); if (stepRoot) registerStep(stepRoot, step.getAttribute('data-user-register-step') === 'verify'); return; }
        var button = event.target.closest('[data-user-mode]'), root = owner(button);
        if (root) {
            delete root._userAfterLogin;
            delete root._userPendingPart;
            notice(root, '');
            show(root, button.getAttribute('data-user-mode'), true);
        }
    });
    global.document.addEventListener('site:data:error', function (event) {
        var root = owner(event.target);
        if (!root || sessionChange) return;
        if (event.target !== root) {
            var view = event.target.getAttribute('data-site-view');
            if (!root._userAuthenticated || !view || pendingPrivate.get(view === 'userDevices' ? 'sessions' : 'account')?.obsolete) return;
        }
        if (event.target === root) {
            delete root._userAfterLogin;
            delete root._userPendingPart;
        }
        writeText(root, '[data-site-status]', event.detail?.message);
        root.querySelector('[data-site-status]')?.setAttribute('data-tone', 'error');
        var retry = root.querySelector('[data-user-retry]');
        if (retry) retry.hidden = false;
    });
    global.document.addEventListener('input', function (event) {
        var form = event.target.closest('form');
        if (!form || !owner(form)) return;
        form.setAttribute('data-user-dirty', 'true');
        form._userEdit = (form._userEdit || 0) + 1;
    });
    global.document.addEventListener('submit', function (event) {
        var form = event.target;
        // 只记录编辑代数，不读取提交正文；响应到达期间新输入的值仍是未保存的。
        if (form.matches?.('form[data-user-flow]') && owner(form) && !form.hasAttribute('aria-busy')) form._userSentEdit = form._userEdit;
    }, true);
    global.document.addEventListener('site:action', function (event) {
        var root = owner(event.target), detail = event.detail;
        if (!root || !detail || root.getAttribute('data-component-instance') !== detail.instanceId || publicModes.concat(privateModes).indexOf(detail.part) < 0) return;
        if (privateModes.indexOf(detail.part) >= 0 && !root._userAuthenticated && !root._userPreviewState) {
            root._userPendingPart = detail.part;
            // 局部动作已尝试显示该片段；未确认会话时不能短暂露出私有视图。
            show(root, root.getAttribute('data-user-active') || 'login', false);
            global.WPSiteData.refresh(root);
            return;
        }
        show(root, detail.part, false);
        var part = root.querySelector('[data-user-section="' + root.getAttribute('data-user-active') + '"]');
        if (part && part.focus) part.focus({preventScroll:true});
    });
    function carryEmail(form, target) {
        var email = target?.querySelector('[name="email"]');
        if (email && !target.hasAttribute('data-user-dirty') && form._userEdit === form._userSentEdit) email.value = form.querySelector('[name="email"]').value;
    }
    global.document.addEventListener('write:success', function (event) {
        var form = event.target, root = owner(form);
        if (!root || !form.matches('form[data-user-flow][data-write-session="visitor"]') || !form.getAttribute('hx-post')?.startsWith('/api/site/user/ui/') || global.WPSitePreview?.active) return;
        var receipt = form.querySelector('[data-user-result] > [data-user-receipt][role="status"]');
        if (!receipt || receipt.closest('form') !== form) return;
        var flow = form.getAttribute('data-user-flow');
        var section = form.closest('[data-user-section]');
        if (!section) return;
        // 请求发出后访客可能已经切换表单：会话照实重读，提示与导航不能抢回当前界面。
        var visible = !section.hidden;
        switch (flow) {
        case 'login':
            confirmSession(root, visible);
            break;
        case 'register':
            var queued = receipt.getAttribute('data-user-mail-queued');
            if (queued !== 'true' && queued !== 'false') return;
            carryEmail(form, root.querySelector('[data-user-register-resend]'));
            registerStep(root, true, visible);
            if (visible) notice(root, flowLabel(root, queued === 'true' ? 'activation-sent' : 'activation-mail-failed'));
            break;
        case 'activate':
            registerStep(root, false);
            if (visible) { show(root, 'login', false); notice(root, flowLabel(root, 'activated')); }
            break;
        case 'resend':
            if (visible) notice(root, flowLabel(root, 'activation-sent'));
            break;
        case 'forgot':
            var reset = root.querySelector('[data-user-section="reset"] form');
            carryEmail(form, reset);
            if (visible) {
                show(root, 'reset', false);
                reset?.querySelector('[name="key"]')?.focus();
                notice(root, flowLabel(root, 'reset-sent'));
            }
            break;
        case 'reset':
        case 'logout':
        case 'password':
            if (visible) { show(root, 'login', false); notice(root, receipt.textContent.trim()); }
            confirmSession(root, false);
            break;
        case 'profile':
        case 'preference':
        case 'revoke':
        case 'revoke-others':
            // 同一路旧读取不能覆盖已确认的修改；设备和资料互不等待。
            var devices = ['revoke','revoke-others'].includes(flow);
            var prior = pendingPrivate.get(devices ? 'sessions' : 'account');
            if (prior) prior.obsolete = true;
            if (form._userEdit === form._userSentEdit) form.removeAttribute('data-user-dirty');
            var active = root.getAttribute('data-user-active');
            if (root._userAuthenticated && (devices ? active === 'sessions' : ['account','profile','preference'].includes(active))) show(root, active, false);
            return;
        default:
            return;
        }
        if (form._userEdit === form._userSentEdit) {
            form.removeAttribute('data-user-dirty');
            form.querySelectorAll('input[type="password"], input[name="key"]').forEach(function (input) { input.value = ''; });
        }
    });
    global.__wpSiteUserReady=true;
})(window);
