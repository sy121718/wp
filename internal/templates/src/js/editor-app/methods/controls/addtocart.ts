import { wbText } from '../../../editor/i18n.js';
// 加购归属由当前商品固定，作者只调整文案、数量显隐和样式。
import { commit } from '../../../editor/methods/controls/base.js';
import type { InspectorContext } from '../../../editor/actions.ts';
import type { ComponentNode } from '../../../../../../../pkg/builder/editor/src/js/editor/contracts.ts';

/** 已停用的加购选品字段：转换时从 props 里删掉。 */
export const retiredCartFields = ['productSource', 'productId', 'variantId', 'source', 'optionsField', 'variantsField', 'currency', 'variantMode', 'action', 'target', 'cartTarget'];

/** 节点是否还带着停用的加购选品接线（旧 props 字段或节点动作）。 */
export function hasRetiredCartWiring(node: ComponentNode): boolean {
    return retiredCartFields.some(function (key) { return Object.prototype.hasOwnProperty.call(node.props || {}, key); }) || Object.keys(node.actions || {}).length > 0;
}

/** 清掉停用的加购选品接线：删除相关 props 键与节点动作。 */
export function clearRetiredCartWiring(node: ComponentNode): void {
    var props = node.props || {};
    retiredCartFields.forEach(function (key) { delete props[key]; });
    delete node.actions;
}

/** 文案回退：优先 props.label，其次 props.buttonText，最后默认「加入购物车」。 */
function labelOf(node: ComponentNode): unknown {
    const label = node.props?.['label'];
    if (label) return label;
    const buttonText = node.props?.['buttonText'];
    if (buttonText) return buttonText;
    return wbText('wbAddToCart', '加入购物车');
}

export function addToCartPanel(ctx: InspectorContext) {
    const template = document.getElementById('wb-inspector-cart') as HTMLTemplateElement;
    const root = template.content.firstElementChild!.cloneNode(true) as HTMLElement;
    if (hasRetiredCartWiring(ctx.node)) {
        root.querySelector<HTMLElement>('[data-cart-upgrade]')!.hidden = false;
        root.querySelector('button')!.addEventListener('click', () => {
            commit(ctx, 'props.label', labelOf(ctx.node), () => clearRetiredCartWiring(ctx.node));
            ctx.self.syncInspector();
        });
    }
    ctx.panel.prepend(root);
}
