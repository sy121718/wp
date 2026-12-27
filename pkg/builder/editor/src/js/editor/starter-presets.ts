// 组合区块只生成基础节点，插入后没有额外组件边界，结构最多四层。

import type { ComponentNode, LocalPreset } from './contracts.ts';

/** 本地起始节点有明确 props，插入时重新分配 id。 */
type PresetNode = ComponentNode & { props: Record<string, unknown>; children?: PresetNode[] };

var serial = 0;
function node(type: string, name: string, props: Record<string, unknown>, children?: PresetNode[]): PresetNode {
    return { id: 'studio-' + (++serial), type: 'core.' + type, name: name, props: props, ...(children ? { children: children } : {}) };
}
function text(name: string, value: string, size?: string, color?: string, center?: boolean): PresetNode {
    return node('text', name, {
        mode: 'plaintext', plainTag: 'p', text: value,
        ...(center ? { align: { desktop: 'center' } } : {}),
        advanced: {
            margin: { desktop: { top: '0px', right: '0px', bottom: '0px', left: '0px' } },
            color: {desktop: color || '#666666'}, fontSize: {desktop: size || '15px'}, lineHeight: {desktop: '1.8'}
        }
    });
}
function heading(name: string, value: string, size: string, color?: string, tag?: string, center?: boolean): PresetNode {
    var mobileSize = size;
    if (size === '68px') mobileSize = '42px';
    else if (size === '56px') mobileSize = '36px';
    else if (size === '48px') mobileSize = '32px';
    else if (size === '40px') mobileSize = '28px';
    return node('heading', name, {
        tag: tag || 'h2', text: value,
        ...(center ? { align: { desktop: 'center' } } : {}),
        advanced: {
            margin: { desktop: { top: '0px', right: '0px', bottom: '0px', left: '0px' } },
            color: {desktop: color || '#202124'}, fontWeight: {desktop: '600'}, letterSpacing: '-1px',
            fontSize: {desktop: size, mobile: mobileSize}, lineHeight: {desktop: '1.12', mobile: '1.2'}
        }
    });
}
function container(name: string, props: Record<string, unknown>, children?: PresetNode[]): PresetNode {
    return node('container', name, { tag: 'section', layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '20px' } } }, ...props }, children);
}
function corners(radius: string) {
    return { desktop: { topLeft: radius, topRight: radius, bottomLeft: radius, bottomRight: radius } };
}
function button(label: string, dark?: boolean, anchor = 'studio-create'): PresetNode {
    return node('button', label, { text: label, action: 'anchor', value: anchor, target: 'self', size: 'lg', hoverBg: dark ? '#42454a' : '#ededed', icon: { source: 'builtin', name: 'arrow-right', position: 'suffix', spacing: '20px' }, advanced: { radius: corners('999px'), backgroundColor: { desktop: dark ? '#202124' : '#ffffff' }, color: { desktop: dark ? '#ffffff' : '#202124' }, fontSize: { desktop: '14px' }, fontWeight: { desktop: '500' }, alignSelf: 'start', interaction: { hoverEffect: 'lift' } } });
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
    container('留白作品', { tag: 'div', box: { minHeight: { desktop: '440px' }, padding: { desktop: '36px', mobile: '28px' }, overflow: 'hidden' }, layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, justify: { desktop: 'space-between' }, align: { desktop: 'center' }, gap: { desktop: '24px' } } }, visual: { bgGradient: { desktop: 'linear-gradient(135deg, #fafafa, #ededed, #f7f7f7, #ffffff)' } }, advanced: { radius: corners('32px'), interaction: { entrance: 'fade-in-up', entranceDuration: 'slow' } } }, [
        text('作品标记', 'EXPLORATIONS / 001', '11px', '#666666'),
        node('heading', '漂浮符号', { tag: 'div', text: '✳', advanced: { color: {desktop: '#171717'}, fontWeight: {desktop: '400'}, fontSize: {desktop: '208px', mobile: '170px'}, lineHeight: {desktop: '1'}, interaction: { loopEffect: 'float' } } }),
        text('作品说明', 'Less structure. More possibility.', '13px', '#666666')
    ])
]);
var intro = container('内容引导', { box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '48px 48px 24px', mobile: '28px 20px' } } }, [text('章节标记', '01 / MADE OF SIMPLE THINGS', '11px'), heading('章节标题', '简单的元素，无限的可能。', '32px'), text('章节描述', '没有复杂的层级。每一处细节，都在你的掌控之中。')]);
// 预设固定带子节点：这里 children 必有，用非空断言把「静态构造」的事实交给编译器。
intro.children![1].props.anchorId = 'studio-create';
var features = container('内容网格', { layout: { engine: 'grid', grid: { columns: { desktop: 3, tablet: 3, mobile: 1 }, columnGap: { desktop: '16px' }, rowGap: { desktop: '16px' } } }, box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '16px 48px 72px', tablet: '16px 32px 48px', mobile: '12px 20px 40px' } } }, [
    ['01', '从基础出发', '标题、段落、图片与按钮。熟悉的元素，就能表达不一样的想法。', '#f5f5f5'],
    ['02', '让细节发生', '调整留白与节奏，给元素一点动效，让页面在呼吸间鲜活起来。', '#f5f5f5'],
    ['03', '自由，属于每个人', '所有工具都向你敞开。无需解锁，专注于创造本身。', '#f5f5f5']
].map(function (item) {
    return container(item[1], { tag: 'article', box: { padding: { desktop: '30px', mobile: '26px' }, minHeight: { desktop: '240px' } }, advanced: { backgroundColor: { desktop: item[3] }, radius: corners('20px'), interaction: { hoverEffect: 'lift', entrance: 'fade-in-up', scrollReveal: 'reveal' } } }, [text('卡片序号', item[0], '12px'), heading('卡片标题', item[1], '22px', '', 'h3'), text('卡片描述', item[2], '14px')]);
}));
var footer = container('页尾', { tag: 'footer', box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '28px 48px 40px', mobile: '24px 20px' } }, layout: { engine: 'flex', flex: { direction: { desktop: 'row' }, justify: { desktop: 'space-between' }, wrap: { desktop: 'wrap' }, gap: { desktop: '16px' } } } }, [text('页尾品牌', 'form & field', '14px', '#343434'), text('页尾说明', 'Built with curiosity. Open by design.', '12px')]);
var stickyStory = container('左定右滚叙事', {
    tag: 'section',
    box: { overflow: 'clip' },
    layout: { engine: 'grid', grid: { columns: { desktop: 2, tablet: 1, mobile: 1 }, align: { desktop: 'start' }, columnGap: { desktop: '48px' }, rowGap: { desktop: '32px' } } },
    advanced: { backgroundColor: { desktop: '#f3f4f6' }, radius: corners('32px'),
        maxWidth: { desktop: '1200px' },
        width: { desktop: '100%' },
        margin: { desktop: { top: '32px', right: 'auto', bottom: '32px', left: 'auto' } },
        padding: {
            desktop: { top: '72px', right: '48px', bottom: '72px', left: '48px' },
            mobile: { top: '40px', right: '20px', bottom: '40px', left: '20px' }
        }
    }
}, [
    container('吸顶解说栏', {
        tag: 'div',
        layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '20px' } } },
        advanced: { alignSelf: 'start', interaction: { sticky: true, stickyTop: '96px' }, padding: { desktop: { top: '0px', right: '0px', bottom: '0px', left: '0px' } } }
    }, [
        text('章节标记', '02 / STICKY STORY', '12px', '#e11d48'),
        heading('吸顶标题', '左侧固定，右侧逐屏展开。', '48px', '#18181b', 'h2'),
        text('吸顶说明', '滚动页面时，左侧核心叙事自动吸附在视口顶部，右侧多张要点卡片依次滑过；外层采用 overflow: clip，既防止入场动效撑出横向滚动条，又不会破坏吸顶。', '15px', '#52525b'),
        button('探索案例', true, 'sticky-story-cards')
    ]),
    container('右侧滚动列', {
        anchorId: 'sticky-story-cards',
        tag: 'div',
        layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '28px' } } },
        advanced: { padding: { desktop: { top: '0px', right: '0px', bottom: '0px', left: '0px' } } }
    }, [
        ['01', '策略洞察', '先确立核心价值与叙事节奏，再用视觉对比强化第一印象，避免页面沦为无重点的素材堆砌。'],
        ['02', '视觉体系', '大圆角容器与高对比色块拉开章节边界，动效只负责引导视线，不干扰阅读重心。'],
        ['03', '交互与转化', '每一张卡片都可单独绑定入场与悬停反馈；搭配左栏吸顶，长段落阅读也能始终紧扣主题。']
    ].map(function (item) {
        return container(item[1], {
            tag: 'article',
            advanced: { backgroundColor: { desktop: '#ffffff' }, radius: corners('24px'),
                interaction: { entrance: 'fade-in-up', scrollReveal: 'reveal', hoverEffect: 'lift' },
                minHeight: { desktop: '300px' },
                padding: { desktop: { top: '36px', right: '32px', bottom: '36px', left: '32px' } }
            }
        }, [
            text('卡片序号', item[0], '12px', '#e11d48'),
            heading('卡片标题', item[1], '26px', '#18181b', 'h3'),
            text('卡片描述', item[2], '15px', '#52525b')
        ]);
    }))
]);
var heroCenter = container('居中主视觉首屏', {
    box: { maxWidth: { desktop: '960px' }, center: true, padding: { desktop: '88px 32px 72px', mobile: '48px 20px' } },
    layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, align: { desktop: 'center' }, gap: { desktop: '24px' } } }
}, [
    node('badge', '版本徽标', { text: '全新发布 · 2.0', variant: 'soft', color: '#2563eb' }),
    heading('居中主标题', '把复杂留给底层，把效率还给创作。', '56px', '#111827', 'h1', true),
    text('居中副标题', '可视化拼装、多端自适应与静态极速发布合一。选好区块、替换图文，几分钟就能推出专业站点。', '17px', '#4b5563', true),
    container('操作按钮组', {
        tag: 'div',
        layout: { engine: 'flex', flex: { direction: { desktop: 'row' }, justify: { desktop: 'center' }, wrap: { desktop: 'wrap' }, gap: { desktop: '12px' } } }
    }, [
        node('button', '立即开始', { text: '立即开始', action: 'anchor', value: 'studio-create', target: 'self', size: 'lg', hoverBg: '#1f2937', icon: { source: 'builtin', name: 'arrow-right', position: 'suffix', spacing: '10px' }, advanced: { radius: corners('999px'), backgroundColor: { desktop: '#111827' }, color: { desktop: '#ffffff' }, interaction: { hoverEffect: 'wipe-up' } } }),
        node('button', '查看演示', { text: '查看演示', action: 'anchor', value: 'studio-create', target: 'self', size: 'lg', variant: 'outline', advanced: { radius: corners('999px'), backgroundColor: { desktop: '#ffffff' }, color: { desktop: '#111827' }, border: { color: '#d1d5db' }, interaction: { hoverEffect: 'lift' } } })
    ]),
    text('轻量卖点', '无需前端编码 · 全端响应式 · 一键静态导出', '13px', '#6b7280', true)
]);

