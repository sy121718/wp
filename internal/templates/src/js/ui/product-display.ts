/* 商品显示转换：描述回填与规格文案都只消费现成数据。 */
(function (global: WBUIGlobalHost) {
  "use strict";

  var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);

  // 「维度键 → 值键」投影：只读取自有键。
  type SpecValues = Record<string, string>;

  // 规格与富文本只读当前用途所需的数据，行内已经有变体选项。
  type DisplayProduct = Pick<import('./browser-contracts.generated.d.ts').ProductResp, 'attributes' | 'description'>;

  // 规格文案：先按属性顺序输出已声明的维度，剩余键按字典序补在后面。
  function formatSpec(values: SpecValues | null | undefined, attributes: WBProductAttribute[] | null | undefined): string {
    var source = values || {};
    var parts: string[] = [], used = new Set<string>();
    (attributes || []).forEach(function (attribute) {
      if (!Object.prototype.hasOwnProperty.call(source, attribute.key)) return;
      used.add(attribute.key);
      var value = (attribute.values || []).find(function (item) { return item.key === source[attribute.key]; });
      parts.push(attribute.name + " " + (value ? value.label : source[attribute.key]));
    });
    Object.keys(source).filter(function (key) { return !used.has(key); }).sort().forEach(function (key) {
      parts.push(key + " " + source[key]);
    });
    return parts.join(" · ") || "—";
  }
  var api: WBProductDisplayApi = global.WBProductDisplay = { formatSpec: formatSpec, attributes: [] };

  // 同时供变体表格和悬浮卡片读取行内原始规格。异常行显示空值，不影响其他行。
  function readOptions(raw: string): SpecValues {
    const values: SpecValues = Object.create(null);
    let source: unknown;
    try { source = JSON.parse(raw); } catch { return values; }
    if (!source || typeof source !== 'object' || Array.isArray(source)) return values;
    for (const [key, value] of Object.entries(source)) {
      if (typeof value === 'string') values[key] = value;
    }
    return values;
  }

  /** 把外部 JSON 收窄成属性维度列表。 */
  function attributesOf(source: unknown): WBProductAttribute[] {
    if (!Array.isArray(source)) { return []; }
    var out: WBProductAttribute[] = [];
    source.forEach(function (raw) {
      if (!raw || typeof raw !== "object") { return; }
      var record = raw as Record<string, unknown>;
      if (typeof record['key'] !== "string" || typeof record['name'] !== "string") { return; }
      var values: WBProductAttributeValue[] = [];
      if (Array.isArray(record['values'])) {
        record['values'].forEach(function (value) {
          if (!value || typeof value !== "object") { return; }
          var pair = value as Record<string, unknown>;
          if (typeof pair['key'] === "string" && typeof pair['label'] === "string") {
            values.push({ key: pair['key'], label: pair['label'] });
          }
        });
      }
      out.push({ key: record['key'], name: record['name'], values: values });
    });
    return out;
  }

  function init() {
    var source = global.document.getElementById("product-display-data");
    if (!source || !WBUI.markOnce(source, "ProductDisplay")) return;
    // 保持原语义：textContent 为 null 时按 JSON 字面量 null 解析，得到 null。
    var raw: unknown = JSON.parse(String(source.textContent));
    var product: Partial<DisplayProduct> = raw && typeof raw === "object" ? raw as Partial<DisplayProduct> : {};
    api.attributes = attributesOf(product.attributes);
    var description = product.description;
    var input = global.document.getElementById("rich-descriptionHtml-product");
    if (input instanceof HTMLInputElement) {
      var html = typeof description === "string" ? description
        : (description && typeof description === "object" && typeof (description as { html?: unknown }).html === "string"
          ? (description as { html: string }).html
          : "");
      input.value = html;
      var editor = global.document.querySelector('trix-editor[input="' + input.id + '"]');
      if (editor) {
        var trix = (editor as Element & { editor?: { loadHTML(html: string): void } }).editor;
        if (trix) trix.loadHTML(html);
        // loadHTML 不会派发 trix-change，字数统计会停在「0 字」直到用户敲一个字。
        // 这里补一次事件，让扩展的统计栏按真实内容刷新。
        editor.dispatchEvent(new CustomEvent("trix-change", { bubbles: true }));
      }
    }
    global.document.querySelectorAll<HTMLElement>("[data-product-spec]").forEach(function (node) {
      const raw = node.closest<HTMLElement>('[data-option-values]')?.dataset.optionValues;
      node.textContent = formatSpec(readOptions(raw || '{}'), api.attributes);
    });
  }

  function formatCompactOpts(raw: string): string {
    const values = readOptions(raw);
    return Object.keys(values).sort().map(key => values[key].trim()).filter(Boolean).join(" / ");
  }

  global.document.addEventListener("wb:hover-open", function (ev) {
    var detail = (ev as CustomEvent<{ panel?: HTMLElement }>).detail;
    var panel = detail && detail.panel;
    if (!panel || typeof panel.querySelectorAll !== "function") { return; }
    panel.querySelectorAll<HTMLElement>("[data-variant-opts]").forEach(function (node) {
      var label = formatCompactOpts(node.getAttribute("data-variant-opts") || "");
      if (label) { node.textContent = label; }
      var parent = node.parentElement;
      var sub = parent ? parent.querySelector<HTMLElement>(".peek-sub") : null;
      if (sub && sub.textContent && sub.textContent.trim() === (node.textContent || "").trim()) {
        sub.hidden = true;
      }
    });
  });

  WBUI.register(init);
})(window as WBUIGlobalHost);
