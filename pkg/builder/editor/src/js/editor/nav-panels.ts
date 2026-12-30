import type { ComponentNode } from "./contracts.ts";
import { wbText } from "./i18n.js";

export interface NavItem {
  label?: string;
  url?: string;
  target?: string;
  children?: NavItem[];
  panelBlockId?: string;
  panelKey?: string;
  panelWidth?: string;
}

export interface NavPanel {
  key: string;
}

// 只要求同一导航内唯一，克隆整个导航和导入时可保留键。
export function newPanelKey(panels: NavPanel[]): string {
  const keys = new Set(panels.map(panel => panel.key));
  let next = 1;
  while (keys.has("panel" + next)) next++;
  return "panel" + next;
}

export function detachPanel(item: NavItem): void {
  delete item.panelKey;
  delete item.panelWidth;
}

// 删除和移动面板根时，仅调整面板索引。普通菜单项没有对应的空子节点。
// 从画布直接插入的独立根需有新入口，不能覆盖已有菜单项或复用原键。
export function synchronizeNavPanels(
  parent: ComponentNode,
  action: { op: "insert" | "remove" | "move"; index: number; to?: number },
): boolean {
  const props = parent.props || {};
  if (props.menu || props.navigation) return false;
  const panels = ((props.panels || []) as NavPanel[]).slice();
  const items = structuredClone((props.items || []) as NavItem[]);
  const children = parent.children || [];
  const { op, index, to } = action;
  if (panels.length + (op === "remove" ? -1 : op === "insert" ? 1 : 0) !== children.length) return false;
  if (index < 0 || index > panels.length) return false;
  if (op === "insert") {
    if (items.length >= 50) return false;
    const key = newPanelKey(panels);
    panels.splice(index, 0, { key });
    items.push({ label: wbText("wbWid084", "新菜单项"), url: "/", panelKey: key });
  } else {
    if (index >= panels.length) return false;
    const [panel] = panels.splice(index, 1);
    if (op === "move") {
      if (to === undefined || to < 0 || to > panels.length) return false;
      panels.splice(to, 0, panel);
    } else {
      const item = items.find(item => item.panelKey === panel.key);
      if (!item) return false;
      detachPanel(item);
    }
  }
  parent.props = { ...props, panels, items };
  return true;
}
