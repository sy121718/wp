const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function stripModuleSyntax(src) {
    const exported = [];
    const body = src
        .replace(/\bimport\s*\{([\s\S]*?)\}\s*from\s*["'][^"']+["']\s*;?/g, function (_, bindings) {
            return bindings.split(',').map(function (part) {
                const m = part.trim().match(/^([A-Za-z_$][\w$]*)\s+as\s+([A-Za-z_$][\w$]*)$/);
                return m ? 'var ' + m[2] + ' = typeof ' + m[1] + ' !== "undefined" ? ' + m[1] + ' : undefined;' : '';
            }).join('');
        })
        .replace(/\bexport\s*\{([\s\S]*?)\}\s*;?/g, function (_, list) {
            list.split(',').forEach(function (part) {
                const m = part.trim().match(/^([A-Za-z_$][\w$]*)\s+as\s+([A-Za-z_$][\w$]*)$/);
                if (m) exported.push([m[2], m[1]]);
                else if (part.trim()) exported.push([part.trim(), part.trim()]);
            });
            return '';
        })
        .replace(/\bexport\s+(?=(?:async\s+)?(?:function|const|var|let|class)\b)/g, '');
    const assign = exported.map(function (pair) {
        return 'globalThis[' + JSON.stringify(pair[0]) + ']=' + pair[1] + ';';
    }).join('');
    return '(function(){\n' + body + '\n' + assign + '\n})();';
}

const source = stripModuleSyntax(fs.readFileSync(__dirname + '/media-url.js', 'utf8'));
const context = vm.createContext({ URL }); vm.runInContext(source, context);
const normalize = context.normalizeMediaURL;
const base = 'https://media.example.test/shop/storage';

test('媒体库与历史相对路径按可信媒体基址补成完整地址', () => {
 for (const value of ['483.jpg', '/storage/483.jpg', 'storage/483.jpg']) assert.equal(normalize(value, base), base + '/483.jpg');
 assert.equal(normalize('/storage/483.jpg?v=2#photo', base), base + '/483.jpg?v=2#photo');
});
test('外链不因 storage 路径被替换域名，协议相对补完整协议', () => {
 assert.equal(normalize('https://external.test/storage/483.jpg', base), 'https://external.test/storage/483.jpg');
 assert.equal(normalize('//external.test/483.jpg', base), 'https://external.test/483.jpg');
});
test('拒绝危险协议、路径越界及缺少可信媒体基址的相对地址', () => {
 for (const value of ['javascript:alert(1)', 'data:image/png;base64,AAAA', 'blob:https://host/id', '../secret', '/uploads/a.jpg', '/storage/../secret', '/storage/%2e%2e/secret', 'https://user:pass@host/a.jpg']) assert.equal(normalize(value, base), '', value);
 assert.equal(normalize('/storage/483.jpg', ''), '');
});
test('视频、音频、字幕文件不创建图片预览', () => {
 assert.equal(context.mediaPreviewKind('https://media.test/a.mp4', 'props.url'), 'video');
 assert.equal(context.mediaPreviewKind('https://media.test/a.mp3', 'props.url'), 'audio');
 assert.equal(context.mediaPreviewKind('https://media.test/a.vtt', 'props.captionsSrc'), 'file');
 assert.equal(context.mediaPreviewKind('https://media.test/a.png', 'props.src'), 'image');
});
