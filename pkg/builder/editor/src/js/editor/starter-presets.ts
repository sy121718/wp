// 组合区块只生成基础节点，插入后没有额外组件边界，结构最多四层。

/** 预设 AST 节点：与页面文档同形，id 在写入时由宿主重新分配。 */
interface PresetNode {
    id: string;
    type: string;
    name: string;
    props: Record<string, unknown>;
    children?: PresetNode[];
}

/** 预设声明：id/label 稳定，document 为整段 AST。 */
interface StarterPreset {
    id: string;
    label: string;
    category: string;
    document: PresetNode[];
}

var serial = 0;
function node(type: string, name: string, props: Record<string, unknown>, children?: PresetNode[]): PresetNode {
    return { id: 'studio-' + (++serial), type: 'core.' + type, name: name, props: props, ...(children ? { children: children } : {}) };
}
function text(name: string, value: string, size?: string, color?: string): PresetNode {
    return node('text', name, { advanced: { margin: { desktop: { top: '0px', right: '0px', bottom: '0px', left: '0px' } } }, mode: 'plaintext', plainTag: 'p', text: value, color: color || '#666666', typography: { desktop: { fontSize: size || '15px', lineHeight: '1.8' } } });
}
function heading(name: string, value: string, size: string, color?: string, tag?: string): PresetNode {
    return node('heading', name, { advanced: { margin: { desktop: { top: '0px', right: '0px', bottom: '0px', left: '0px' } } }, tag: tag || 'h2', text: value, color: color || '#202124', weight: '600', letterSpacing: '-1px', typography: { desktop: { fontSize: size, lineHeight: '1.12' }, mobile: { fontSize: size === '68px' ? '42px' : size, lineHeight: '1.2' } } });
}
function container(name: string, props: Record<string, unknown>, children?: PresetNode[]): PresetNode {
    return node('container', name, { tag: 'section', layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '20px' } } }, ...props }, children);
}
function button(label: string, dark?: boolean): PresetNode {
    return node('button', label, { text: label, action: 'anchor', value: 'studio-create', target: 'self', size: 'lg', bg: dark ? '#202124' : '#ffffff', textColor: dark ? '#ffffff' : '#202124', hoverBg: dark ? '#42454a' : '#ededed', fontSize: '14px', fontWeight: '500', radiusTL: '999px', radiusTR: '999px', radiusBL: '999px', radiusBR: '999px', icon: { source: 'builtin', name: 'arrow-right', position: 'suffix', spacing: '20px' }, advanced: { alignSelf: 'start', interaction: { hoverEffect: 'lift' } } });
}
var nav = container('导航', { tag: 'header', layout: { engine: 'flex', flex: { direction: { desktop: 'row' }, justify: { desktop: 'space-between' }, align: { desktop: 'center' } } }, box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '28px 48px', mobile: '20px' } } }, [heading('品牌', 'form & field', '23px'), text('导航说明', '独立设计 · 自由表达', '12px')]);
var hero = container('创作首屏', { layout: { engine: 'grid', grid: { columns: { desktop: 2, tablet: 1, mobile: 1 }, columnGap: { desktop: '56px' }, rowGap: { desktop: '32px' } } }, box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '64px 48px 72px', tablet: '40px 32px', mobile: '32px 20px' } } }, [
    container('首屏内容', { tag: 'div', layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '28px' }, justify: { desktop: 'center' } } } }, [
        text('引导语', 'A SMALL STUDIO. A BIG OPEN CANVAS.', '11px', '#666666'),
        heading('主标题', '自由创作，即刻开始。', '68px', '#171717', 'h1'),
        text('首屏描述', '从一个简单的元素开始，让文字、色彩与空间，慢慢长成属于你的作品。', '16px'),
        button('开始创造', true),
        text('首屏注释', '为每一种灵感，留一点自由。', '12px', '#888888')
    ]),
    container('留白作品', { tag: 'div', box: { minHeight: { desktop: '440px' }, padding: { desktop: '36px', mobile: '28px' }, overflow: 'hidden' }, layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, justify: { desktop: 'space-between' }, align: { desktop: 'center' }, gap: { desktop: '24px' } } }, visual: { bgGradient: 'linear-gradient(135deg, #fafafa, #ededed, #f7f7f7, #ffffff)', radius: '32px' }, interaction: { entrance: 'fade-in-up', entranceDuration: 'slow' } }, [
        text('作品标记', 'EXPLORATIONS / 001', '11px', '#666666'),
        node('heading', '漂浮符号', { tag: 'div', text: '✳', color: '#171717', weight: '400', typography: { desktop: { fontSize: '208px', lineHeight: '1' }, mobile: { fontSize: '170px' } }, advanced: { interaction: { loopEffect: 'float' } } }),
        text('作品说明', 'Less structure. More possibility.', '13px', '#666666')
    ])
]);
var intro = container('内容引导', { box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '48px 48px 24px', mobile: '28px 20px' } } }, [text('章节标记', '01 / MADE OF SIMPLE THINGS', '11px'), heading('章节标题', '简单的元素，无限的可能。', '32px'), text('章节描述', '没有复杂的层级。每一处细节，都在你的掌控之中。')]);
// 预设固定带子节点：这里 children 必有，用非空断言把「静态构造」的事实交给编译器。
(intro.children![1].props.advanced as { customId?: string }).customId = 'studio-create';
var features = container('内容网格', { layout: { engine: 'grid', grid: { columns: { desktop: 3, tablet: 3, mobile: 1 }, columnGap: { desktop: '16px' }, rowGap: { desktop: '16px' } } }, box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '16px 48px 72px', tablet: '16px 32px 48px', mobile: '12px 20px 40px' } } }, [
    ['01', '从基础出发', '标题、段落、图片与按钮。熟悉的元素，就能表达不一样的想法。', '#f5f5f5'],
    ['02', '让细节发生', '调整留白与节奏，给元素一点动效，让页面在呼吸间鲜活起来。', '#f5f5f5'],
    ['03', '自由，属于每个人', '所有工具都向你敞开。无需解锁，专注于创造本身。', '#f5f5f5']
].map(function (item) {
    return container(item[1], { tag: 'article', box: { padding: { desktop: '30px', mobile: '26px' }, minHeight: { desktop: '240px' } }, visual: { bgColor: item[3], radius: '20px' }, interaction: { hoverEffect: 'lift', entrance: 'fade-in-up', scrollReveal: 'reveal' } }, [text('卡片序号', item[0], '12px'), heading('卡片标题', item[1], '22px', '', 'h3'), text('卡片描述', item[2], '14px')]);
}));
var footer = container('页尾', { tag: 'footer', box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '28px 48px 40px', mobile: '24px 20px' } }, layout: { engine: 'flex', flex: { direction: { desktop: 'row' }, justify: { desktop: 'space-between' }, wrap: { desktop: 'wrap' }, gap: { desktop: '16px' } } } }, [text('页尾品牌', 'form & field', '14px', '#343434'), text('页尾说明', 'Built with curiosity. Open by design.', '12px')]);
export const starterPresets: StarterPreset[] = [
    { id: 'studio-page', label: '自由画布 · 完整示例', category: '浅层结构 · 黑白留白与轻动效', document: [nav, hero, intro, features, footer] },
    { id: 'studio-hero', label: '双列品牌首屏', category: '标题 + 段落 + 按钮 + 容器', document: [hero, intro] },
    { id: 'studio-grid', label: '三列内容卡片', category: 'Grid 响应式 · 手机自动单列', document: [intro, features] }
];