var heroDark = container('暗夜磨砂首屏', {
    box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '72px 48px', mobile: '40px 20px' } },
    layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '28px' } } },
    visual: { bgGradient: { desktop: 'linear-gradient(135deg, #0d0f14, #181b24)' } }, advanced: { radius: corners('32px'), surface: 'grain', margin: { desktop: { top: '24px', right: 'auto', bottom: '24px', left: 'auto' } } }
}, [
    node('badge', '暗夜徽标', { text: 'NEXT-GEN PLATFORM', variant: 'soft', color: '#60a5fa', advanced: { alignSelf: 'start' } }),
    heading('暗夜主标题', '极简骨架，暗夜质感与流动光影。', '56px', '#f9fafb', 'h1'),
    text('暗夜副标题', '以深色微粒纹理打底，搭配通透毛玻璃指标卡与低负担微动效，稳重而不失科技锐度。', '16px', '#9ca3af'),
    container('暗夜按钮行', {
        tag: 'div',
        layout: { engine: 'flex', flex: { direction: { desktop: 'row' }, wrap: { desktop: 'wrap' }, gap: { desktop: '12px' } } }
    }, [
        node('button', '立即体验', { text: '立即体验', action: 'anchor', value: 'studio-create', target: 'self', size: 'lg', hoverBg: '#e5e7eb', icon: { source: 'builtin', name: 'arrow-right', position: 'suffix', spacing: '10px' }, advanced: { radius: corners('999px'), backgroundColor: { desktop: '#ffffff' }, color: { desktop: '#111827' }, interaction: { hoverEffect: 'lift' } } }),
        node('button', '了解架构', { text: '了解架构', action: 'anchor', value: 'studio-create', target: 'self', size: 'lg', hoverBg: '#374151', advanced: { radius: corners('999px'), backgroundColor: { desktop: '#1f2937' }, color: { desktop: '#f9fafb' }, interaction: { hoverEffect: 'wipe-up' } } })
    ]),
    container('毛玻璃指标网格', {
        tag: 'div',
        layout: { engine: 'grid', grid: { columns: { desktop: 3, tablet: 3, mobile: 1 }, columnGap: { desktop: '16px' }, rowGap: { desktop: '16px' } } }
    }, [
        ['0.2s', '首屏静态渲染', '无运行时水合阻塞'],
        ['100%', '全端自适应', '桌面 / 平板 / 手机同步收敛'],
        ['Zero', '零学习成本', '所有高级效果一键下拉切换']
    ].map(function (item) {
        return container(item[1], {
            tag: 'div',
            box: { padding: { desktop: '24px', mobile: '20px' } },
            layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '8px' } } },
            advanced: { backgroundColor: { desktop: '#111214CC' }, radius: corners('16px'), border: { width: '1px', style: 'solid', color: 'rgba(255,255,255,0.12)' }, surface: 'glass' }
        }, [
            heading('指标值', item[0], '32px', '#ffffff', 'div'),
            heading('指标名', item[1], '16px', '#e5e7eb', 'h3'),
            text('指标说明', item[2], '13px', '#9ca3af')
        ]);
    }))
]);

