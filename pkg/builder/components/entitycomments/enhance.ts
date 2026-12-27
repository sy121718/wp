    // ---------- 访客评论区：拉取列表、实时评分分布与提交发表（含 CSRF 令牌协商） ----------
    interface CommentItem {
        id: number;
        authorName?: string;
        rating?: number;
        verifiedPurchase?: boolean;
        body?: string;
        createdAt?: string | number;
        replies?: CommentItem[];
    }

    interface RatingTier {
        stars: number;
        count: number;
        pct: number;
    }

    interface RatingSummary {
        average: number;
        total: number;
        tiers?: RatingTier[];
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
            var rateWrap = host.querySelector<HTMLElement>('[data-ec-rate-wrap]');
            var starBtns = host.querySelectorAll<HTMLButtonElement>('[data-ec-star]');
            var ratingBox = host.querySelector<HTMLElement>('[data-ec-rating-box]');
            var ratingScoreEl = host.querySelector<HTMLElement>('[data-ec-score]');
            var ratingStarsEl = host.querySelector<HTMLElement>('[data-ec-stars]');
            var ratingTotalEl = host.querySelector<HTMLElement>('[data-ec-total]');
            var ratingBarsEl = host.querySelector<HTMLElement>('[data-ec-bars]');

            var listURL = host.dataset.ecListUrl || '';
            var submitURL = host.dataset.ecSubmitUrl || '';
            var sessionURL = host.dataset.ecSessionUrl || '';
            var projectID = host.dataset.ecProjectId || '';
            var entityType = host.dataset.ecEntityType || '';
            var entityID = host.dataset.ecEntityId || '';
            var loginURL = host.dataset.ecLoginUrl || '/login';

            var parentID = 0;
            var selectedRating = 0;
            var commentsEnabled = true;
            var csrfToken = '';

            function el(tag: string, cls: string, txt?: string): HTMLElement {
                var n = document.createElement(tag);
                if (cls) n.className = cls;
                if (typeof txt === 'string') n.textContent = txt;
                return n;
            }

            function formatStars(score: number): string {
                var filled = Math.max(0, Math.min(5, Math.round(score)));
                var out = '';
                for (var i = 0; i < 5; i++) {
                    out += i < filled ? '★' : '☆';
                }
                return out;
            }

            function syncStarButtons() {
                if (rateWrap) {
                    rateWrap.hidden = parentID > 0;
                }
                starBtns.forEach(function (btn) {
                    var val = parseInt(btn.dataset.ecStar || '0', 10);
                    var active = val > 0 && val <= selectedRating;
                    btn.classList.toggle('is-active', active);
                    btn.setAttribute('aria-pressed', val === selectedRating ? 'true' : 'false');
                });
            }

            starBtns.forEach(function (btn) {
                btn.addEventListener('click', function () {
                    var val = parseInt(btn.dataset.ecStar || '0', 10);
                    if (val < 1 || val > 5) return;
                    selectedRating = selectedRating === val ? 0 : val;
                    syncStarButtons();
                });
            });

            function renderRatingSummary(summary?: RatingSummary) {
                if (!ratingBox) return;
                if (!summary || !summary.total || summary.total <= 0) {
                    ratingBox.hidden = true;
                    return;
                }
                ratingBox.hidden = false;
                if (ratingScoreEl) {
                    ratingScoreEl.textContent = Number(summary.average || 0).toFixed(1);
                }
                if (ratingStarsEl) {
                    ratingStarsEl.textContent = formatStars(summary.average || 0);
                }
                if (ratingTotalEl) {
                    var revUnit = host.dataset.ecRevUnit || '条评价';
                    ratingTotalEl.textContent = String(summary.total) + ' ' + revUnit;
                }
                if (ratingBarsEl) {
                    ratingBarsEl.textContent = '';
                    var starUnit = host.dataset.ecStarUnit || '星';
                    var tiers = summary.tiers || [];
                    tiers.forEach(function (tier) {
                        var row = el('div', 'sky-ec-bar-row');
                        row.appendChild(el('span', 'sky-ec-bar-label', String(tier.stars) + starUnit));
                        var track = el('span', 'sky-ec-bar-track');
                        var fill = el('span', 'sky-ec-bar-fill');
                        var pct = Math.max(0, Math.min(100, Number(tier.pct || 0)));
                        fill.style.width = pct + '%';
                        track.appendChild(fill);
                        row.appendChild(track);
                        row.appendChild(el('span', 'sky-ec-bar-cnt', String(tier.count || 0)));
                        ratingBarsEl!.appendChild(row);
                    });
                }
            }

            function renderList(items: CommentItem[]) {
                if (formEl) {
                    formEl.hidden = !commentsEnabled;
                }
                if (!listEl) return;
                listEl.textContent = '';
                if (!commentsEnabled) {
                    listEl.appendChild(el('p', 'sky-ec-closed', host.dataset.ecClosed || ''));
                    if (!items || !items.length) return;
                } else if (!items || !items.length) {
                    listEl.appendChild(el('p', 'sky-ec-empty', host.dataset.ecEmpty || ''));
                    return;
                }
                items.forEach(function (item) {
                    var card = el('article', 'sky-ec-item');
                    var meta = el('div', 'sky-ec-meta');
                    var author = el('strong', 'sky-ec-author', item.authorName || host.dataset.ecGuest || '访客');
                    meta.appendChild(author);
                    if (item.verifiedPurchase) {
                        meta.appendChild(el('span', 'sky-ec-verified', host.dataset.ecVerified || '已购认证'));
                    }
                    if (item.rating && item.rating >= 1 && item.rating <= 5) {
                        var stars = el('span', 'sky-ec-item-stars', formatStars(item.rating));
                        stars.setAttribute('aria-label', String(item.rating) + (host.dataset.ecStarUnit || '星'));
                        meta.appendChild(stars);
                    }
                    if (item.createdAt) {
                        meta.appendChild(el('span', 'sky-ec-time', String(item.createdAt)));
                    }
                    card.appendChild(meta);
                    card.appendChild(el('p', 'sky-ec-body', item.body || ''));

                    if (formEl && commentsEnabled) {
                        var repBtn = el('button', 'sky-ec-reply-btn btn btn-ghost btn-sm', host.dataset.ecReplyBtn || 'Reply') as HTMLButtonElement;
                        repBtn.type = 'button';
                        repBtn.addEventListener('click', function () {
                            parentID = item.id || 0;
                            if (replyingWrap && replyLabelEl) {
                                replyLabelEl.textContent = '@' + (item.authorName || String(item.id));
                                replyingWrap.hidden = false;
                            }
                            syncStarButtons();
                            if (inputEl) inputEl.focus();
                        });
                        card.appendChild(repBtn);
                    }

                    if (item.replies && item.replies.length) {
                        var wrap = el('div', 'sky-ec-replies');
                        item.replies.forEach(function (rep) {
                            var rc = el('article', 'sky-ec-reply');
                            var rm = el('div', 'sky-ec-meta');
                            rm.appendChild(el('strong', 'sky-ec-author', rep.authorName || host.dataset.ecGuest || '访客'));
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
                        var data = payload && payload.data ? payload.data : {};
                        commentsEnabled = data.commentsEnabled !== false;
                        renderRatingSummary(data.ratingSummary);
                        renderList(data.items || []);
                    })
                    .catch(function () {
                        if (statusEl) statusEl.textContent = host.dataset.ecError || '';
                    });
            }

            if (cancelReplyBtn && replyingWrap) {
                cancelReplyBtn.addEventListener('click', function () {
                    parentID = 0;
                    replyingWrap!.hidden = true;
                    syncStarButtons();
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
                    if (!commentsEnabled) return;
                    var body = inputEl ? inputEl.value.trim() : '';
                    if (!body) return;
                    if (submitBtn) submitBtn.disabled = true;
                    ensureCSRF().then(function (token) {
                        var headers: Record<string, string> = { 'Content-Type': 'application/json' };
                        if (token) headers['X-CSRF-Token'] = token;
                        var payload: Record<string, unknown> = {
                            projectId: projectID,
                            entityType: entityType,
                            entityId: entityID,
                            parentId: parentID,
                            body: body,
                            locale: (document.documentElement.lang || '').trim()
                        };
                        if (parentID === 0 && selectedRating >= 1 && selectedRating <= 5) {
                            payload.rating = selectedRating;
                        }
                        return fetch(submitURL, {
                            method: 'POST',
                            credentials: 'same-origin',
                            headers: headers,
                            body: JSON.stringify(payload)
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
                        selectedRating = 0;
                        if (replyingWrap) replyingWrap.hidden = true;
                        syncStarButtons();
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
