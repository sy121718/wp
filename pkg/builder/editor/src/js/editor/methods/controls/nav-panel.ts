import { buildInsertNode, paletteItems } from "../../catalog.js";
import { commitGeometryEdit } from "../../geometry-inspector.js";
import { wbText } from "../../i18n.js";
import { detachPanel, newPanelKey, type NavItem, type NavPanel } from "../../nav-panels.js";
import type { ComponentNode } from "../../contracts.ts";
import { get, type ControlContext } from "./base.js";

// 面板根与关联表一起进入几何事务，远程检查器也使用同一份 changes。
function changePanels(
  ctx: ControlContext,
  items: NavItem[],
  update: (panels: NavPanel[], children: ComponentNode[]) => boolean,
): void {
  if (ctx.panel.isConnected === false || ctx.self.selectedId !== ctx.node.id) return;
  const current = ctx.self.findNode(ctx.node.id);
  if (!current) return;
  const children = structuredClone(current.children || []);
  const panels = structuredClone((current.props?.panels || []) as NavPanel[]);
  if (panels.length !== children.length || !update(panels,children)) return;
  void commitGeometryEdit(ctx.self, current, {
    "props.panels": panels, "props.items": structuredClone(items), children,
  });
}

export function removeInlinePanel(ctx: ControlContext, items: NavItem[], item: NavItem): void {
  changePanels(ctx, items, (panels, children) => {
    const index = panels.findIndex(p => p.key === item.panelKey);
    if (index === -1) return false;
    panels.splice(index, 1);
    children.splice(index, 1);
    detachPanel(item);
    return true;
  });
}

function button(label: string, click: () => void): HTMLButtonElement {
  const btn = document.createElement("button");
  btn.type = "button";
  btn.className = "wb-btn wb-btn-sm wb-btn-secondary";
  btn.textContent = label;
  btn.addEventListener("click", click);
  return btn;
}

function select(label: string, options: [string,string][], value: string): HTMLSelectElement {
  const field = document.createElement("select");
  field.className = "form-select form-select--sm";
  field.title = label;
  field.setAttribute("aria-label",label);
  for (const [key,name] of options) {
    const option = document.createElement("option");
    option.value = key;
    option.textContent = name;
    field.appendChild(option);
  }
  field.value = value;
  return field;
}

export function inlinePanelControls(ctx: ControlContext, items: NavItem[], item: NavItem, save: () => void): void {
  if (item.panelBlockId || item.children?.length) return;
  if (!item.panelKey && (get(ctx,"props.menu") || get(ctx,"props.navigation"))) return;
  const group = document.createElement("div");
  group.className = "wb-nav-sub-items";
  ctx.panel.appendChild(group);
  if (!item.panelKey) {
    group.appendChild(button(wbText("wbNavAdd","添加下拉面板"), () => {
      changePanels(ctx, items, (panels, children) => {
        const entry = paletteItems.find(it => it.type === "core.container");
        const root = buildInsertNode(entry, ctx.self.makeIdAllocator());
        if (!root) return false;
        const key = newPanelKey(panels);
        item.panelKey = key;
        root.name = item.label;
        panels.push({ key });
        children.push(root);
        return true;
      });
    }));
    return;
  }

  // 只显示可选的一级菜单项名称，用户不必输入键或数据库标识。
  const choices: [string,string][] = [];
  items.forEach((other,index) => {
    if (!other.children?.length && !other.panelBlockId && (other === item || !other.panelKey)) {
      choices.push([String(index),other.label || wbText("wbWid084","新菜单项")]);
    }
  });
  const owner = select(wbText("wbNavOwner","关联菜单项"),choices,String(items.indexOf(item)));
  owner.addEventListener("change", () => {
    const next = items[Number(owner.value)];
    if (!next || next === item || next.panelKey || next.panelBlockId || next.children?.length) return;
    next.panelKey = item.panelKey;
    next.panelWidth = item.panelWidth;
    detachPanel(item);
    save();
    ctx.self.syncInspector();
  });
  group.appendChild(owner);

  const value = item.panelWidth || "auto";
  const custom = value.endsWith("px");
  const mode = select(wbText("wbNavWidth","面板宽度"), [
    ["auto",wbText("wbNavAuto","适应内容")],
    ["full",wbText("wbNavFull","通栏")],
    ["custom",wbText("wbNavCustom","自定义像素宽度")],
  ], custom ? "custom" : value);
  mode.addEventListener("change", () => {
    item.panelWidth = mode.value === "custom" ? "640px" : mode.value;
    save();
    ctx.self.syncInspector();
  });
  group.appendChild(mode);
  if (custom) {
    const size = document.createElement("input");
    size.type = "number";
    size.className = "form-input form-input--sm";
    size.min = "1";
    size.max = "4096";
    size.step = "1";
    size.value = value.slice(0,-2);
    size.title = wbText("wbNavPx","面板宽度（1 至 4096 像素）");
    size.setAttribute("aria-label",size.title);
    size.addEventListener("change", () => {
      const n = Number(size.value);
      if (!Number.isInteger(n) || n<1 || n>4096) {
        size.value = item.panelWidth!.slice(0,-2);
        return;
      }
      item.panelWidth = n + "px";
      save();
    });
    group.appendChild(size);
  }
  group.appendChild(button(wbText("wbNavEdit","编辑面板"), () => {
    if (ctx.panel.isConnected === false || ctx.self.selectedId !== ctx.node.id) return;
    const index = ((get(ctx,"props.panels") || []) as NavPanel[]).findIndex(p => p.key === item.panelKey);
    const root = ctx.self.findNode(ctx.node.id)?.children?.[index];
    if (root) ctx.self.select(root.id);
  }));
  group.appendChild(button(wbText("wbNavRemove","移除面板"), () => removeInlinePanel(ctx,items,item)));
}