var logoMarquee = container('合作伙伴跑马灯', {
    box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '48px 32px', mobile: '32px 16px' } },
    layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, align: { desktop: 'center' }, gap: { desktop: '20px' } } }
}, [
    text('背书眉标', '受到超过 200+ 成长型产品与设计团队的信赖', '13px', '#6b7280', true),
    node('marquee', '品牌滚动条', { speed: 20, direction: 'left', pauseOnHover: true, edgeFade: true, gap: '20px' },
        ['Auregon Labs', 'Kinetix Studio', 'Northstar AI', 'Verve Commerce', 'Lumen Bio', 'Atelier Grid'].map(function (brand) {
            return container(brand, {
                tag: 'div',
                box: { padding: { desktop: '14px 28px' } },
                advanced: { backgroundColor: { desktop: '#f3f4f6' }, radius: corners('999px') }
            }, [text('品牌名', brand, '14px', '#374151')]);
        })
    )
]);

var statsBand = container('核心数据指标带', {
    box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '48px 32px', mobile: '32px 20px' } },
    layout: { engine: 'grid', grid: { columns: { desktop: 4, tablet: 2, mobile: 2 }, columnGap: { desktop: '16px' }, rowGap: { desktop: '16px' } } }
}, [
    { start: 90, end: 99.8, decimals: 1, suffix: '%', label: '线上可用率', sub: '静态分发高可用保障' },
    { start: 0, end: 120, decimals: 0, suffix: '+', label: '企业团队采用', sub: '覆盖官网与活动页' },
    { start: 1, end: 3.6, decimals: 1, suffix: 'x', label: '建站提效倍率', sub: '相比传统定制研发' },
    { start: 0, end: 24, decimals: 0, suffix: 'h', label: '全天候发布', sub: '改动秒级同步生效' }
].map(function (m) {
    return container(m.label, {
        tag: 'div',
        box: { padding: { desktop: '24px 16px', mobile: '20px 12px' } },
        advanced: { backgroundColor: { desktop: '#f9fafb' }, radius: corners('20px'), border: { width: '1px', style: 'solid', color: '#e5e7eb' }, interaction: { hoverEffect: 'lift' } }
    }, [
        node('counter', m.label + '数字', { start: m.start, end: m.end, decimals: m.decimals, duration: 1.4, suffix: m.suffix, label: m.label, sublabel: m.sub, color: '#111827', labelColor: '#4b5563', align: 'center' })
    ]);
}));

