import { paletteSpecItems } from './catalog.js';
import type { ComponentNode } from './contracts.ts';

export type StylePart = 'all' | 'style' | 'motion';
export interface StyleSample {
    type: string;
    props: Record<string, unknown>;
}

// 样式剪贴板和已保存样式共用明确的字段列表。读入用户保存的样式时也再筛一次，
// 不让来源的工作流、绑定、锚点、定位、数据源、布局结构或其他行为覆盖目标。
const appearance = [
    'padding','margin','fontSize','fontFamily','fontWeight','lineHeight','letterSpacing','color','backgroundColor',
    'overlay','border','radius','shadow','shadowX','shadowY','shadowBlur','shadowSpread','shadowColor','surface','textGradient','opacity','rotate','hueRotate'
].map(key=>'advanced.'+key);
const motion = [
    'entrance','entranceDelay','entranceDuration','entranceEasing','scrollReveal','hoverEffect',
    'hoverTint','pointerEffect','loopEffect','scrollStory','activeEffect','animationTracks','tracksDisabled','hoverLift'
].map(key=>'advanced.interaction.'+key);
const container = [
    'bgType','bgGradient','pattern','bgImage','bgSlides','bgVideo','bgVideoPoster',
    'patternColor','bgGradientAnimated','bgSlideInterval','bgPosition','bgPositionXY','bgAttachment',
    'bgRepeat','bgSize','bgSizeValue'
].map(key=>'visual.'+key).concat([
    'styleEx.backgroundHover','styleEx.overlay','styleEx.shapeDivider','styleEx.shapeDividerPosition','styleEx.shapeColor'
]);
function copyFields(source: StyleSample, target: StyleSample, part: StylePart): boolean {
    const paths = part === 'motion' ? [] : [...appearance];
    if (part !== 'style') paths.push(...motion);
    if (source.type===target.type && part!=='motion') {
        if (target.type==='core.container') paths.push(...container);
    }
    let changed = false;
    for (const path of paths) {
        const keys = path.split('.');
        let value = keys.reduce<unknown>((v,k)=>v && typeof v==='object' ? (v as Record<string,unknown>)[k] : undefined,source.props);
        if (value==null) continue;
        const name=keys.pop()!;
        if (name === 'animationTracks' && Array.isArray(value) && target.type !== source.type) {
            const allowed = paletteSpecItems()[target.type]?.motionParts || [];
            const compatible = value.filter(t => !t.target || allowed.includes(t.target));
            if (value.length && !compatible.length) continue;
            value = compatible;
        }
        let props=target.props;
        for (const key of keys) props=(props[key] ??= {}) as Record<string,unknown>;
        if (JSON.stringify(props[name])===JSON.stringify(value)) continue;
        props[name]=structuredClone(value);
        changed=true;
    }
    return changed;
}

export function captureStyle(node: ComponentNode, part: StylePart = 'all'): StyleSample {
    const out:StyleSample={type:node.type,props:{}};
    copyFields({type:node.type,props:node.props || {}},out,part);
    return out;
}

export function applyStyle(node: ComponentNode, style: StyleSample): boolean {
    if (node.locked) return false;
    const props=node.props || {};
    if (!copyFields(style,{type:node.type,props},'all')) return false;
    node.props=props;
    return true;
}
