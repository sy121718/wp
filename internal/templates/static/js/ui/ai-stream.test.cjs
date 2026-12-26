const test = require('node:test');
const assert = require('node:assert/strict');

test('AI 流按字节切分仍保留中文、换行和事件边界，跳过坏帧', async () => {
    const {readEvents} = await import('./ai-stream.js');
    const input = ': ping\r\n\r\ndata: null\n\ndata: []\n\ndata: {bad}\n\n' +
        'data: {"kind":"text",\r\ndata: "text":"繁星🌟"}\r\n\r\n' +
        'data: {"kind":"done"}\n\ndata: {"kind":"unfinished"}';
    const body = new ReadableStream({
        start(controller) {
            for (const byte of new TextEncoder().encode(input)) controller.enqueue(Uint8Array.of(byte));
            controller.close();
        }
    });
    const frames = [];
    await readEvents(body,new AbortController().signal,frame=>frames.push(frame));
    assert.deepEqual(frames,[{kind:'text',text:'繁星🌟'},{kind:'done'}]);
    assert.equal(body.locked,false);
});

test('停止后忽略同批后续事件并释放读取器', async () => {
    const {readEvents} = await import('./ai-stream.js');
    const request = new AbortController();
    let cancelled = false, count = 0;
    const body = new ReadableStream({
        start(controller) { controller.enqueue(new TextEncoder().encode('data: {}\n\ndata: {}\n\n')); },
        cancel() { cancelled = true; }
    });
    await readEvents(body,request.signal,()=>{count++;request.abort()});
    assert.equal(count,1);
    assert.equal(cancelled,true);
    assert.equal(body.locked,false);
});