var stageShowcase = container('舞台切换特性区', {
    box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '64px 32px', mobile: '40px 20px' } },
    layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '28px' } } }
}, [
    container('特性区标题头', { tag: 'div', layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '10px' } } } }, [
        text('特性眉标', 'CAPABILITIES', '12px', '#2563eb'),
        heading('特性主标题', '点选左侧能力，右侧舞台即时切换展示。', '40px', '#111827', 'h2')
    ]),
    node('tabs', '舞台切换器', {
        navStyle: 'stage',
        activeColor: '#2563eb',
        tabs: [
            { label: '01 可视化编排' },
            { label: '02 多端自适应' },
            { label: '03 静态极速发布' }
        ]
    }, [
        container('可视化编排舞台', { tag: 'div', box: { padding: { desktop: '32px', mobile: '24px' } }, advanced: { backgroundColor: { desktop: '#f8fafc' }, radius: corners('20px'), border: { width: '1px', style: 'solid', color: '#e2e8f0' } } }, [
            text('舞台标记', '01 / VISUAL COMPOSER', '12px', '#2563eb'),
            heading('舞台标题', '所见即所得的浅层积木编排', '28px', '#0f172a', 'h3'),
            text('舞台描述', '拖入区块预设、改文字换配图，所有常用样式与交互都收口成直观下拉，避免深层嵌套带来维护负担。', '15px', '#475569')
        ]),
        container('多端自适应舞台', { tag: 'div', box: { padding: { desktop: '32px', mobile: '24px' } }, advanced: { backgroundColor: { desktop: '#f8fafc' }, radius: corners('20px'), border: { width: '1px', style: 'solid', color: '#e2e8f0' } } }, [
            text('舞台标记', '02 / RESPONSIVE BY DEFAULT', '12px', '#2563eb'),
            heading('舞台标题', '一套结构同时适配桌面与移动视口', '28px', '#0f172a', 'h3'),
            text('舞台描述', '容器查询与断点规则自动把多栏网格、环状舞台折叠为舒适单列，避免手机端横向撑破或字体过大。', '15px', '#475569')
        ]),
        container('静态发布舞台', { tag: 'div', box: { padding: { desktop: '32px', mobile: '24px' } }, advanced: { backgroundColor: { desktop: '#f8fafc' }, radius: corners('20px'), border: { width: '1px', style: 'solid', color: '#e2e8f0' } } }, [
            text('舞台标记', '03 / STATIC ENGINE', '12px', '#2563eb'),
            heading('舞台标题', '确定性编译产出纯静态 HTML/CSS', '28px', '#0f172a', 'h3'),
            text('舞台描述', '发布产物零控制面数据库依赖，按需只打包页面真实用到的极简增强脚本，兼具 SEO 友好与秒开体验。', '15px', '#475569')
        ])
    ])
]);

