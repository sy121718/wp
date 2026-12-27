import { meta } from '../../core.js';
import { wbText } from '../../i18n.js';
import { applyStyle, captureStyle } from '../../style-clipboard.js';
import type { StyleSample } from '../../style-clipboard.ts';
import type { ControlContext } from './base.ts';

interface SavedStyle extends StyleSample { name: string }

// 命名样式只保留外观。局部剪贴板可携带的间距、媒体、任意 CSS 不进入浏览器存储。
function scrub(value: unknown): unknown {
    if (typeof value === 'string') {
        return value && !/(?:url\s*\(|[\/:;{}\\]|^data:)/i.test(value) ? value : undefined;
    }
    if (typeof value === 'boolean' || typeof value === 'number') return value;
    if (!value || typeof value !== 'object' || Array.isArray(value)) return;
    const clean: Record<string, unknown> = {};
    for (const [key, raw] of Object.entries(value)) {
        if (!/^[a-zA-Z][a-zA-Z0-9]*$/.test(key) || ['constructor','prototype','padding','margin','bgImage','bgSlides','bgVideo','bgVideoPoster'].includes(key)) continue;
        const item = scrub(raw);
        if (item !== undefined) clean[key] = item;
    }
    return Object.keys(clean).length ? clean : undefined;
}

function appearance(style: StyleSample): StyleSample {
    const sample = captureStyle({id: '', ...style}, 'style');
    const props = scrub(sample.props) as Record<string, unknown> | undefined;
    return {type:sample.type, props:props || {}};
}

function storedStyle(raw: unknown): SavedStyle[] {
    if (!raw || typeof raw !== 'object') return [];
    const {type,props,name} = raw as Partial<SavedStyle>;
    if (typeof type !== 'string' || !props || typeof props !== 'object' ||
        typeof name !== 'string' || !name.trim() || name.length > 32) return [];
    const style = appearance({type,props});
    return Object.keys(style.props).length ? [{name,...style}] : [];
}

export function bindStyleLibrary(ctx: ControlContext): () => void {
    const {node,self,panel}=ctx;
    const template=document.querySelector<HTMLTemplateElement>('#wb-style-library');
    if (self.tab!=='style' || !template) return ()=>{};
    const library=template.content.firstElementChild!.cloneNode(true) as HTMLDetailsElement;
    const source=library.querySelector<HTMLElement>('[data-style-source]')!;
    const name=library.querySelector<HTMLInputElement>('[data-style-name]')!;
    const save=library.querySelector<HTMLButtonElement>('[data-style-save]')!;
    const use=library.querySelector<HTMLButtonElement>('[data-style-use]')!;
    const drop=library.querySelector<HTMLButtonElement>('[data-style-drop]')!;
    const list=library.querySelector<HTMLSelectElement>('[data-style-list]')!;
    const status=library.querySelector<HTMLElement>('[role=status]')!;
    const theme=library.querySelector<HTMLButtonElement>('[data-style-theme]')!;
    const global=document.querySelector<HTMLButtonElement>('[data-wb-view="global"]');
    theme.hidden=!global;
    theme.onclick=()=>global?.click();
    panel.prepend(library);
    const project=meta.projectId?.trim();
    const key=project ? 'go_wp:styles:'+project : '';
    const unavailable=wbText('wbPropNoStore','此处无法保存本机样式');
    function read(): SavedStyle[] {
        if (!key) return [];
        try {
            const raw:unknown=JSON.parse(localStorage.getItem(key)||'[]');
            if (Array.isArray(raw)) return raw.flatMap(storedStyle);
        } catch { status.textContent=unavailable; }
        return [];
    }
    function fill(styles: SavedStyle[], selected=''): void {
        list.replaceChildren(...styles.map(item=>new Option(item.name,item.name)));
        if(selected) list.value=selected;
        list.parentElement!.hidden=!styles.length;
    }
    function write(styles: SavedStyle[], selected=''): void {
        if (!key) return;
        try {
            localStorage.setItem(key,JSON.stringify(styles));
            fill(styles,selected);
            name.value='';
            status.textContent=selected?wbText('wbPropSaved','已保存'):wbText('wbPropRemoved','已删除');
        } catch { status.textContent=unavailable; }
    }
    const current=()=>self.selectedId===node.id && library.isConnected ? self.findNode(node.id) : null;
    library.ontoggle=()=>{ if(library.open) fill(read(),list.value); };
    save.disabled=!key;
    name.disabled=!key;
    if(!key) status.textContent=unavailable;
    save.onclick=()=>{
        const target=current();
        if(!key||!target) return;
        const label=name.value.trim();
        if (!label) { name.focus(); return; }
        const styles=read();
        if (styles.some(item=>item.name===label)) {
            status.textContent=wbText('wbPropDup','名称已存在，请换一个'); return;
        }
        const style=appearance({type:target.type,props:target.props||{}});
        if (!Object.keys(style.props).length) {
            status.textContent=wbText('wbPropNoStyle','请先调整颜色、字体或边框'); return;
        }
        write([...styles,{name:label,...style}],label);
    };
    drop.onclick=()=>{
        if (list.value && current()) write(read().filter(item=>item.name!==list.value));
    };
    use.onclick=()=>{
        const target=current();
        if (!target||target.locked) return;
        const style=read().find(item=>item.name===list.value);
        if (!style) {fill(read());return}
        const next={...target,props:structuredClone(target.props||{})};
        if (!applyStyle(next,style)) {
            status.textContent=wbText('wbPropNoDiff','没有可套用的改动');return;
        }
        self.snapshot();
        target.props=next.props;
        self.saveState='dirty';
        self.patchCanvas(target.id);
        self.syncInspector();
        self.renderUI();
    };
    return ()=>{
        const target=current();
        if(!target) return;
        source.textContent=Object.keys(appearance({type:target.type,props:target.props||{}}).props).length ?
            wbText('wbPropOverride','组件覆盖') : wbText('wbPropFollow','沿用默认');
    };
}
