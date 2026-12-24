// 仅在调试模式加载。时间线只保留标量，不持有表单、DOM、地址、请求头或响应正文。
(function (host: WBUIGlobalHost) {
    const entries: object[] = [];
    let serial = 0;
    host.interactionDebug = {
        begin(method) {
            const id = ++serial;
            const started = performance.now();
            const verb = /^(GET|POST|HEAD|OPTIONS|PUT|PATCH|DELETE)$/i.test(method) ? method.toUpperCase() : 'OTHER';
            return (stage, status, requestID) => {
                const elapsed = Math.round(performance.now() - started);
                const rid = requestID && /^[A-Za-z0-9_.:-]{1,64}$/.test(requestID) ? requestID : undefined;
                entries.push(Object.freeze({id, method: verb, stage, elapsed, status, requestID: rid}));
                if (entries.length > 200) entries.shift();
            };
        },
        records: () => entries.slice(),
        clear: () => { entries.length = 0; }
    };
})(window as WBUIGlobalHost);