var bentoGrid = container('便当盒特性网格', {
    box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '64px 32px', mobile: '40px 20px' } },
    layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '28px' } } }
}, [
    heading('便当盒标题', '模块清晰，细节经得起推敲。', '40px', '#111827', 'h2'),
    container('Bento 四卡网格', {
        tag: 'div',
        layout: { engine: 'grid', grid: { columns: { desktop: 2, tablet: 2, mobile: 1 }, columnGap: { desktop: '18px' }, rowGap: { desktop: '18px' } } }
    }, [
        { tag: 'DESIGN SYSTEM', title: '统一色彩与圆角令牌', desc: '全站明暗主题与圆角阴影集中定义，改一处即可整体换肤。', bg: '#18181b', fg: '#ffffff', sub: '#a1a1aa' },
        { tag: 'MOTION PRESETS', title: '纯 CSS 轻量化动效', desc: '悬停上浮、底部擦除、滚动扫开即选即用，不拖慢首屏加载。', bg: '#f4f4f5', fg: '#18181b', sub: '#52525b' },
        { tag: 'CONTENT BINDING', title: '动态数据无缝绑定', desc: '支持文章、商品列表与详情页字段映射，一套模板批量渲染。', bg: '#fafaf9', fg: '#1c1917', sub: '#57534e' },
        { tag: 'SEO READY', title: '语义标签与结构化友好', desc: '自动规范标题层级与基础 Meta 输出，兼顾搜索抓取与社交分享。', bg: '#eff6ff', fg: '#1e3a8a', sub: '#3b82f6' }
    ].map(function (c) {
        return container(c.title, {
            tag: 'article',
            box: { padding: { desktop: '32px', mobile: '24px' }, minHeight: { desktop: '220px' } },
            layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, justify: { desktop: 'space-between' }, gap: { desktop: '12px' } } },
            advanced: { backgroundColor: { desktop: c.bg }, radius: corners('24px'), interaction: { entrance: 'fade-in-up', scrollReveal: 'reveal', hoverEffect: 'lift' } }
        }, [
            text('卡片眉标', c.tag, '11px', c.sub),
            heading('卡片标题', c.title, '24px', c.fg, 'h3'),
            text('卡片正文', c.desc, '14px', c.sub)
        ]);
    }))
]);

var pricingThreeCol = container('三档价格方案', {
    box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '64px 32px', mobile: '40px 20px' } },
    layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '32px' } } }
}, [
    container('价格标题头', { tag: 'div', layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, align: { desktop: 'center' }, gap: { desktop: '10px' } } } }, [
        text('价格眉标', 'PRICING', '12px', '#2563eb', true),
        heading('价格标题', '按团队阶段选择合适方案', '40px', '#111827', 'h2', true),
        text('价格说明', '透明清晰的订阅阶梯，随时按需升级扩展。', '15px', '#6b7280', true)
    ]),
    container('价格三列网格', {
        tag: 'div',
        layout: { engine: 'grid', grid: { columns: { desktop: 3, tablet: 1, mobile: 1 }, columnGap: { desktop: '20px' }, rowGap: { desktop: '20px' }, align: { desktop: 'stretch' } } }
    }, [
        { name: '基础版', price: '¥0', unit: '/ 永久免费', badge: '', dark: false, points: ['完整基础组件与组合区块', '响应式多端预览', '最多 3 个公开页面'], cta: '免费开始' },
        { name: '专业版', price: '¥199', unit: '/ 月', badge: '最受欢迎', dark: true, points: ['无限页面与全站全局块', '动态内容绑定与 SEO 增强', '自定义域名与静态极速导出'], cta: '立即开通专业版' },
        { name: '企业定制', price: '定制报价', unit: '按年授权', badge: '', dark: false, points: ['专属设计系统与扩展组件', '多站点权限隔离与审计日志', '一对一交付与技术支持'], cta: '联系顾问咨询' }
    ].map(function (plan) {
        var fg = plan.dark ? '#ffffff' : '#111827';
        var sub = plan.dark ? '#d1d5db' : '#4b5563';
        var bg = plan.dark ? '#18181b' : '#f9fafb';
        var children: PresetNode[] = [];
        if (plan.badge) {
            children.push(node('badge', '推荐角标', { text: plan.badge, variant: 'solid', color: '#2563eb', advanced: { alignSelf: 'start' } }));
        }
        children.push(heading('方案名称', plan.name, '20px', fg, 'h3'));
        children.push(heading('方案价格', plan.price + ' ' + plan.unit, '32px', fg, 'div'));
        plan.points.forEach(function (pt) {
            children.push(text('权益条款', '· ' + pt, '14px', sub));
        });
        children.push(node('button', plan.cta, {
            text: plan.cta,
            action: 'anchor',
            value: 'studio-create',
            target: 'self',
            size: 'md',
            advanced: { radius: corners('999px'), backgroundColor: { desktop: plan.dark ? '#ffffff' : '#111827' }, color: { desktop: plan.dark ? '#111827' : '#ffffff' }, alignSelf: 'start', interaction: { hoverEffect: 'lift' } }
        }));
        return container(plan.name + '卡片', {
            tag: 'article',
            box: { padding: { desktop: '32px', mobile: '24px' } },
            layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '14px' } } },
            advanced: { backgroundColor: { desktop: bg }, radius: corners('24px'), border: { width: '1px', style: 'solid', color: plan.dark ? '#27272a' : '#e5e7eb' }, interaction: { hoverEffect: 'lift' } }
        }, children);
    }))
]);

