// 仅在调试模式加载。只收固定分类和标量，禁止记录地址、正文、异常文本或 DOM。
(function (host: WBUIGlobalHost) {
    if (host.interactionDebug) return;
    const entries: object[] = [];
    const stages = new Set(['start', 'response', 'success', 'failed', 'discarded', 'stale', 'finish']);
    const reasons = new Set([
        'aborted', 'pagehide', 'superseded', 'detached', 'rebound', 'session', 'region',
        'setup', 'network', 'timeout', 'protocol', 'content-type', 'fragment', 'http',
        'ui-error', 'drawer', 'navigation', 'prepare', 'swap'
    ]);
    let serial = 0;
    function record(entry: object) {
        entries.push(Object.freeze(entry));
        if (entries.length > 200) entries.shift();
    }
    document.addEventListener('wbui:error', () => {
        record({id: ++serial, stage: 'control-error'});
    });
    host.interactionDebug = {
        begin(method) {
            const id = ++serial;
            const started = performance.now();
            const verb = typeof method === 'string' && /^(GET|POST|HEAD|OPTIONS|PUT|PATCH|DELETE)$/i.test(method) ? method.toUpperCase() : 'OTHER';
            return (stage, status, requestID, reason) => {
                if (!stages.has(stage)) return;
                const elapsed = Math.round(performance.now() - started);
                const rid = typeof requestID === 'string' && /^[A-Za-z0-9_.:-]{1,64}$/.test(requestID) ? requestID : undefined;
                record({id, method: verb, stage, elapsed, requestID: rid,
                    status: typeof status === 'number' && Number.isInteger(status) && status >= 100 && status <= 599 ? status : undefined,
                    reason: reason && reasons.has(reason) ? reason : undefined});
            };
        },
        records: () => entries.slice(),
        clear: () => { entries.length = 0; }
    };
})(window as WBUIGlobalHost);
