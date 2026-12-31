const test = require('node:test');
const assert = require('node:assert/strict');
const { env } = require('./write-base-test-env.cjs');

test('请求代数默认隔离迟到网络失败，不需要 latest 开关', async () => {
    const e = env(), old = e.start(), latest = e.start();
    await e.error(old);
    assert.equal(e.status.textContent, ''); assert.equal(e.toasts.length, 0);
    assert.equal(e.form.getAttribute('aria-busy'), 'true');
    await e.error(latest);
    assert.equal(e.status.textContent, '暂时无法确认是否保存成功。请先查看最新记录，避免重复提交。');
    assert.equal(e.toasts.length, 1);
    assert.equal(e.form.getAttribute('aria-busy'), null);
});

test('较新请求失败后旧请求收尾不能覆盖结论或重复提示', async () => {
    const e = env(), old = e.start(), latest = e.start();
    await e.error(latest);
    assert.equal(e.form.getAttribute('aria-busy'), 'true');
    await e.error(old);
    assert.equal(e.toasts.length, 1);
    assert.equal(e.form.getAttribute('aria-busy'), null);
});

test('owner 或成功目标已移除时，网络失败无界面与导航副作用', async () => {
    for (const removed of ['owner', 'target']) {
        const e = env({ 'data-write-reload': '' });
        const call = e.start();
        (removed === 'owner' ? e.form : e.target).isConnected = false;
        await e.error(call);
        assert.equal(e.status.textContent, ''); assert.equal(e.toasts.length, 0);
        assert.deepEqual(e.nav, []); assert.equal(e.events.length, 0);
        assert.equal(e.form.getAttribute('aria-busy'), null);
    }
});

test('未开始请求的 finally 不影响其他活动请求', async () => {
    const e = env(), running = e.start(), cancelled = e.start({signal:AbortSignal.abort()});
    assert.equal(await cancelled.done, false);
    assert.equal(e.form.getAttribute('aria-busy'), 'true');
    assert.equal(await e.finish(running), true);
    assert.equal(e.form.getAttribute('aria-busy'), null);
});