var testimonialsThreeCol = container('客户评价墙', {
    box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '64px 32px', mobile: '40px 20px' } },
    layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '28px' } } }
}, [
    heading('评价墙标题', '听听已经上线团队的真实反馈', '40px', '#111827', 'h2', true),
    container('评价三列网格', {
        tag: 'div',
        layout: { engine: 'grid', grid: { columns: { desktop: 3, tablet: 1, mobile: 1 }, columnGap: { desktop: '20px' }, rowGap: { desktop: '20px' } } }
    }, [
        { text: '把组合区块拖进来替换文案和截图，两天就完成了原本需要两周外包的品牌官网改版。', author: '林知夏', role: '设计总监 · Kinetix' },
        { text: '静态发布后的加载速度和 SEO 结构非常扎实，运营同学自己也能随时微调专题页。', author: '陈明远', role: '增长负责人 · Verve' },
        { text: '舞台切换和叙事时间线都是点选预设就能跑，不用维护脆弱的第三方动效脚本。', author: '周子昂', role: '产品经理 · Northstar' }
    ].map(function (q) {
        return node('quote', q.author + '评价', {
            text: q.text,
            author: q.author,
            role: q.role,
            rating: 5,
            showQuoteIcon: true,
            cardBg: '#f9fafb',
            borderColor: '#e5e7eb',
            radius: '20px'
        });
    }))
]);

var timelineRingPreset = container('环状氛围罗盘', {
    box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '64px 36px', mobile: '40px 20px' } },
    layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, align: { desktop: 'center' }, gap: { desktop: '24px' } } },
    advanced: { backgroundColor: { desktop: '#0c0d14' }, radius: corners('28px'), surface: 'grain', margin: { desktop: { top: '24px', right: 'auto', bottom: '24px', left: 'auto' } } }
}, [
    text('罗盘眉标', 'AMBIENT ORBIT · INTERACTIVE', '12px', '#22e6d5', true),
    heading('环状罗盘标题', '选择风味灵感，切换整室氛围。', '40px', '#ffffff', 'h2', true),
    text('罗盘说明', '外圈胶囊持续缓慢公转，鼠标悬停自动暂停方便精准点击；点击任一节点，中心光晕与核心卡片随主题色柔和渐变。', '15px', '#9ca3af', true),
    node('timeline', '环状氛围时间线', {
        mode: 'ring',
        activeIndex: 1,
        orbitSpin: true,
        ambientHalo: true,
        accentColor: '#ff4fa3',
        lineColor: 'rgba(248, 250, 252, 0.22)',
        cardBg: 'rgba(18, 20, 30, 0.90)',
        items: [
            { tag: '经典红苹', title: '红苹冷萃', desc: '双倍脆甜果香搭配冰凉尾韵，层次均衡耐品。', color: '#ff4fa3', badges: '温润, 饱满, 均衡', linkText: '查看详情', linkUrl: '#studio-create' },
            { tag: '清冽唤醒', title: '极地薄荷', desc: '通透清凉穿透感十足，为高频切换场景提神定调。', color: '#22e6d5', badges: '冰爽, 锐利, 持久', linkText: '探索体验', linkUrl: '#studio-create' },
            { tag: '热带浓醇', title: '熟酿芒香', desc: '绵密厚实的阳光果肉质感，带来舒缓松弛的氛围。', color: '#ff9a2e', badges: '浓醇, 顺滑, 热带', linkText: '了解风味', linkUrl: '#studio-create' },
            { tag: '暗夜莓果', title: '暮色蓝莓', desc: '微酸清甜交织花果木调，适合安静深夜阅读。', color: '#4d8cff', badges: '清甜, 柔和, 深夜', linkText: '查看详情', linkUrl: '#studio-create' },
            { tag: '幽香调和', title: '黑葡萄雾', desc: '深色浆果的圆润厚底，复配尾调带出丝绒质感。', color: '#b44cff', badges: '圆润, 浓郁, 复古', linkText: '查看详情', linkUrl: '#studio-create' },
            { tag: '青柠微光', title: '青瓜柑橘', desc: '明亮活泼的青柠香气收尾，让整个空间轻盈通透。', color: '#c6ff2e', badges: '清新, 轻盈, 明亮', linkText: '查看详情', linkUrl: '#studio-create' }
        ]
    })
]);

