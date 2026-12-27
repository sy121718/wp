// 编辑体验信息属于前端；组件校验与默认属性继续使用生成的契约。
import { wbText } from './i18n.js';
// 分类展示属于编辑体验：基础分类通用，站点/电商等业务分类由应用注入。

/** 组件库分类：key 用于筛选，title 用于展示。 */
export interface LibraryCategory {
    key: string;
    title: string;
}

/** 应用注入的体验配置（站点/电商分类与分类清单）。 */
export interface ExperienceConfig {
    siteTypes?: string[];
    commerceTypes?: string[];
    libraryCategories?: LibraryCategory[];
}

export let libraryCategories: LibraryCategory[] = [
    { key: 'basic', title: wbText('wbSys138', '基础元素') },
    { key: 'interactive', title: wbText('wbSys139', '交互展示') },
    { key: 'site', title: wbText('wbSys140', '内容与站点') },
    { key: 'commerce', title: wbText('wbSys141', '电商与账号') },
    { key: 'plugins', title: wbText('wbSys142', '插件组件') },
    { key: 'presets', title: wbText('wbSys143', '组合区块') },
    { key: 'all', title: wbText('wbSys144', '全部') }
];

let siteTypes: Set<string> = new Set();
let commerceTypes: Set<string> = new Set();
export function configureExperience(conf: ExperienceConfig | null | undefined) {
    conf = conf || {};
    if (Array.isArray(conf.siteTypes)) siteTypes = new Set(conf.siteTypes);
    if (Array.isArray(conf.commerceTypes)) commerceTypes = new Set(conf.commerceTypes);
    if (Array.isArray(conf.libraryCategories)) libraryCategories = conf.libraryCategories;
}
const basicElements: Record<string, [string, string]> = {
    'core.container': ['square-dashed', 'div / section'],
    'core.heading': ['heading', 'h1 – h6'],
    'core.text': ['pilcrow', 'p / span'],
    'core.button': ['mouse-pointer-2', 'a / button'],
    'core.image': ['image', 'img'],
    'core.video': ['video', 'video'],
    'core.list': ['list', 'ul / ol'],
    'core.quote': ['quote', 'blockquote'],
    'core.divider': ['minus', 'hr'],
    'core.spacer': ['space', wbText('wbSys036', '间距')],
    'core.icon': ['shapes', wbText('wbSys145', '图标')],
    'core.table': ['table-2', 'table'],
    'core.card': ['credit-card', 'card'],
    'core.badge': ['tag', 'badge'],
    'core.form': ['clipboard-list', 'form'],
    'core.dialog': ['app-window', 'dialog'],
    'core.tabs': ['panels-top-left', 'tabs'],
    'core.accordion': ['list-collapse', 'accordion'],
    'core.gallery': ['images', 'gallery'],
    'core.slider': ['gallery-horizontal', 'slider'],
    'core.progress': ['gauge', 'progress']
};
export function categoryOf(type: string): 'basic' | 'plugins' | 'site' | 'commerce' | 'interactive' {
    if (basicElements[type]) return 'basic';
    if (!type.startsWith('core.')) return 'plugins';
    if (siteTypes.has(type.slice(5))) return 'site';
    if (commerceTypes.has(type.slice(5))) return 'commerce';
    return 'interactive';
}
export function initialInspectorTabOf(type: string): string {
    if (type === 'core.container' || type === 'core.spacer') return 'layout';
    return type === 'core.divider' ? 'style' : 'content';
}
export function elementAppearance(type: string): [string, string] {
    return basicElements[type] || [categoryOf(type) === 'commerce' ? 'blocks' : 'component', ''];
}
// 分组由声明保留；页签只是字段的展示位置，不改变字段路径与存储形状。
export function inspectorTabOf(section: string, path?: string): string {
    path = path || '';
    if (section === 'collection' || section === 'data') return 'content';
    if (path === 'advanced.opacity') return 'style';
    if (section === 'logic' || /(^|\.)(workflow|syncGroup|syncRole)(\.|$)/.test(path)) return 'logic';
    if (/^(motion|hover|transform)$/.test(section) || /(^|\.)(interaction|hover|animation|textAnim|textAnimDelay)(\.|$)/.test(path)) return 'motion';
    if (/^(background|border)$/.test(section) || /(^|\.)(border|radius)(\.|$)/.test(path)) return 'style';
    if (/^(layout|responsive)$/.test(section) || /(^|\.)(layout|columns|box|spacing|margin|padding|width|height|minWidth|maxWidth|minHeight|maxHeight|position|display|alignSelf|flexGrow|flexShrink|flexBasis|gridColumn|gridRow|order)(\.|$)/.test(path)) return 'layout';
    return section === 'content' ? 'content' : 'style';
}
