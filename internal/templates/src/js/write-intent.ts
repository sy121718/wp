// 后台同源页面共用操作标识。账号只用于隔离本地记录，权限、归属和请求一致性仍由服务端核验。
(function (ui: WBUIRuntime) {
    interface Entry {
        key: string;
        created: number;
        completed?: number;
    }
    const windowMs = 24 * 60 * 60 * 1000;
    const nextIntent = new WeakMap<Element, string>();
    const local = new WeakMap<Element, Map<string, Entry>>();
    const words = document.getElementById('words-form')?.dataset;

    function uuid(): string {
        const bytes = crypto.getRandomValues(new Uint8Array(16));
        bytes[6] = bytes[6] & 15 | 64;
        bytes[8] = bytes[8] & 63 | 128;
        const hex = Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('');
        return [hex.slice(0, 8), hex.slice(8, 12), hex.slice(12, 16), hex.slice(16, 20), hex.slice(20)].join('-');
    }

    async function digest(data: ArrayBuffer) {
        const hash = await crypto.subtle.digest('SHA-256', data);
        return Array.from(new Uint8Array(hash), b => b.toString(16).padStart(2, '0')).join('');
    }

    async function fingerprint(actor: string, action: string, body: BodyInit | undefined) {
        const url = new URL(action, document.baseURI);
        const data: unknown[] = [actor, url.pathname, url.search];
        if (typeof body === 'string') {
            data.push('json', body);
        } else if (body instanceof URLSearchParams || body instanceof FormData) {
            data.push(body instanceof FormData ? 'multipart' : 'form');
            // 令牌会轮换，表单顺序会随布局变化。同名值的提交顺序有业务含义。
            const entries = Array.from(body.entries()).filter(([name]) => name !== 'csrf_token');
            entries.sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0);
            for (const [name, value] of entries) {
                data.push(typeof value === 'string' ? [name, value] :
                    [name, value.name, value.type, await digest(await value.arrayBuffer())]);
            }
        } else {
            throw new Error('Unsupported request body');
        }
        return digest(new TextEncoder().encode(JSON.stringify(data)).buffer);
    }

    // 相同对象仓库上的读写事务由浏览器串行执行，等到事务提交后才允许发送。
    async function update(id: string, change: (entry?: Entry) => Entry | undefined): Promise<Entry | undefined> {
        const db = await new Promise<IDBDatabase>((resolve, reject) => {
            const open = indexedDB.open('gowp-write-intents', 1);
            open.onupgradeneeded = () => open.result.createObjectStore('requests').createIndex('completed', 'completed');
            open.onerror = () => reject(open.error);
            open.onsuccess = () => resolve(open.result);
        });
        try {
            return await new Promise<Entry | undefined>((resolve, reject) => {
                const tx = db.transaction('requests', 'readwrite');
                const store = tx.objectStore('requests');
                let result: Entry | undefined;
                tx.onabort = () => reject(tx.error);
                tx.oncomplete = () => resolve(result);
                const get = store.get(id);
                get.onsuccess = () => {
                    result = change(get.result);
                    if (result) store.put(result, id);
                    else store.delete(id);
                };
                // 只清理已确认的旧操作。超期未确认的键不能自动换新。
                const expired = store.index('completed').openCursor(IDBKeyRange.upperBound(Date.now() - windowMs));
                expired.onsuccess = () => {
                    const cursor = expired.result;
                    if (cursor) {
                        if (cursor.primaryKey !== id) cursor.delete();
                        cursor.continue();
                    }
                };
            });
        } finally {
            db.close();
        }
    }

    ui.writeIntent = async (owner, actor, action, body) => {
        // 非安全来源没有 Web Crypto 摘要能力，须明确确认仅当前表单有保护。
        let id: string | undefined;
        let current: Entry | undefined;
        if (window.isSecureContext) {
            id = await fingerprint(actor, action, body);
        } else {
            if (!local.has(owner)) {
                const ok = await new Promise<boolean>(resolve => ui.confirm(
                    words?.uiLocalIntent || '当前连接仅能保护本页重试。请勿跨页面重复提交。是否继续？',
                    () => resolve(true), {onCancel: () => resolve(false)}));
                if (!ok) return;
                local.set(owner, new Map());
            }
            current = local.get(owner)?.get(action);
        }
        function claim(old?: Entry): Entry {
            if (old && old.key !== nextIntent.get(owner) &&
                (!old.completed || Date.now() - old.completed < windowMs)) return old;
            return {key: uuid(), created: Date.now()};
        }
        const entry = id ? await update(id, claim) : claim(current);
        if (!entry) throw new Error('Missing intent');
        if (!id) local.get(owner)!.set(action, entry);
        nextIntent.delete(owner);
        return {
            key: entry.key,
            blocked: entry.completed ? 'completed' : Date.now() - entry.created >= windowMs ? 'expired' : undefined,
            startNew() { nextIntent.set(owner, entry.key); },
            async finish(accepted: boolean) {
                // 旧页面的迟到响应不得修改另一页面已经发起的新操作。
                const settle = (old?: Entry) => {
                    if (!old || old.key !== entry.key || old.completed) return old;
                    return accepted ? {...old, completed: Date.now()} : undefined;
                };
                if (id) await update(id, settle);
                else {
                    const records = local.get(owner)!;
                    const result = settle(records.get(action));
                    if (result) records.set(action, result);
                    else records.delete(action);
                }
            }
        };
    };
})(window.WBUI as WBUIRuntime);
