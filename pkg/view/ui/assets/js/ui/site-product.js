// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var pickers = "[data-variant-picker]", hosts = pickers + ", [data-add-to-cart][data-site-cart]";
  function all(root, selector) {
    return Array.from(root.querySelectorAll(selector));
  }
  function rows(root) {
    return all(root, "[data-variant-row]");
  }
  function groups(root) {
    return all(root, "[data-variant-group]");
  }
  function key(node, name) {
    return node.getAttribute("data-variant-" + name);
  }
  function kind(host) {
    return key(host, "picker") || "buy";
  }
  function field(host) {
    return host.querySelector('[name="variantId"]');
  }
  function boundary(host) {
    return host.closest(".sky-marquee-track, .sky-cardstack-card, body");
  }
  function fieldValues(node) {
    if (node instanceof HTMLSelectElement) {
      return Array.from(node.options, function(opt) {
        return opt.value;
      }).filter(Boolean);
    }
    return [node.value];
  }
  function ids(host) {
    var input = kind(host) === "buy" ? field(host) : null;
    var values = input ? fieldValues(input) : rows(host).map(function(row) {
      return key(row, "row") || "";
    });
    return JSON.stringify(values.sort());
  }
  function peers(source) {
    var box = boundary(source), variants = ids(source), project = source.getAttribute("data-project-id");
    if (!box) {
      return [source];
    }
    var matches = all(box, hosts).filter(function(host) {
      return boundary(host) === box && host.getAttribute("data-project-id") === project && ids(host) === variants;
    });
    function region(host) {
      var targets = matches.filter(function(el) {
        return kind(el) === "buy" !== (kind(host) === "buy");
      });
      if (!targets.length) {
        targets = matches.filter(function(el) {
          return kind(el) !== kind(host);
        });
      }
      for (var parent = host.parentElement; parent; parent = parent.parentElement) {
        var scope = parent;
        if (targets.some(function(el) {
          return scope.contains(el);
        })) {
          return scope;
        }
        if (scope === box) {
          break;
        }
      }
      return host;
    }
    var area = region(source);
    matches = matches.filter(function(host) {
      return region(host) === area;
    });
    var kinds = matches.map(kind);
    return new Set(kinds).size === kinds.length ? matches : [source];
  }
  function choices(row) {
    return new Map(Array.from(row.querySelectorAll("[data-variant-dimension]")).map(function(el) {
      return [key(el, "dimension") || "", key(el, "value")];
    }));
  }
  function selected(root) {
    var result = /* @__PURE__ */ new Map();
    groups(root).forEach(function(group) {
      var radio = group.querySelector("input:checked");
      if (radio) {
        result.set(key(group, "group") || "", radio.value);
      }
    });
    return result;
  }
  function show(root, selection) {
    groups(root).forEach(function(group) {
      all(group, "input").forEach(function(node) {
        var input = node;
        input.checked = input.value === selection.get(key(group, "group") || "");
      });
    });
    var matched = rows(root).filter(function(row) {
      var mapping = choices(row);
      row.hidden = !Array.from(selection).every(function(pair) {
        return mapping.get(pair[0]) === pair[1];
      });
      return !row.hidden;
    });
    var complete = selection.size === groups(root).length;
    var blocked = matched.length === 1 && matched[0].hasAttribute("data-variant-blocked");
    var usable = complete && matched.length === 1 && !blocked;
    var notice = root.querySelector("[data-variant-unavailable]");
    if (notice) {
      notice.hidden = !selection.size || matched.length !== 0 && (!complete || usable);
      notice.textContent = notice.hidden ? "" : notice.getAttribute(blocked ? "data-no-stock" : "data-no-match") || "";
    }
    return usable ? key(matched[0], "row") || "" : "";
  }
  function sync(source, selection) {
    var group = peers(source), sku = null;
    group.filter(function(host) {
      return kind(host) !== "buy";
    }).forEach(function(host) {
      var candidate = show(host, selection);
      sku = sku === null || sku === candidate ? candidate : "";
    });
    if (sku !== null) {
      var value = sku;
      group.filter(function(host) {
        return kind(host) === "buy";
      }).forEach(function(host) {
        var input = field(host);
        if (input) {
          input.value = value;
        }
      });
    }
  }
  global.document.addEventListener("change", function(event) {
    var control = event.target instanceof HTMLElement ? event.target : null;
    if (!control) {
      return;
    }
    var host = control.closest(hosts);
    if (!host) {
      return;
    }
    if (control.matches("input[type=radio]") && control.closest("[data-variant-group]")) {
      sync(host, selected(host));
    } else if (kind(host) === "buy" && control === field(host)) {
      var picker = peers(host).find(function(el) {
        return kind(el) !== "buy";
      });
      if (!picker) {
        return;
      }
      var value = fieldValues(control)[0] || "";
      var row = rows(picker).find(function(el) {
        return key(el, "row") === value;
      });
      sync(host, row ? choices(row) : /* @__PURE__ */ new Map());
    }
  });
  function availability(el, item) {
    var row = el.closest("[data-variant-row]");
    if (!row || !item) {
      return;
    }
    var available = item.available;
    var blocked = !!item.known && (!item.enabled || typeof available === "number" && Number.isSafeInteger(available) && available <= 0);
    if (row.hasAttribute("data-variant-blocked") === blocked) {
      return;
    }
    row.toggleAttribute("data-variant-blocked", blocked);
    var root = row.closest(pickers);
    if (!root) {
      return;
    }
    var selection = selected(root);
    if (!row.hidden && selection.size) {
      sync(root, selection);
    }
  }
  function factsOf(data2) {
    if (!Array.isArray(data2)) {
      return [];
    }
    return data2.filter(function(item) {
      return !!item && typeof item === "object" && "id" in item && typeof item.id === "string";
    });
  }
  function fact(el, data2) {
    var id = el.getAttribute("data-variant-id");
    return factsOf(data2).find(function(item) {
      return item.id === id;
    }) || null;
  }
  function label(el, name) {
    return el.getAttribute("data-label-" + name) || "";
  }
  function money(cents) {
    if (!Number.isSafeInteger(cents)) {
      return "";
    }
    var value = String(Math.abs(cents)), whole = value.length > 2 ? value.slice(0, -2) : "0";
    var decimal = value.padStart(3, "0").slice(-2).replace(/0+$/, "");
    return (cents < 0 ? "-" : "") + whole + (decimal ? "." + decimal : "");
  }
  function price(el, data2) {
    var item = fact(el, data2), message = "";
    if (item && item.known) {
      if (!item.enabled) {
        message = label(el, "delisted");
      } else if (typeof item.price === "number" && item.price !== null && Number.isSafeInteger(item.price) && item.price !== Number(el.getAttribute("data-price"))) {
        message = label(el, "updated").replace("%s", (el.getAttribute("data-currency") || "") + money(item.price));
      }
    }
    el.textContent = message;
    el.classList.toggle("is-changed", !!message);
    availability(el, item);
  }
  function stock(el, data2) {
    var item = fact(el, data2), message = label(el, "unknown"), out = false;
    if (item && item.known && !item.enabled) {
      message = label(el, "out");
      out = true;
    } else if (item && item.known && typeof item.available === "number" && Number.isSafeInteger(item.available)) {
      var available = item.available;
      out = available <= 0;
      if (out) {
        message = label(el, "out");
      } else if (available <= 5) {
        message = label(el, "low").replace("%d", String(available));
      } else {
        message = label(el, "in");
      }
    }
    el.textContent = message;
    el.classList.toggle("is-out", out);
    availability(el, item);
  }
  var data = global.WPSiteData;
  if (!data) {
    return;
  }
  data.register("variantPrice", function(root, value) {
    if (root instanceof HTMLElement) {
      price(root, value);
    }
  });
  data.register("variantStock", function(root, value) {
    if (root instanceof HTMLElement) {
      stock(root, value);
    }
  });
  function preview(render, el, state) {
    if (!(el instanceof HTMLElement)) {
      return;
    }
    if (state === "loading" || state === "service-error") {
      el.textContent = state === "loading" ? "预览：正在读取规格…" : "预览：规格信息暂时不可用。";
      return;
    }
    const sample = { id: el.getAttribute("data-variant-id") || "", known: true, enabled: true, price: 12950, available: state === "out-of-stock" ? 0 : 3 };
    render(el, [sample]);
  }
  var states = ["default", "loading", "service-error", "out-of-stock"];
  data.registerPreview("variantPrice", function(el, state) {
    preview(price, el, state);
  }, states);
  data.registerPreview("variantStock", function(el, state) {
    preview(stock, el, state);
  }, states);
})(window);