var timelineTunnelPreset = container('光环隧道 · 3D 滚动叙事', {
    tag: 'section',
    box: { maxWidth: { desktop: '1280px' }, center: true, overflow: 'clip', padding: { desktop: '32px 24px', mobile: '20px 12px' } },
    layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, align: { desktop: 'center' }, gap: { desktop: '24px' } } },
    advanced: { backgroundColor: { desktop: '#090a10' }, radius: corners('28px'), margin: { desktop: { top: '24px', right: 'auto', bottom: '24px', left: 'auto' } } }
}, [
    text('隧道眉标', 'SCROLL JOURNEY · 3D RINGS', '12px', '#ff4fa3', true),
    heading('隧道叙事标题', '向下滚动，穿过时间的光环。', '40px', '#ffffff', 'h2', true),
    text('隧道说明', '每一道同心光环代表一个关键阶段。保持原生滚动节奏，画面随视线逐层推进穿越。', '15px', '#9ca3af', true),
    node('timeline', '3D 光环隧道', {
        mode: 'tunnel',
        activeIndex: 1,
        accentColor: '#ff4fa3',
        scrollCue: '向下滚动穿越下一道光环',
        skipLabel: '跳过本段叙事',
        items: [
            { tag: '23:00', title: '序幕开启 · 夜色降临', desc: '所有同心光环沿纵深排列，等待访客沿时间线推进探索第一幕故事。', color: '#ff4fa3', badges: '序章, 沉浸吸顶, 原生滚动' },
            { tag: '00:00', title: '规则与转折', desc: '穿透第一道品红光环后，焦点平滑切换至第二阶段，色彩与阶段读数同步响应。', color: '#ff9a2e', badges: '关键转折, 视差景深' },
            { tag: '02:00', title: '打破边界 · 持续演进', desc: '即使外在限制收紧，我们用新的连接方式重新打开通道，在夜色里持续发光。', color: '#22e6d5', badges: '破局思路, 多维呈现' },
            { tag: '04:00', title: '全天候在线直达', desc: '跨越空间约束的稳定交付网络，让体验在任何地点都能准时抵达。', color: '#c6ff2e', badges: '全时在线, 极速响应' },
            { tag: '06:00', title: '破晓收口 · 从未打烊', desc: '最终白色光环定格视野中央，同时支持随时点击底部按钮直接跳过本段内容。', color: '#f6f4ff', badges: '完整闭环, 无障碍跳过', linkText: '继续探索下文', linkUrl: '#studio-create' }
        ]
    })
]);

var timelineTreePreset = container('品牌发展时间线', {
    box: { maxWidth: { desktop: '1080px' }, center: true, padding: { desktop: '64px 32px', mobile: '40px 20px' } },
    layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '28px' } } }
}, [
    heading('发展历程标题', '一步一步，构建长期价值', '40px', '#111827', 'h2', true),
    node('timeline', '历程树状时间线', {
        mode: 'tree',
        accentColor: '#18181b',
        items: [
            { tag: '2023', title: '项目立项与内核验证', desc: '确立静态发布优先与组件确定性编译架构。' },
            { tag: '2024', title: '可视化工作台上线', desc: '覆盖多端断点调试、实时局部刷新与数据绑定。' },
            { tag: '2025', title: '电商与内容双引擎', desc: '打通商品目录、内容模板与全站权限体系。' },
            { tag: '2026', title: '开放体验持续演进', desc: '丰富高频区块样板与轻量 CSS/TS 动效预设。' }
        ]
    })
]);

var faqSplitPreset = container('双栏常见问题 FAQ', {
    box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '64px 32px', mobile: '40px 20px' } },
    layout: { engine: 'grid', grid: { columns: { desktop: 2, tablet: 1, mobile: 1 }, columnGap: { desktop: '48px' }, rowGap: { desktop: '28px' }, align: { desktop: 'start' } } }
}, [
    container('FAQ 左侧引导', { tag: 'div', layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '16px' } } } }, [
        text('FAQ 眉标', 'FAQ', '12px', '#2563eb'),
        heading('FAQ 标题', '常见问题解答', '40px', '#111827', 'h2'),
        text('FAQ 描述', '插进页面即可替换成你自己的业务问答；开启互斥展开后同时只保留一条打开，阅读更聚焦。', '15px', '#6b7280'),
        button('联系我们', true)
    ]),
    node('faq', '问答折叠列表', {
        oneOpen: true,
        variant: 'divider',
        items: [
            { question: '组合区块插入后修改，会影响其他页面吗？', answer: '不会。组合区块是一次性复制展开的页面样板，修改只影响当前页；需要全站同步修改的内容请使用「全局块」。', open: true },
            { question: '手机端和平板端需要单独重写一套布局吗？', answer: '不需要。所有常用组合区块都已内置网格/容器查询断点，窄屏会自动单列堆叠或缩放标题。' },
            { question: '发布出来的页面性能与 SEO 表现如何？', answer: '访客访问的普通页面直接走静态HTML/CSS产物分发，不查询控制面数据库，首屏速度快且保留完整语义标签。' },
            { question: '可以绑定文章或商品列表的数据吗？', answer: '可以。点击内容字段即可通过关键词搜索并绑定当前卡片项或页面数据源字段。' }
        ]
    })
]);

