const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const { pathToFileURL } = require('node:url');

async function loadStickyGuard() {
    const modPath = path.resolve(__dirname, 'assets/js/editor/methods/controls/sticky-guard.js');
    return import(pathToFileURL(modPath).href);
}

test('isNodeSticky 识别容器/原子开关与 position:sticky', async () => {
    const { isNodeSticky } = await loadStickyGuard();

    assert.equal(isNodeSticky({ id: 'n1', type: 'core.container', props: { advanced: { interaction: { sticky: true } } } }), true);
    assert.equal(isNodeSticky({ id: 'n2', type: 'core.heading', props: { advanced: { interaction: { sticky: true } } } }), true);
    assert.equal(isNodeSticky({ id: 'n3', type: 'core.heading', props: { advanced: { position: { desktop: 'sticky' } } } }), true);
    assert.equal(isNodeSticky({ id: 'n4', type: 'core.heading', props: { advanced: { position: { tablet: 'sticky' } } } }, 'tablet'), true);
    assert.equal(isNodeSticky({ id: 'n5', type: 'core.container', props: { advanced: { interaction: { sticky: false } } } }), false);
    assert.equal(isNodeSticky({ id: 'n6', type: 'core.text', props: {} }), false);
});

test('findStickyBlockingAncestors 与 fixStickyBlockingAncestors 仅拦阻断溢出并批量转 clip', async () => {
    const { findStickyBlockingAncestors, fixStickyBlockingAncestors } = await loadStickyGuard();

    const tree = {
        sec: { id: 'sec', name: '外层区块', type: 'core.container', props: { box: { overflow: 'hidden' } } },
        grid: { id: 'grid', name: '安全裁剪网格', type: 'core.container', props: { box: { overflow: 'clip' } } },
        scrollBox: { id: 'scrollBox', name: '内层滚动箱', type: 'core.container', props: { box: { overflow: 'auto' } } },
        visibleBox: { id: 'visibleBox', name: '可见包装', type: 'core.container', props: { box: { overflow: 'visible' } } },
        stickyCol: { id: 'stickyCol', name: '左栏吸顶', type: 'core.container', props: { advanced: { interaction: { sticky: true } } } },
    };
    const parents = {
        stickyCol: tree.visibleBox,
        visibleBox: tree.scrollBox,
        scrollBox: tree.grid,
        grid: tree.sec,
        sec: null,
    };
    const findParent = (id) => parents[id] || null;

    const blockers = findStickyBlockingAncestors(findParent, 'stickyCol');
    assert.deepEqual(
        blockers.map((b) => [b.node.id, b.overflow]),
        [['scrollBox', 'auto'], ['sec', 'hidden']],
    );

    const changed = fixStickyBlockingAncestors(blockers);
    assert.equal(changed, 2);
    assert.equal(tree.scrollBox.props.box.overflow, 'clip');
    assert.equal(tree.sec.props.box.overflow, 'clip');

    assert.deepEqual(findStickyBlockingAncestors(findParent, 'stickyCol'), []);
});

test('applyNestedContainerDefaults 区分顶层 Section 与嵌套容器内边距', async () => {
    const { applyNestedContainerDefaults } = await loadStickyGuard();

    const rootContainer = {
        id: 'c_root',
        type: 'core.container',
        props: {
            tag: 'section',
            advanced: { padding: { desktop: { top: '32px', right: '32px', bottom: '32px', left: '32px' } } },
        },
    };
    applyNestedContainerDefaults(rootContainer, false);
    assert.equal(rootContainer.props.tag, 'section');
    assert.equal(rootContainer.props.advanced.padding.desktop.top, '32px');

    const nestedContainer = {
        id: 'c_nested',
        type: 'core.container',
        props: {
            tag: 'section',
            advanced: { padding: { desktop: { top: '32px', right: '32px', bottom: '32px', left: '32px' } } },
        },
    };
    applyNestedContainerDefaults(nestedContainer, true);
    assert.equal(nestedContainer.props.tag, 'div');
    assert.deepEqual(nestedContainer.props.advanced.padding, {
        desktop: { top: '0px', right: '0px', bottom: '0px', left: '0px' },
    });

    const headingNode = { id: 'h1', type: 'core.heading', props: { tag: 'h2', text: '标题' } };
    applyNestedContainerDefaults(headingNode, true);
    assert.equal(headingNode.props.tag, 'h2');
    assert.equal(headingNode.props.advanced, undefined);
});
