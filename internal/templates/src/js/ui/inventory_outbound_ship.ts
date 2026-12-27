/* ui/inventory_outbound_ship.ts — 发包抽屉增强：
 *   1. 统一设置实发仓（一键填充所有明细行的 select[name="itemWarehouse"]）
 *   2. 打开抽屉、统一/单行切换实发仓或改实发数量时，拉取该仓+SKU 的可用批次（FIFO 排序）并自动按最早批次预填；
 *      顶部提供「一键确认全部批次 (FIFO)」按钮；无批次或批次余量不足时显示醒目提示
 *   3. 按出库单 ID 隔离的 30 分钟 sessionStorage 草稿自动保存与恢复（含实发仓、实发数、批次分配、承运商、运单号、运费、重量、备注与已选凭证）
 *   4. 监听 write:success 提交成功事件自动清理草稿，支持「清除并重填」
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    const WBUI = global.WBUI as WBUIRuntime;
    const DRAFT_TTL_MS = 30 * 60 * 1000;
    const SAVE_DEBOUNCE_MS = 250;
    const KEY_PREFIX = 'wp:outbound-ship-draft:';

    interface BatchPick {
        batchId: string;
        quantity: number;
    }

    interface BatchOption {
        id: string;
        batchNo: string;
        receivedAt: string;
        remainingQuantity: number;
        baseUnitCost: number;
        currency: string;
    }

    interface DraftItem {
        qty: string;
        warehouseId: string;
        picks?: BatchPick[];
    }

    interface DraftAttachment {
        id: string;
        url: string;
        label: string;
        meta: string;
    }

    interface OutboundShipDraft {
        savedAt: number;
        batchWarehouse: string;
        carrierName: string;
        trackingNo: string;
        shippingCost: string;
        weight: string;
        remark: string;
        items: Record<string, DraftItem>;
        attachments: DraftAttachment[];
    }

    function draftKey(outboundId: string): string {
        return KEY_PREFIX + outboundId;
    }

    function parsePicks(raw: unknown): BatchPick[] {
        if (!Array.isArray(raw)) return [];
        const out: BatchPick[] = [];
        for (const item of raw) {
            if (!item || typeof item !== 'object') continue;
            const rec = item as Record<string, unknown>;
            const batchId = typeof rec.batchId === 'string' ? rec.batchId.trim() : '';
            const quantity = typeof rec.quantity === 'number' && Number.isFinite(rec.quantity) ? Math.trunc(rec.quantity) : 0;
            if (batchId && quantity > 0) {
                out.push({ batchId, quantity });
            }
        }
        return out;
    }

    function parseBatchOptions(payload: unknown): BatchOption[] {
        let arr: unknown = payload;
        if (payload && typeof payload === 'object' && !Array.isArray(payload)) {
            arr = (payload as Record<string, unknown>).data;
        }
        if (!Array.isArray(arr)) return [];
        const out: BatchOption[] = [];
        for (const row of arr) {
            if (!row || typeof row !== 'object') continue;
            const rec = row as Record<string, unknown>;
            const id = typeof rec.id === 'string' ? rec.id.trim() : '';
            const batchNo = typeof rec.batchNo === 'string' ? rec.batchNo.trim() : '';
            const remainingQuantity = typeof rec.remainingQuantity === 'number' && Number.isFinite(rec.remainingQuantity)
                ? Math.max(0, Math.trunc(rec.remainingQuantity))
                : 0;
            const baseUnitCost = typeof rec.baseUnitCost === 'number' && Number.isFinite(rec.baseUnitCost)
                ? rec.baseUnitCost
                : 0;
            const receivedAt = typeof rec.receivedAt === 'string' ? rec.receivedAt : '';
            const currency = typeof rec.currency === 'string' ? rec.currency : 'CNY';
            if (id && remainingQuantity > 0) {
                out.push({ id, batchNo: batchNo || id.slice(0, 8), receivedAt, remainingQuantity, baseUnitCost, currency });
            }
        }
        return out;
    }

    function computeFIFO(batches: BatchOption[], needQty: number): Map<string, number> {
        const alloc = new Map<string, number>();
        let rem = Math.max(0, Math.trunc(needQty));
        for (const b of batches) {
            if (rem <= 0) break;
            const take = Math.min(b.remainingQuantity, rem);
            if (take > 0) {
                alloc.set(b.id, take);
                rem -= take;
            }
        }
        return alloc;
    }

    function formatShortDate(iso: string): string {
        if (!iso) return '';
        return iso.length >= 10 ? iso.slice(0, 10) : iso;
    }

    function readDraft(key: string): OutboundShipDraft | null {
        try {
            const raw = global.sessionStorage?.getItem(key);
            if (!raw) return null;
            const parsed = JSON.parse(raw) as Partial<OutboundShipDraft> | null;
            if (!parsed || typeof parsed !== 'object' || typeof parsed.savedAt !== 'number') {
                global.sessionStorage?.removeItem(key);
                return null;
            }
            if (Date.now() - parsed.savedAt > DRAFT_TTL_MS) {
                global.sessionStorage?.removeItem(key);
                return null;
            }
            const items: Record<string, DraftItem> = {};
            if (parsed.items && typeof parsed.items === 'object') {
                for (const [k, v] of Object.entries(parsed.items)) {
                    if (!v || typeof v !== 'object') continue;
                    const rec = v as Partial<DraftItem>;
                    items[k] = {
                        qty: typeof rec.qty === 'string' ? rec.qty : '',
                        warehouseId: typeof rec.warehouseId === 'string' ? rec.warehouseId : '',
                        picks: parsePicks(rec.picks),
                    };
                }
            }
            return {
                savedAt: parsed.savedAt,
                batchWarehouse: typeof parsed.batchWarehouse === 'string' ? parsed.batchWarehouse : '',
                carrierName: typeof parsed.carrierName === 'string' ? parsed.carrierName : '',
                trackingNo: typeof parsed.trackingNo === 'string' ? parsed.trackingNo : '',
                shippingCost: typeof parsed.shippingCost === 'string' ? parsed.shippingCost : '',
                weight: typeof parsed.weight === 'string' ? parsed.weight : '',
                remark: typeof parsed.remark === 'string' ? parsed.remark : '',
                items,
                attachments: Array.isArray(parsed.attachments) ? parsed.attachments : [],
            };
        } catch {
            return null;
        }
    }

    function writeDraft(key: string, draft: OutboundShipDraft): void {
        try {
            global.sessionStorage?.setItem(key, JSON.stringify(draft));
        } catch {
            // 隐私模式或存储配额不足时静默降级，不阻断发包操作。
        }
    }

    function removeDraft(key: string): void {
        try {
            global.sessionStorage?.removeItem(key);
        } catch {
            // ignore
        }
    }

    function setSelectIfValid(select: HTMLSelectElement | null, value: string): void {
        if (!select) return;
        const hasOption = Array.from(select.options).some(opt => opt.value === value);
        if (!hasOption) return;
        select.value = value;
        WBUI.select?.sync(select);
    }

    function readAttachments(form: HTMLFormElement): DraftAttachment[] {
        const out: DraftAttachment[] = [];
        const seen = new Set<string>();
        const cells = form.querySelectorAll<HTMLElement>('[data-attach-pick] [data-attach-cell]');
        cells.forEach(cell => {
            const id = (cell.getAttribute('data-id') || '').trim();
            if (!id || seen.has(id)) return;
            seen.add(id);
            const link = cell.querySelector<HTMLAnchorElement>('a');
            const img = cell.querySelector<HTMLImageElement>('img');
            const tip = cell.querySelector<HTMLElement>('.attach-file');
            const meta = cell.querySelector<HTMLElement>('.attach-meta');
            out.push({
                id,
                url: link?.getAttribute('href') || img?.getAttribute('src') || '',
                label: img?.alt || tip?.textContent || id,
                meta: meta?.textContent || '',
            });
        });
        if (out.length === 0) {
            form.querySelectorAll<HTMLInputElement>('[data-attach-values] input[name="attachmentIds"]').forEach(inp => {
                const id = inp.value.trim();
                if (!id || seen.has(id)) return;
                seen.add(id);
                out.push({ id, url: '', label: '#' + id, meta: '' });
            });
        }
        return out;
    }

    function restoreAttachments(form: HTMLFormElement, list: DraftAttachment[]): void {
        const pick = form.querySelector<HTMLElement>('[data-attach-pick]');
        if (!pick) return;
        const grid = pick.querySelector<HTMLElement>('[data-attach-grid]');
        const valuesBox = pick.querySelector<HTMLElement>('[data-attach-values]');
        const empty = pick.querySelector<HTMLElement>('[data-attach-empty]');
        if (!grid || !valuesBox) return;

        grid.replaceChildren();
        valuesBox.replaceChildren();
        const name = valuesBox.getAttribute('data-attach-name') || 'attachmentIds';
        const seen = new Set<string>();

        for (const att of list) {
            if (!att || typeof att.id !== 'string' || !att.id.trim() || seen.has(att.id)) continue;
            const id = att.id.trim();
            seen.add(id);

            const cell = document.createElement('figure');
            cell.className = 'attach-cell';
            cell.setAttribute('data-attach-cell', '');
            cell.setAttribute('data-id', id);

            const link = document.createElement('a');
            link.href = att.url || '#';
            link.target = '_blank';
            link.rel = 'noopener';

            const isImage = /\.(png|jpe?g|webp|gif|avif|bmp)$/i.test(att.url || '');
            if (isImage && att.url) {
                const img = document.createElement('img');
                img.alt = att.label || '';
                img.loading = 'lazy';
                img.src = att.url;
                link.appendChild(img);
            } else {
                const tip = document.createElement('span');
                tip.className = 'attach-file';
                tip.textContent = att.label || att.url || id;
                link.appendChild(tip);
            }
            cell.appendChild(link);

            const caption = document.createElement('figcaption');
            caption.className = 'attach-meta';
            caption.textContent = att.meta || (isImage ? att.label || '' : '');
            cell.appendChild(caption);

            const del = document.createElement('button');
            del.type = 'button';
            del.className = 'btn btn-sm btn-ghost attach-del';
            del.setAttribute('data-attach-remove', '');
            del.setAttribute('aria-label', document.body?.getAttribute?.('data-wbs-remove') || '移除');
            del.textContent = '×';
            cell.appendChild(del);

            grid.appendChild(cell);

            const hidden = document.createElement('input');
            hidden.type = 'hidden';
            hidden.name = name;
            hidden.value = id;
            valuesBox.appendChild(hidden);
        }

        if (empty) empty.hidden = seen.size > 0;
    }

    function readRowPicksFromInput(tr: HTMLTableRowElement): BatchPick[] {
        const inp = tr.querySelector<HTMLInputElement>('[data-outbound-batch-input]');
        if (!inp || !inp.value.trim()) return [];
        try {
            return parsePicks(JSON.parse(inp.value));
        } catch {
            return [];
        }
    }

    function collectDraft(form: HTMLFormElement): OutboundShipDraft {
        const val = (sel: string): string => {
            const el = form.querySelector<HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement>(sel);
            return el ? el.value : '';
        };
        const items: Record<string, DraftItem> = {};
        form.querySelectorAll<HTMLTableRowElement>('tr[data-outbound-item-id]').forEach(tr => {
            const itemId = tr.getAttribute('data-outbound-item-id') || tr.querySelector<HTMLInputElement>('input[name="itemId"]')?.value || '';
            if (!itemId) return;
            const qty = tr.querySelector<HTMLInputElement>('input[name="itemShipQty"]')?.value || '';
            const warehouseId = tr.querySelector<HTMLSelectElement>('select[name="itemWarehouse"]')?.value || '';
            const picks = readRowPicksFromInput(tr);
            items[itemId] = { qty, warehouseId, picks };
        });
        return {
            savedAt: Date.now(),
            batchWarehouse: val('[data-outbound-batch-wh]'),
            carrierName: val('input[name="carrierName"]'),
            trackingNo: val('input[name="trackingNo"]'),
            shippingCost: val('input[name="shippingCost"]'),
            weight: val('input[name="weight"]'),
            remark: val('textarea[name="remark"]'),
            items,
            attachments: readAttachments(form),
        };
    }

    function applyDraft(form: HTMLFormElement, draft: OutboundShipDraft): Map<string, BatchPick[]> {
        const restoredPicks = new Map<string, BatchPick[]>();
        const setField = (sel: string, v: string) => {
            const el = form.querySelector<HTMLInputElement | HTMLTextAreaElement>(sel);
            if (el) el.value = v;
        };
        setSelectIfValid(form.querySelector<HTMLSelectElement>('[data-outbound-batch-wh]'), draft.batchWarehouse);
        setField('input[name="carrierName"]', draft.carrierName);
        setField('input[name="trackingNo"]', draft.trackingNo);
        setField('input[name="shippingCost"]', draft.shippingCost);
        setField('input[name="weight"]', draft.weight);
        setField('textarea[name="remark"]', draft.remark);

        form.querySelectorAll<HTMLTableRowElement>('tr[data-outbound-item-id]').forEach(tr => {
            const itemId = tr.getAttribute('data-outbound-item-id') || tr.querySelector<HTMLInputElement>('input[name="itemId"]')?.value || '';
            const saved = itemId ? draft.items[itemId] : undefined;
            if (!saved) return;
            const qtyEl = tr.querySelector<HTMLInputElement>('input[name="itemShipQty"]');
            if (qtyEl && typeof saved.qty === 'string') qtyEl.value = saved.qty;
            setSelectIfValid(tr.querySelector<HTMLSelectElement>('select[name="itemWarehouse"]'), saved.warehouseId || '');
            if (saved.picks && saved.picks.length > 0) {
                restoredPicks.set(itemId, saved.picks);
            }
        });

        if (draft.attachments.length > 0) {
            restoreAttachments(form, draft.attachments);
        }
        return restoredPicks;
    }

    function resetFormToInitial(form: HTMLFormElement): void {
        form.reset();
        const batchWh = form.querySelector<HTMLSelectElement>('[data-outbound-batch-wh]');
        if (batchWh) {
            batchWh.value = '';
            WBUI.select?.sync(batchWh);
        }
        form.querySelectorAll<HTMLSelectElement>('select[name="itemWarehouse"]').forEach(sel => {
            sel.value = '';
            WBUI.select?.sync(sel);
        });
        restoreAttachments(form, []);
    }

    WBUI.registerControl<HTMLFormElement>('[data-outbound-ship-form]', 'OutboundShipForm', (form, signal) => {
        const outboundId = (form.getAttribute('data-outbound-id') || form.querySelector<HTMLInputElement>('input[name="id"]')?.value || '').trim();
        const projectId = (form.querySelector<HTMLInputElement>('input[name="projectId"]')?.value || '').trim();
        const optionsURL = (form.getAttribute('data-batch-options-url') || '/admin/inventory/batches/options').trim();
        const key = outboundId ? draftKey(outboundId) : '';
        const banner = form.querySelector<HTMLElement>('[data-outbound-draft-banner]');
        const clearBtn = form.querySelector<HTMLButtonElement>('[data-outbound-draft-clear]');
        const batchWh = form.querySelector<HTMLSelectElement>('[data-outbound-batch-wh]');
        const fifoConfirmBtn = form.querySelector<HTMLButtonElement>('[data-outbound-fifo-confirm]');
        const fifoStatus = form.querySelector<HTMLElement>('[data-outbound-fifo-status]');

        const msgPickWh = form.getAttribute('data-msg-pick-wh') || '请先选择实发仓';
        const msgNone = form.getAttribute('data-msg-none') || '该仓暂无可用批次，将按仓均价回退';
        const msgLow = form.getAttribute('data-msg-low') || '批次余量不足，差额将按仓均价回退';
        const msgMismatch = form.getAttribute('data-msg-mismatch') || '批次分配总数与实发数不一致';
        const msgDone = form.getAttribute('data-msg-done') || '已按 FIFO 确认全部批次';

        const batchCache = new Map<string, BatchOption[]>();
        const rowSeq = new WeakMap<HTMLTableRowElement, number>();

        let timer: number | undefined;
        let suppressSave = false;

        const cancelSave = () => {
            if (timer !== undefined) {
                global.clearTimeout(timer);
                timer = undefined;
            }
        };

        const scheduleSave = () => {
            if (!key || suppressSave) return;
            cancelSave();
            timer = global.setTimeout(() => {
                timer = undefined;
                if (!form.isConnected) return;
                writeDraft(key, collectDraft(form));
            }, SAVE_DEBOUNCE_MS);
        };

        const fetchBatches = async (warehouseId: string, skuCode: string, forceRefresh = false): Promise<BatchOption[]> => {
            const cacheKey = warehouseId + '|' + skuCode.toUpperCase();
            if (!forceRefresh && batchCache.has(cacheKey)) {
                return batchCache.get(cacheKey) || [];
            }
            const params = new URLSearchParams({
                projectId,
                warehouseId,
                skuCode,
            });
            const resp = await fetch(`${optionsURL}?${params.toString()}`, {
                method: 'GET',
                credentials: 'same-origin',
                headers: { Accept: 'application/json' },
                signal,
            });
            if (!resp.ok) {
                return [];
            }
            const data: unknown = await resp.json();
            const list = parseBatchOptions(data);
            batchCache.set(cacheKey, list);
            return list;
        };

        const syncRowHiddenAndStatus = (tr: HTMLTableRowElement, batches: BatchOption[]): void => {
            const hidden = tr.querySelector<HTMLInputElement>('[data-outbound-batch-input]');
            const summary = tr.querySelector<HTMLElement>('[data-outbound-batch-summary]');
            const warn = tr.querySelector<HTMLElement>('[data-outbound-batch-warn]');
            const qtyEl = tr.querySelector<HTMLInputElement>('input[name="itemShipQty"]');
            const need = Math.max(0, Number.parseInt(qtyEl?.value || '0', 10) || 0);

            const totalAvail = batches.reduce((acc, b) => acc + b.remainingQuantity, 0);
            if (batches.length === 0) {
                if (hidden) hidden.value = '';
                if (summary) summary.textContent = '';
                if (warn) {
                    warn.textContent = msgNone;
                    warn.hidden = false;
                }
                return;
            }

            const picks: BatchPick[] = [];
            let pickedTotal = 0;
            tr.querySelectorAll<HTMLInputElement>('[data-batch-pick-qty]').forEach(inp => {
                const bid = (inp.getAttribute('data-batch-id') || '').trim();
                const q = Math.max(0, Number.parseInt(inp.value || '0', 10) || 0);
                if (bid && q > 0) {
                    picks.push({ batchId: bid, quantity: q });
                    pickedTotal += q;
                }
            });

            if (totalAvail < need) {
                // 批次总量不足时发空串，由服务端先按 FIFO 扣完可用批次、差额回退仓库均价，避免阻断发包。
                if (hidden) hidden.value = '';
                if (summary) summary.textContent = `FIFO ${totalAvail} / ${need}`;
                if (warn) {
                    warn.textContent = `${msgLow} (${totalAvail}/${need})`;
                    warn.hidden = false;
                }
                return;
            }

            if (pickedTotal !== need) {
                if (hidden) hidden.value = '';
                if (summary) summary.textContent = `${pickedTotal} / ${need}`;
                if (warn) {
                    warn.textContent = `${msgMismatch} (${pickedTotal}/${need})`;
                    warn.hidden = false;
                }
                return;
            }

            if (hidden) hidden.value = JSON.stringify(picks);
            if (summary) summary.textContent = `FIFO ${pickedTotal}/${need}`;
            if (warn) {
                warn.textContent = '';
                warn.hidden = true;
            }
        };

        const renderRowBatches = (tr: HTMLTableRowElement, batches: BatchOption[], initialPicks?: BatchPick[]): void => {
            const listBox = tr.querySelector<HTMLElement>('[data-outbound-batch-list]');
            const summary = tr.querySelector<HTMLElement>('[data-outbound-batch-summary]');
            const warn = tr.querySelector<HTMLElement>('[data-outbound-batch-warn]');
            const hidden = tr.querySelector<HTMLInputElement>('[data-outbound-batch-input]');
            const qtyEl = tr.querySelector<HTMLInputElement>('input[name="itemShipQty"]');
            const need = Math.max(0, Number.parseInt(qtyEl?.value || '0', 10) || 0);

            if (!listBox) return;
            listBox.replaceChildren();

            if (batches.length === 0) {
                if (hidden) hidden.value = '';
                if (summary) summary.textContent = '';
                if (warn) {
                    warn.textContent = msgNone;
                    warn.hidden = false;
                }
                return;
            }

            // 优先应用有效的草稿批次分配；否则自动按最早批次 FIFO 分配。
            let allocMap = computeFIFO(batches, need);
            if (initialPicks && initialPicks.length > 0) {
                const byId = new Map(batches.map(b => [b.id, b]));
                const draftMap = new Map<string, number>();
                let validSum = 0;
                let allValid = true;
                for (const p of initialPicks) {
                    const b = byId.get(p.batchId);
                    if (!b || p.quantity <= 0 || p.quantity > b.remainingQuantity) {
                        allValid = false;
                        break;
                    }
                    draftMap.set(p.batchId, p.quantity);
                    validSum += p.quantity;
                }
                if (allValid && validSum === need) {
                    allocMap = draftMap;
                }
            }

            for (const b of batches) {
                const rowEl = document.createElement('div');
                rowEl.className = 'action-row';

                const label = document.createElement('span');
                label.className = 'move-meta';
                const datePart = formatShortDate(b.receivedAt);
                label.textContent = `${b.batchNo} (${b.remainingQuantity} · ${datePart} · ${b.baseUnitCost.toFixed(2)})`;
                rowEl.appendChild(label);

                const qtyInput = document.createElement('input');
                qtyInput.type = 'number';
                qtyInput.className = 'form-input';
                qtyInput.min = '0';
                qtyInput.max = String(b.remainingQuantity);
                qtyInput.step = '1';
                qtyInput.value = String(allocMap.get(b.id) || 0);
                qtyInput.setAttribute('data-batch-pick-qty', '');
                qtyInput.setAttribute('data-batch-id', b.id);
                qtyInput.setAttribute('aria-label', b.batchNo);
                qtyInput.addEventListener('input', () => {
                    syncRowHiddenAndStatus(tr, batches);
                    if (fifoStatus) fifoStatus.hidden = true;
                    scheduleSave();
                }, { signal });
                rowEl.appendChild(qtyInput);

                listBox.appendChild(rowEl);
            }

            syncRowHiddenAndStatus(tr, batches);
        };

        const loadRowBatches = async (
            tr: HTMLTableRowElement,
            opts?: { forceRefresh?: boolean; initialPicks?: BatchPick[] },
        ): Promise<void> => {
            const whId = (tr.querySelector<HTMLSelectElement>('select[name="itemWarehouse"]')?.value || '').trim();
            const skuCode = (tr.getAttribute('data-sku-code') || '').trim();
            const listBox = tr.querySelector<HTMLElement>('[data-outbound-batch-list]');
            const summary = tr.querySelector<HTMLElement>('[data-outbound-batch-summary]');
            const warn = tr.querySelector<HTMLElement>('[data-outbound-batch-warn]');
            const hidden = tr.querySelector<HTMLInputElement>('[data-outbound-batch-input]');

            const nextSeq = (rowSeq.get(tr) || 0) + 1;
            rowSeq.set(tr, nextSeq);

            if (!whId || !skuCode) {
                if (hidden) hidden.value = '';
                listBox?.replaceChildren();
                if (summary) summary.textContent = msgPickWh;
                if (warn) {
                    warn.textContent = '';
                    warn.hidden = true;
                }
                return;
            }

            try {
                const batches = await fetchBatches(whId, skuCode, opts?.forceRefresh === true);
                if (!form.isConnected || rowSeq.get(tr) !== nextSeq) return;
                renderRowBatches(tr, batches, opts?.initialPicks);
            } catch {
                if (!form.isConnected || rowSeq.get(tr) !== nextSeq) return;
                if (hidden) hidden.value = '';
                listBox?.replaceChildren();
                if (summary) summary.textContent = '';
                if (warn) {
                    warn.textContent = msgNone;
                    warn.hidden = false;
                }
            }
        };

        const loadAllRowBatches = async (opts?: { forceRefresh?: boolean; initialPicksByItem?: Map<string, BatchPick[]> }): Promise<void> => {
            const rows = Array.from(form.querySelectorAll<HTMLTableRowElement>('tr[data-outbound-item-id]'));
            await Promise.all(rows.map(tr => {
                const itemId = tr.getAttribute('data-outbound-item-id') || '';
                return loadRowBatches(tr, {
                    forceRefresh: opts?.forceRefresh,
                    initialPicks: opts?.initialPicksByItem?.get(itemId),
                });
            }));
        };

        let restoredPicksByItem: Map<string, BatchPick[]> | undefined;
        if (key) {
            const saved = readDraft(key);
            if (saved) {
                suppressSave = true;
                restoredPicksByItem = applyDraft(form, saved);
                suppressSave = false;
                if (banner) banner.hidden = false;
            }
        }

        // 打开抽屉后自动按已选实发仓预填 FIFO 批次分配（若草稿带有有效手动分配则优先恢复）。
        void loadAllRowBatches({ initialPicksByItem: restoredPicksByItem });

        batchWh?.addEventListener('change', () => {
            const whId = batchWh.value;
            if (!whId) return;
            form.querySelectorAll<HTMLSelectElement>('select[name="itemWarehouse"]').forEach(sel => {
                setSelectIfValid(sel, whId);
            });
            if (fifoStatus) fifoStatus.hidden = true;
            void loadAllRowBatches().then(() => scheduleSave());
        }, { signal });

        fifoConfirmBtn?.addEventListener('click', () => {
            void loadAllRowBatches({ forceRefresh: true }).then(() => {
                if (fifoStatus) {
                    fifoStatus.textContent = msgDone;
                    fifoStatus.hidden = false;
                }
                scheduleSave();
            });
        }, { signal });

        clearBtn?.addEventListener('click', () => {
            cancelSave();
            if (key) removeDraft(key);
            suppressSave = true;
            resetFormToInitial(form);
            suppressSave = false;
            if (banner) banner.hidden = true;
            if (fifoStatus) fifoStatus.hidden = true;
            void loadAllRowBatches();
        }, { signal });

        const onFieldChange = (ev: Event) => {
            const target = ev.target;
            if (!(target instanceof HTMLElement) || !form.contains(target)) return;
            if (target.matches('select[name="itemWarehouse"], input[name="itemShipQty"]')) {
                const tr = target.closest<HTMLTableRowElement>('tr[data-outbound-item-id]');
                if (fifoStatus) fifoStatus.hidden = true;
                if (tr) {
                    void loadRowBatches(tr).then(() => scheduleSave());
                    return;
                }
            }
            if (target.matches('input[name="carrierName"], input[name="trackingNo"], input[name="shippingCost"], input[name="weight"], textarea[name="remark"], [data-outbound-batch-wh]')) {
                scheduleSave();
            }
        };
        form.addEventListener('input', onFieldChange, { signal });
        form.addEventListener('change', onFieldChange, { signal });

        const attachValues = form.querySelector<HTMLElement>('[data-attach-values]');
        let observer: MutationObserver | null = null;
        if (attachValues && typeof global.MutationObserver === 'function') {
            observer = new global.MutationObserver(() => scheduleSave());
            observer.observe(attachValues, { childList: true, subtree: true });
        }

        const clearOnSuccess = (ev: Event) => {
            const detail = (ev as CustomEvent<{ owner?: Element }>).detail;
            if (detail?.owner && detail.owner !== form) return;
            cancelSave();
            if (key) removeDraft(key);
            if (banner) banner.hidden = true;
        };
        form.addEventListener('write:success', clearOnSuccess, { signal });
        document.addEventListener('write:success', clearOnSuccess, { signal });

        signal.addEventListener('abort', () => {
            cancelSave();
            observer?.disconnect();
        }, { once: true });
    });
})(window as WBUIGlobalHost);