var ctaBannerPreset = container('页尾转化横幅', {
    box: { maxWidth: { desktop: '1200px' }, center: true, padding: { desktop: '64px 40px', mobile: '40px 20px' } },
    layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, align: { desktop: 'center' }, gap: { desktop: '20px' } } },
    advanced: { backgroundColor: { desktop: '#141519' }, radius: corners('28px'), surface: 'grain', margin: { desktop: { top: '24px', right: 'auto', bottom: '24px', left: 'auto' } } }
}, [
    text('CTA 眉标', 'READY TO LAUNCH', '12px', '#9ca3af', true),
    heading('CTA 主标题', '准备好上线你的下一个站点了吗？', '40px', '#ffffff', 'h2', true),
    text('CTA 副标题', '现在就开始组合区块、调整品牌色系并发布你的静态页面。', '16px', '#9ca3af', true),
    container('CTA 双按钮', {
        tag: 'div',
        layout: { engine: 'flex', flex: { direction: { desktop: 'row' }, justify: { desktop: 'center' }, wrap: { desktop: 'wrap' }, gap: { desktop: '12px' } } }
    }, [
        node('button', '立即搭建', { text: '立即搭建', action: 'anchor', value: 'studio-create', target: 'self', size: 'lg', hoverBg: '#e5e7eb', icon: { source: 'builtin', name: 'arrow-right', position: 'suffix', spacing: '10px' }, advanced: { radius: corners('999px'), backgroundColor: { desktop: '#ffffff' }, color: { desktop: '#111827' }, interaction: { hoverEffect: 'lift' } } }),
        node('button', '预约演示', { text: '预约演示', action: 'anchor', value: 'studio-create', target: 'self', size: 'lg', variant: 'outline', advanced: { radius: corners('999px'), backgroundColor: { desktop: 'transparent' }, color: { desktop: '#ffffff' }, border: { color: '#4b5563' }, interaction: { hoverEffect: 'wipe-up' } } })
    ])
]);

export const starterPresets: LocalPreset[] = [
    { id: 'studio-page', label: '自由画布 · 完整示例', category: '浅层结构 · 黑白留白与轻动效', document: [nav, hero, intro, features, footer] },
    { id: 'studio-hero', label: '双列品牌首屏', category: '标题 + 段落 + 按钮 + 容器', document: [hero, intro] },
    { id: 'studio-grid', label: '三列内容卡片', category: 'Grid 响应式 · 手机自动单列', document: [intro, features] },
    { id: 'studio-sticky-story', label: '左定右滚 · 滚动叙事', category: '左栏吸顶 · 右栏多卡滚动 · 零溢出', document: [stickyStory] },
    { id: 'preset-hero-center', label: '居中主视觉首屏', category: '徽标 + 大标题 + 双按钮 · 居中简洁', document: [heroCenter] },
    { id: 'preset-hero-dark', label: '暗夜磨砂首屏', category: '深色微粒背景 + 毛玻璃指标卡', document: [heroDark] },
    { id: 'preset-logo-marquee', label: '合作伙伴跑马灯', category: '无缝滚动 · 边缘渐隐 · 悬停暂停', document: [logoMarquee] },
    { id: 'preset-stats-band', label: '核心数据指标带', category: '4 列滚动数字 · 信任背书', document: [statsBand] },
    { id: 'preset-stage-showcase', label: '舞台切换特性区', category: '左列表右舞台 · 交互式产品展示', document: [stageShowcase] },
    { id: 'preset-bento-grid', label: '便当盒特性网格', category: '4 卡视觉对比 · 轻动效', document: [bentoGrid] },
    { id: 'preset-pricing-3col', label: '三档价格方案', category: '基础 / 推荐高亮 / 企业版', document: [pricingThreeCol] },
    { id: 'preset-testimonials-3col', label: '客户评价墙', category: '3 列星级引语 · 真实口碑', document: [testimonialsThreeCol] },
    { id: 'preset-timeline-ring', label: '环状氛围罗盘', category: '公转圆环 + 变色光晕舞台 · 悬停暂停', document: [timelineRingPreset] },
    { id: 'preset-timeline-tunnel', label: '光环隧道 · 3D 滚动叙事', category: '吸顶 3D 视角 · 滚轮穿越同心光环', document: [timelineTunnelPreset] },
    { id: 'preset-timeline-tree', label: '品牌发展时间线', category: '交替树状线 · 滚动生长', document: [timelineTreePreset] },
    { id: 'preset-faq-split', label: '双栏常见问题 FAQ', category: '左引导右折叠 · 互斥展开', document: [faqSplitPreset] },
    { id: 'preset-cta-banner', label: '页尾转化横幅', category: '深色收口卡片 + 双行动按钮', document: [ctaBannerPreset] }
];
