const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const { webcrypto } = require('node:crypto');

async function preview(sections) {
    const draft = { title: '展厅', description: '新品系列', keyword: '新品', palette: {}, sections };
    const stream = [{ kind: 'text', text: JSON.stringify(draft) }, { kind: 'done' }]
        .map(event => 'data: ' + JSON.stringify(event)).join('\n');
    const generate = {};
    const controls = {
        textarea: { value: '展厅', addEventListener() {} },
        article: { replaceChildren() {}, append() {} },
        iframe: {}, '[data-apply]': {}, '[data-generate]': generate,
    };
    const dialog = { dataset: {}, querySelector: key => controls[key], addEventListener() {} };
    const contracts = fs.readFileSync(__dirname + '/generated-contracts.js', 'utf8').replace(/export const/g, 'const');
    const source = fs.readFileSync(__dirname + '/page-writer.js', 'utf8')
        .replace(/import\s*\{wbText as (\w+)\}\s*from[^;]+;/, 'const $1 = (_, text) => text;')
        .replace(/import\s*\{motionChoices as (\w+)\}\s*from[^;]+;/, 'const $1 = motionChoices;')
        .replace(/export\s*\{(\w+) as installPageWriter\};?/, '$1');
    const install = vm.runInNewContext(contracts + "\n" + source, {
        crypto: webcrypto, AbortController, document: { createElement: () => ({}) },
        fetch: async () => ({ ok: true, headers: { get: () => 'text/event-stream' }, text: async () => stream }),
    });
    let output;
    install(dialog, { doc: { root: [], settings: {} } }, h => h, 1, editor => { output = editor.doc; });
    await generate.onclick();
    assert.ok(output);
    return JSON.parse(JSON.stringify(output));
}

const hero = { entrance: 'fade-in-up', children: [{ type: 'headline', text: '新品展厅' }] };
const text = { type: 'text', text: '秋季系列' };
const interaction = node => node.props.advanced?.interaction;

test('首屏、未指定和未知动效保持静态，嵌套分组及自定义参数不透传', async () => {
    const injected = { interaction: { entrance: 'zoom-in' } };
    const doc = await preview([hero, { children: [text] },
        { motion: 'rise', scrollStory: 'stage', entrance: 'junk', advanced: injected, children: [
            { type: 'group', entrance: 'mask-in', children: [{ ...text, hoverEffect: 'press', activeEffect: {}, loopEffect: ['float'], advanced: injected }] },
        ] }]);
    assert.doesNotMatch(JSON.stringify(doc), /interaction|zoom-in|motion/);
});

test('外层入场与直接子项错峰滚动使用原生交互，保留已有样式', async () => {
    const doc = await preview([hero, { entrance: 'fade-in-up', entranceEasing: 'soft', children: [text] },
        { entrance: 'mask-in', entranceEasing: 'junk', children: [text] },
        { motion: 'stagger', scrollStory: 'rise', entrance: 'zoom-in', layout: 'three', children: [
            { ...text, hoverEffect: 'lift', activeEffect: 'press' }, { type: 'divider' }, { type: 'group', children: [text] },
        ] }]);
    const [, rise, mask, stagger] = doc.root[0].children;
    assert.deepEqual(interaction(rise), { scrollReveal: 'reveal', entrance: 'fade-in-up', entranceEasing: 'soft' });
    assert.deepEqual(interaction(mask), { scrollReveal: 'reveal', entrance: 'mask-in' });
    assert.equal(interaction(stagger), undefined);
    const items = stagger.children[0].children;
    assert.equal(interaction(items[0]).hoverEffect, undefined);
    const target=items[0].children[0];
    assert.equal(interaction(target).animationTracks, undefined);
    assert.equal(interaction(target).hoverEffect, 'lift');
    assert.equal(interaction(target).activeEffect, 'press');
    assert.equal(target.props.advanced.fontSize.desktop, '17px');
    assert.equal(interaction(items[2].children[0]), undefined);
    assert.deepEqual(items.map(item => interaction(item).animationTracks[0].scroll), [
        { scrub: true, start: 'cover 0%', end: 'cover 32%' },
        { scrub: true, start: 'cover 4%', end: 'cover 36%' },
        { scrub: true, start: 'cover 8%', end: 'cover 40%' },
    ]);
    const [track] = interaction(items[0]).animationTracks;
    assert.equal(track.name, 'arrival');
    assert.deepEqual(track.frames, [
        { offset: 0, opacity: '0.18', transform: 'translateY(54px)' },
        { offset: 100, opacity: '1', transform: 'translateY(0px)' },
    ]);
});

test('首屏允许显式装饰交互，后续区块滚动叙事优先于入场', async () => {
    const doc = await preview([
        { ...hero, motion: 'stagger', scrollStory: 'zoom', children: [
            ...hero.children, { type: 'icon', name: 'leaf', loopEffect: 'float', pointerEffect: 'tilt' },
        ] },
        { scrollStory: 'parallax', entrance: 'mask-in', children: [text] },
    ]);
    const [first, story] = doc.root[0].children;
    assert.equal(interaction(first), undefined);
    assert.deepEqual(interaction(first.children[0].children[1]), { loopEffect: 'float', pointerEffect: 'tilt' });
    assert.deepEqual(interaction(story), { scrollStory: 'parallax' });
});

test('逐项核对构建器登记的入场、曲线、滚动和微交互', async () => {
    const contracts = fs.readFileSync(__dirname + '/generated-contracts.js', 'utf8').replace(/export const/g, 'const');
    const choices = vm.runInNewContext(contracts + '\nmotionChoices');
    for (const [field, values] of Object.entries(choices)) {
        const outer = ['entrance', 'entranceEasing', 'scrollStory'].includes(field);
        for (let i = 0; i < values.length; i += 11) {
            const batch = values.slice(i, i + 11);
            const sections = batch.map(value => {
                const props = { [field]: value };
                if (field === 'entranceEasing') props.entrance = 'fade-in';
                return outer ? { ...props, children: [text] } : { children: [{ ...text, ...props }] };
            });
            const doc = await preview([hero, ...sections]);
            batch.forEach((value, j) => {
                const section = doc.root[0].children[j + 1];
                const result = interaction(outer ? section : section.children[0].children[0]);
                assert.equal(result?.[field], field === 'scrollStory' && value === 'stage' ? undefined : value, field + '/' + value);
            });
        }
    }
});

test('原生 button 叶子使用 advanced 配色且不输出废弃键', async () => {
    const doc = await preview([
        hero,
        { tone: 'ink', children: [
            { type: 'button', text: '预约咨询', href: '/contact', variant: 'solid', size: 'lg' },
            { type: 'button', text: '查看参数', anchor: 'specs', variant: 'outline' },
        ] },
    ]);
    const [solid, outline] = doc.root[0].children[1].children[0].children;
    assert.equal(solid.type, 'core.button');
    assert.equal(solid.props.action, 'internal');
    assert.equal(solid.props.value, '/contact');
    assert.equal(solid.props.variant, 'solid');
    assert.equal(solid.props.size, 'lg');
    assert.equal(solid.props.bg, undefined);
    assert.equal(solid.props.textColor, undefined);
    assert.ok(solid.props.advanced.backgroundColor.desktop);
    assert.ok(solid.props.advanced.color.desktop);
    assert.equal(outline.type, 'core.button');
    assert.equal(outline.props.action, 'anchor');
    assert.equal(outline.props.value, 'specs');
    assert.equal(outline.props.variant, 'outline');
    assert.equal(outline.props.advanced.backgroundColor, undefined);
    assert.ok(outline.props.advanced.color.desktop);
});
