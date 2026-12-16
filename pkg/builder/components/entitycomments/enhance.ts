    // ---------- 访客评论区：拉取列表与提交发表（含 CSRF 令牌协商） ----------
    interface CommentItem {
        id: number;
        authorName?: string;
        body?: string;
        createdAt?: string | number;
        replies?: CommentItem[];
    }

    function initEntityComments() {
        var hosts = document.querySelectorAll<HTMLElement>('[data-entity-comments]');
        hosts.forEach(function (host) {
            if (host.dataset.ecBound === '1') return;
            host.dataset.ecBound = '1';

            var listEl = host.querySelector<HTMLElement>('[data-ec-list]');
            var formEl = host.querySelector<HTMLFormElement>('[data-ec-form]');
            var inputEl = host.querySelector<HTMLTextAreaElement>('textarea[name="body"]');
            var statusEl = host.querySelector<HTMLElement>('[data-ec-status]');
            var submitBtn = host.querySelector<HTMLButtonElement>('[data-ec-submit]');
            var replyingWrap = host.querySelector<HTMLElement>('[data-ec-replying]');
            var replyLabelEl = host.querySelector<HTMLElement>('[data-ec-reply-label]');
            var cancelReplyBtn = host.querySelector<HTMLButtonElement>('[data-ec-cancel]');

            var listURL = host.dataset.ecListUrl || '';
            var submitURL = host.dataset.ecSubmitUrl || '';
            var sessionURL = host.dataset.ecSessionUrl || '';
            var projectID = host.dataset.ecProjectId || '';
            var entityType = host.dataset.ecEntityType || '';
            var entityID = host.dataset.ecEntityId || '';
            var loginURL = host.dataset.ecLoginUrl || '/login';

            var parentID = 0;
            var csrfToken = '';

            function el(tag: string, cls: string, txt?: string): HTMLElement {
                var n = document.createElement(tag);
                if (cls) n.className = cls;
                if (typeof txt === 'string') n.textContent = txt;
                return n;
            }

            function renderList(items: CommentItem[]) {
                if (!listEl) return;
                listEl.textContent = '';
                if (!items || !items.length) {
                    listEl.appendChild(el('p', 'sky-ec-empty', host.dataset.ecEmpty || ''));
                    return;
                }
                items.forEach(function (item) {
                    var card = el('article', 'sky-ec-item');
                    var meta = el('div', 'sky-ec-meta');
                    var author = el('strong', 'sky-ec-author', item.authorName || '访客');
                    meta.appendChild(author);
                    if (item.createdAt) {
                        meta.appendChild(el('span', 'sky-ec-time', String(item.createdAt)));
                    }
                    card.appendChild(meta);
                    card.appendChild(el('p', 'sky-ec-body', item.body || ''));

                    if (formEl) {
                        var repBtn = el('button', 'sky-ec-reply-btn', host.dataset.ecReplyBtn || 'Reply') as HTMLButtonElement;
                        repBtn.type = 'button';
                        repBtn.addEventListener('click', function () {
                            parentID = item.id || 0;
                            if (replyingWrap && replyLabelEl) {
                                replyLabelEl.textContent = '@' + (item.authorName || String(item.id));
                                replyingWrap.hidden = false;
                            }
                            if (inputEl) inputEl.focus();
                        });
                        card.appendChild(repBtn);
                    }

                    if (item.replies && item.replies.length) {
                        var wrap = el('div', 'sky-ec-replies');
                        item.replies.forEach(function (rep) {
                            var rc = el('article', 'sky-ec-reply');
                            var rm = el('div', 'sky-ec-meta');
                            rm.appendChild(el('strong', 'sky-ec-author', rep.authorName || '访客'));
                            if (rep.createdAt) rm.appendChild(el('span', 'sky-ec-time', String(rep.createdAt)));
                            rc.appendChild(rm);
                            rc.appendChild(el('p', 'sky-ec-body', rep.body || ''));
                            wrap.appendChild(rc);
                        });
                        card.appendChild(wrap);
                    }
                    listEl!.appendChild(card);
                });
            }

            if (listURL && listEl) {
                fetch(listURL, { credentials: 'same-origin' })
                    .then(function (r) {
                        if (!r.ok) throw new Error('fetch');
                        return r.json();
                    })
                    .then(function (payload) {
                        var items = payload && payload.data && payload.data.items ? payload.data.items : [];
                        renderList(items);
                    })
                    .catch(function () {
                        if (statusEl) statusEl.textContent = host.dataset.ecError || '';
                    });
            }

            if (cancelReplyBtn && replyingWrap) {
                cancelReplyBtn.addEventListener('click', function () {
                    parentID = 0;
                    replyingWrap!.hidden = true;
                });
            }

            function syncCSRF(token: string) {
                if (!token) return;
                csrfToken = token;
                var win = window as unknown as { WPSiteSession?: { csrfToken?: string } };
                if (win.WPSiteSession) win.WPSiteSession.csrfToken = token;
            }

            function ensureCSRF(): Promise<string> {
                if (csrfToken) return Promise.resolve(csrfToken);
                var win = window as unknown as { WPSiteSession?: { csrfToken?: string } };
                if (win.WPSiteSession && win.WPSiteSession.csrfToken) {
                    csrfToken = win.WPSiteSession.csrfToken;
                    return Promise.resolve(csrfToken);
                }
                if (!sessionURL) return Promise.resolve('');
                return fetch(sessionURL, { credentials: 'same-origin' })
                    .then(function (r) {
                        syncCSRF(r.headers.get('X-CSRF-Token') || '');
                        return csrfToken;
                    })
                    .catch(function () { return ''; });
            }

            if (formEl && submitURL) {
                formEl.addEventListener('submit', function (e: Event) {
                    e.preventDefault();
                    var body = inputEl ? inputEl.value.trim() : '';
                    if (!body) return;
                    if (submitBtn) submitBtn.disabled = true;
                    ensureCSRF().then(function (token) {
                        var headers: Record<string, string> = { 'Content-Type': 'application/json' };
                        if (token) headers['X-CSRF-Token'] = token;
                        return fetch(submitURL, {
                            method: 'POST',
                            credentials: 'same-origin',
                            headers: headers,
                            body: JSON.stringify({
                                projectId: projectID,
                                entityType: entityType,
                                entityId: entityID,
                                parentId: parentID,
                                body: body
                            })
                        });
                    }).then(function (res) {
                        syncCSRF(res.headers.get('X-CSRF-Token') || '');
                        if (res.status === 403) csrfToken = '';
                        return res.json().catch(function () { return null; }).then(function (data) { return { status: res.status, data: data }; });
                    }).then(function (res) {
                        if (res.status === 401) {
                            if (statusEl) {
                                statusEl.textContent = '';
                                var a = el('a', '', host.dataset.ecLogin || 'Login') as HTMLAnchorElement;
                                a.href = loginURL;
                                statusEl.appendChild(a);
                            }
                            return;
                        }
                        if (res.status >= 400) {
                            if (statusEl) statusEl.textContent = (res.data && res.data.message) || host.dataset.ecError || '';
                            return;
                        }
                        if (inputEl) inputEl.value = '';
                        parentID = 0;
                        if (replyingWrap) replyingWrap.hidden = true;
                        if (statusEl) statusEl.textContent = host.dataset.ecPending || '';
                    }).catch(function () {
                        if (statusEl) statusEl.textContent = host.dataset.ecError || '';
                    }).finally(function () {
                        if (submitBtn) submitBtn.disabled = false;
                    });
                });
            }
        });
    }
