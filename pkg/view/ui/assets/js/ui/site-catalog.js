// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var filters = ["categoryId", "categoryIds", "categoryMode", "brandId", "brandIds", "brandMode", "tagId", "tagIds", "tagMode", "onSale", "minPrice", "maxPrice", "minRating"];
  function filterKey(key) {
    return filters.indexOf(key) >= 0 || /^option\.[A-Za-z0-9_-]{1,64}$/.test(key);
  }
  function safeURL(value, media) {
    if (typeof value !== "string" || !value.trim()) return "";
    try {
      var u = new URL(value, global.location.href);
      return /^https?:$/.test(u.protocol) && (!media || /^https?:\/\//i.test(value)) ? u.href : "";
    } catch (_) {
      return "";
    }
  }
  function yuan(cents) {
    if (typeof cents !== "number" || !Number.isSafeInteger(cents)) return "";
    var digits = String(Math.abs(cents)).padStart(3, "0");
    return ((cents < 0 ? "-" : "") + digits.slice(0, -2) + "." + digits.slice(-2)).replace(/0+$/, "").replace(/\.$/, "");
  }
  function field(item, path) {
    var key = String(path || "").replace(/^(item|product)\./, "");
    switch (key) {
      case "seoTitle":
        return item.name;
      case "seoDescription":
        return item.subtitle;
      case "price":
      case "minPrice":
        return yuan(item.price);
      case "maxPrice":
      case "comparePrice":
        return yuan(item[key]);
      case "priceRange": {
        var min = yuan(item.price), max = yuan(item.maxPrice);
        return min && max && min !== max ? min + " ~ " + max : min;
      }
      case "images":
        return Array.isArray(item.images) ? item.images.find(Boolean) : "";
      case "id":
      case "name":
      case "subtitle":
      case "slug":
      case "url":
      case "unit":
      case "imageAlt":
      case "tags":
        return item[key];
      default:
        return "";
    }
  }
  function text(value) {
    return Array.isArray(value) ? JSON.stringify(value) : typeof value === "string" ? value.trim() : "";
  }
  function price(raw, currency) {
    if (!raw) return "";
    var match = /^(-?\d+)(?:\.(\d{1,2}))?$/.exec(raw);
    return match ? (currency ? currency + " " : "") + match[1] + "." + (match[2] || "").padEnd(2, "0") : (currency || "") + raw;
  }
  function cardHref(root, item) {
    var value = text(field(item, root.getAttribute("data-catalog-link-field"))), prefix = root.getAttribute("data-catalog-link-prefix") || "";
    if (!value || /^(?:\/\/|\\)/.test(value)) return "";
    if (!/^(?:[/#]|[a-z][\w+.-]*:)/i.test(value)) value = prefix ? prefix.replace(/\/$/, "") + "/" + value : value;
    if (!/^[a-z\d./:?=&%~#+_@-]{1,500}$/i.test(value) || /^[a-z][\w+.-]*:/i.test(value) && !/^(?:https?:\/\/|mailto:|tel:)/.test(value)) return "";
    return value;
  }
  function base(root) {
    var read = root._catalogBase || (root._catalogBase = root.getAttribute("data-site-read"));
    return new URL(read, global.location.href);
  }
  function defaults(root) {
    var q = new URLSearchParams(root.getAttribute("data-catalog-default-query") || "");
    ["category", "brand", "tag"].forEach(function(key) {
      if (!q.has(key + "Ids") && q.has(key + "Id")) q.set(key + "Ids", q.get(key + "Id"));
    });
    return q;
  }
  function current(root) {
    var q = defaults(root), locationQuery = root._catalogPreviewQuery || new URLSearchParams(global.location.search);
    locationQuery.forEach(function(value, key) {
      if (filterKey(key) || ["q", "page", "pageSize", "orderBy", "layout", "columns"].indexOf(key) >= 0) q.set(key, value);
    });
    ["category", "brand", "tag"].forEach(function(key) {
      if (locationQuery.has(key + "Id") && !locationQuery.has(key + "Ids")) q.set(key + "Ids", locationQuery.get(key + "Id"));
    });
    return q;
  }
  function prepareCatalog(root) {
    var u = base(root), q = current(root), filter = {};
    try {
      filter = JSON.parse(u.searchParams.get("filter") || "{}") || {};
    } catch (_) {
    }
    q.forEach(function(value, key) {
      if (filterKey(key)) {
        if (value) filter[key] = value;
        else delete filter[key];
      }
    });
    u.searchParams.set("filter", JSON.stringify(filter));
    if (q.has("orderBy")) u.searchParams.set("sort", q.get("orderBy") || "default");
    if (q.has("q")) u.searchParams.set("q", q.get("q"));
    if (root.querySelector("[data-catalog-pager]")) {
      if (q.has("page")) u.searchParams.set("page", q.get("page"));
      if (Number(q.get("pageSize")) > 0) u.searchParams.set("pageSize", q.get("pageSize"));
    }
    root.setAttribute("data-site-read", u.pathname + u.search);
    syncControls(root);
    var items = root.querySelector(".sky-product-list-items");
    if (items) {
      items.style.display = q.get("layout") === "list" ? "flex" : "grid";
      items.style.flexDirection = q.get("layout") === "list" ? "column" : "";
      var columns = q.get("columns") || "";
      if (/^[234]$/.test(columns)) items.style.setProperty("--catalog-columns", "repeat(" + columns + ",minmax(0,1fr))");
      else items.style.removeProperty("--catalog-columns");
    }
  }
  function action(root, link) {
    var seed = defaults(root);
    var target = new URLSearchParams((link.getAttribute("data-catalog-query") || "").replace(/^\?/, ""));
    return { seed, target };
  }
  function selection(action2, key) {
    var a = (action2.seed.get(key) || "").split(",").filter(Boolean), b = (action2.target.get(key) || "").split(",").filter(Boolean);
    return a.filter(function(x) {
      return b.indexOf(x) < 0;
    }).concat(b.filter(function(x) {
      return a.indexOf(x) < 0;
    }));
  }
  function toggleChoice(a, q) {
    var keys = a.target.has("minPrice") ? ["minPrice", "maxPrice"] : a.target.has("minRating") ? ["minRating"] : a.target.has("onSale") ? ["onSale"] : [];
    if (!keys.length) return null;
    var source = keys.some((k) => a.target.get(k)) ? a.target : a.seed;
    return { keys, source, active: keys.every((k) => (q.get(k) || "") === (source.get(k) || "")) };
  }
  function changeQuery(root, link) {
    var q = current(root), a = action(root, link), choice = toggleChoice(a, q), explicitPage = a.target.has("page") && a.target.get("page");
    a.target.forEach(function(value, key) {
      if (choice?.keys.includes(key)) {
        q.set(key, choice.active ? "" : choice.source.get(key) || "");
        return;
      }
      if (/^(categoryIds|brandIds|tagIds|option\.)/.test(key)) {
        var tree = link.getAttribute("data-catalog-category");
        var toggles = tree ? tree.split(",") : selection(a, key), selected = (q.get(key) || "").split(",").filter(Boolean);
        var remove = tree ? selected.includes(toggles[0]) : toggles.length > 0 && toggles.every(function(x) {
          return selected.indexOf(x) >= 0;
        });
        if (key === "categoryIds" && root.getAttribute("data-catalog-category-single") === "true") selected = remove ? [] : toggles;
        else if (!toggles.length) selected = value.split(",").filter(Boolean);
        else toggles.forEach(function(x) {
          var at = selected.indexOf(x);
          if (remove && at >= 0) selected.splice(at, 1);
          else if (!remove && at < 0) selected.push(x);
        });
        q.set(key, selected.join(","));
      } else q.set(key, value);
    });
    if (!explicitPage) q.set("page", "1");
    return q;
  }
  function syncControls(root) {
    var q = current(root);
    root.querySelectorAll("[data-catalog-query]").forEach(function(link) {
      var tree = link.getAttribute("data-catalog-category");
      if (tree) {
        var node = link.closest("li"), selected = (q.get("categoryIds") || "").split(","), single = root.getAttribute("data-catalog-category-single") === "true";
        var ids = Array.from(node.querySelectorAll("[data-catalog-category]"), (child) => child.getAttribute("data-catalog-category").split(",")[0]);
        var all = single ? selected.includes(ids[0]) : ids.every((id) => selected.includes(id));
        var partial = !single && !all && ids.some((id) => selected.includes(id));
        var state = all ? "all" : partial ? "partial" : "none";
        var first = node.firstElementChild;
        if (node.getAttribute("data-state") !== state && first?.tagName === "DETAILS") first.open = state !== "none";
        node.setAttribute("data-state", state);
        link.classList.toggle("is-active", all);
        link.classList.toggle("is-partial", partial);
        if (all) link.setAttribute("aria-current", "true");
        else link.removeAttribute("aria-current");
        link.setAttribute("aria-checked", all ? "true" : partial ? "mixed" : "false");
        var box = link.querySelector("input");
        if (box) {
          box.checked = all;
          box.indeterminate = partial;
        }
        return;
      }
      var a = action(root, link), active = true, count = 0;
      a.target.forEach(function(value, key) {
        if (key === "page") return;
        count++;
        if (/^(categoryIds|brandIds|tagIds|option\.)/.test(key)) {
          var chosen = (q.get(key) || "").split(","), values = selection(a, key);
          active = active && values.length > 0 && values.every(function(x) {
            return chosen.indexOf(x) >= 0;
          });
        } else active = active && (q.get(key) || "") === value;
      });
      var choice = toggleChoice(a, q);
      active = choice ? choice.active : active && count > 0;
      link.classList.toggle("is-active", active);
      if (active) link.setAttribute("aria-current", "true");
      else link.removeAttribute("aria-current");
    });
    root.querySelectorAll('[data-catalog-price-form] input[type="range"]').forEach(function(input) {
      var value = q.get(input.name) || (input.name === "minPrice" ? input.min : input.max);
      if (input._catalogQueryValue !== value) {
        input.value = value;
        input._catalogQueryValue = value;
      }
      input.nextElementSibling.value = input.value;
    });
  }
  function navigate(root, q, push) {
    if (global.WPSitePreview?.active) {
      root._catalogPreviewQuery = q;
      return global.WPSiteData.refresh(root);
    }
    var u = new URL(global.location.href);
    q.forEach(function(value, key) {
      u.searchParams.set(key, value);
    });
    if (push) global.history.pushState(null, "", u.pathname + u.search + u.hash);
    return global.WPSiteData.refresh(root);
  }
  function publicField(item, binding) {
    var key = String(binding || "").replace(/^(item|product)\./, "");
    return ["seoTitle", "seoDescription", "minPrice", "priceRange"].includes(key) || Object.hasOwn(item, key);
  }
  function catalog(rootEl, data) {
    var root = rootEl;
    var host = root.querySelector("[data-catalog-results]"), template = root.querySelector("template[data-catalog-card]");
    if (!host || !template) return;
    var payload = data;
    if (!payload || !Array.isArray(payload.items)) throw new Error("无效的商品目录数据");
    var list = global.document.createElement("ul");
    list.className = "sky-product-list-items";
    if (!root._catalogPublished) {
      root._catalogPublished = /* @__PURE__ */ new Map();
      host.querySelectorAll("[data-catalog-id]").forEach((node) => root._catalogPublished.set(node.getAttribute("data-catalog-id"), node));
    }
    payload.items.forEach(function(item) {
      var row = template.content.firstElementChild.cloneNode(true), currency = root.getAttribute("data-catalog-currency");
      var published = root._catalogPublished.get(item.id);
      function prior(binding2, selector) {
        return binding2 && published && !publicField(item, binding2) ? published.querySelector(selector) : null;
      }
      var binding = root.getAttribute("data-catalog-link-field");
      var href = global.WPSitePreview?.active ? "" : prior(binding, "a[href]")?.getAttribute("href") || cardHref(root, item), title = "";
      row.querySelectorAll("[data-catalog-value]").forEach(function(node) {
        var binding2 = node.getAttribute("data-catalog-value");
        title = prior(binding2, ".sky-product-list-title")?.textContent || text(field(item, binding2));
        node.textContent = title;
        if (!title) node.parentElement?.remove();
      });
      row.querySelectorAll("[data-catalog-link]").forEach(function(node) {
        if (href) node.setAttribute("href", href);
        else node.removeAttribute("href");
      });
      row.querySelectorAll("[data-catalog-image]").forEach(function(node) {
        var binding2 = node.getAttribute("data-catalog-image"), alt = node.getAttribute("data-catalog-alt"), value = field(item, binding2);
        var image = safeURL(prior(binding2, "img")?.getAttribute("src") || (Array.isArray(value) ? value.find(Boolean) : value), true);
        if (!image) {
          node.parentElement.remove();
          return;
        }
        node.src = image;
        node.alt = prior(alt, "img")?.getAttribute("alt") || text(field(item, alt)) || title;
      });
      row.querySelectorAll("[data-catalog-price]").forEach(function(node) {
        var binding2 = node.getAttribute("data-catalog-price");
        node.textContent = prior(binding2, "." + node.className)?.textContent || price(text(field(item, binding2)), currency);
        if (!node.textContent) (node.className === "sky-product-list-price" ? node.parentElement : node).remove();
      });
      row.querySelectorAll("[data-catalog-tags]").forEach(function(node) {
        var binding2 = node.getAttribute("data-catalog-tags"), saved = prior(binding2, ".sky-product-list-tags"), rawTags = field(item, binding2);
        var tags = saved ? Array.from(saved.children, (t) => t.textContent) : Array.isArray(rawTags) ? rawTags.map((v) => String(v)) : rawTags ? [String(rawTags)] : [];
        tags.forEach(function(value) {
          var tag = global.document.createElement("li");
          tag.className = "sky-product-list-tag";
          tag.textContent = String(value);
          node.appendChild(tag);
        });
        if (!tags.length) node.remove();
      });
      list.appendChild(row);
    });
    host.replaceChildren(list);
    if (payload.items.length === 0) {
      var empty = global.document.createElement("p");
      empty.className = "sky-product-list-empty";
      empty.textContent = root.getAttribute("data-catalog-empty") || "";
      host.replaceChildren(empty);
    }
    var pager = root.querySelector("[data-catalog-pager]");
    if (pager) {
      let pageLink = function(page, label) {
        var a = global.document.createElement("a"), q = current(root);
        q.set("page", String(page));
        a.className = "sky-product-list-page";
        a.href = "?" + q.toString();
        a.setAttribute("data-catalog-page", String(page));
        a.textContent = label;
        pager.appendChild(a);
      };
      pager.replaceChildren();
      pager.hidden = payload.total <= payload.pageSize && payload.page <= 1;
      if (payload.page > 1) pageLink(payload.page - 1, root.getAttribute("data-catalog-prev"));
      var count = global.document.createElement("span");
      count.className = "sky-product-list-page-current";
      count.setAttribute("aria-current", "page");
      count.textContent = String(payload.page) + " / " + String(Math.max(1, Math.ceil(payload.total / payload.pageSize)));
      pager.appendChild(count);
      if (payload.page * payload.pageSize < payload.total) pageLink(payload.page + 1, root.getAttribute("data-catalog-next"));
    }
    var status = root.querySelector("[data-site-status]");
    if (status) status.textContent = "";
    prepareCatalog(root);
  }
  function prepareSearch(root) {
    var u = base(root), input = root.querySelector('[name="q"]');
    if (!root._searchReady) {
      if (input) input.value = new URLSearchParams(global.location.search).get("q") || "";
      root._searchReady = true;
    }
    u.searchParams.set("q", input ? input.value : "");
    root.setAttribute("data-site-read", u.pathname + u.search);
  }
  function search(root, data) {
    var host = root.querySelector("[data-search-results]"), template = root.querySelector("template[data-search-hit]");
    if (!host || !template) return;
    var payload = data;
    if (!payload || !Array.isArray(payload.articles) || !Array.isArray(payload.products)) throw new Error("无效的搜索数据");
    var list = global.document.createElement("ul");
    list.className = "sky-search-list";
    [...payload.articles, ...payload.products].forEach(function(hit) {
      var href = safeURL(hit.url, false);
      if (!href) return;
      var row = template.content.firstElementChild.cloneNode(true), title = row.querySelector(".sky-search-title"), excerpt = row.querySelector(".sky-search-excerpt");
      if (!global.WPSitePreview?.active) title.href = href;
      title.textContent = "title" in hit ? hit.title : hit.name;
      var raw = ("excerpt" in hit ? hit.excerpt : hit.subtitle).trim(), chars = Array.from(raw);
      excerpt.textContent = chars.slice(0, 120).join("") + (chars.length > 120 ? "…" : "");
      excerpt.hidden = !raw;
      list.appendChild(row);
    });
    host.replaceChildren(list);
    var input = root.querySelector('[name="q"]'), query = input ? input.value.trim() : "", status = root.querySelector("[data-site-status]");
    if (status) status.textContent = list.childElementCount ? "" : query ? (root.getAttribute("data-search-no-results") || "").replace("%s", query) : root.getAttribute("data-search-empty") || "";
  }
  global.WPSiteData.register("catalog", catalog, function(input) {
    prepareCatalog(input);
  });
  global.WPSiteData.register("search", search, function(input) {
    prepareSearch(input);
  });
  var readStates = ["default", "loading", "empty", "service-error"];
  function previewStatus(root, state, message) {
    var status = root.querySelector("[data-site-status]");
    if (status) status.textContent = message;
    if (state === "service-error") root.setAttribute("data-site-error", "true");
    else root.removeAttribute("data-site-error");
  }
  function previewBlocked(root, state, selector) {
    if (state !== "loading" && state !== "service-error") return false;
    root.querySelector(selector).replaceChildren();
    var pager = root.querySelector("[data-catalog-pager]");
    if (pager) pager.hidden = true;
    previewStatus(root, state, state === "loading" ? "模拟预览：正在读取…" : "模拟预览：读取失败");
    return true;
  }
  global.WPSiteData.registerPreview("catalog", function(rootEl, state) {
    var root = rootEl;
    prepareCatalog(root);
    if (previewBlocked(root, state, "[data-catalog-results]")) return;
    var q = current(root), min = Number(q.get("minPrice") || 0), max = q.get("maxPrice");
    var leaves = Array.from(root.querySelectorAll("[data-catalog-category]"), (node) => node.getAttribute("data-catalog-category")).filter((ids) => !ids.includes(","));
    var items = [
      { id: "preview-book", name: "模拟商品：笔记本", subtitle: "模拟文具", slug: "preview-book", url: "#", images: [], imageAlt: "", unit: "", comparePrice: null, price: 1900, maxPrice: 1900, tags: ["模拟样品"], category: leaves[0], onSale: true },
      { id: "preview-lamp", name: "模拟商品：台灯", subtitle: "模拟照明", slug: "preview-lamp", url: "#", images: [], imageAlt: "", unit: "", comparePrice: null, price: 12900, maxPrice: 12900, tags: ["模拟样品"], category: leaves[1] }
    ];
    items = state === "empty" ? [] : items.filter((item) => {
      if (item.price / 100 < min || max && item.price / 100 > Number(max) || q.get("onSale") === "true" && !item.onSale) return false;
      if (q.get("q") && !item.name.includes(q.get("q"))) return false;
      if (q.get("categoryIds") && !q.get("categoryIds").split(",").includes(item.category)) return false;
      return !Array.from(q).some(([key, value]) => value && /^(?:brandIds?|tagIds?|minRating$|option\.)/.test(key));
    });
    if (["priceDesc", "newest"].includes(q.get("orderBy"))) items.reverse();
    var u = base(root), size = Number(root.querySelector("[data-catalog-pager]") && q.get("pageSize")) || Number(u.searchParams.get("pageSize")) || items.length || 1;
    var page = root.querySelector("[data-catalog-pager]") ? Number(q.get("page")) || 1 : 1;
    catalog(root, { items: items.slice((page - 1) * size, page * size), total: items.length, page, pageSize: size });
    previewStatus(root, state, items.length ? "模拟预览：示例商品" : "模拟预览：没有匹配的商品");
  }, readStates);
  global.WPSiteData.registerPreview("search", function(rootEl, state) {
    var root = rootEl;
    prepareSearch(root);
    if (previewBlocked(root, state, "[data-search-results]")) return;
    var query = root.querySelector('[name="q"]').value.trim();
    var sample = [{ id: "preview-book", title: "模拟搜索：笔记本", excerpt: "模拟文具示例", url: "#" }, { id: "preview-lamp", title: "模拟搜索：台灯", excerpt: "模拟照明示例", url: "#" }];
    var hits = state === "empty" || !query ? [] : sample.filter((hit) => (hit.title + hit.excerpt).includes(query));
    search(root, { articles: hits, products: [] });
    var status = root.querySelector("[data-site-status]");
    previewStatus(root, state, "模拟预览：" + (status.textContent || "示例搜索结果"));
  }, readStates);
  global.document.addEventListener("click", function(event) {
    var mouse = event;
    var link = mouse.target.closest("[data-catalog-query],[data-catalog-page]");
    if (!link || mouse.button !== 0 || mouse.metaKey || mouse.ctrlKey || mouse.shiftKey || mouse.altKey) return;
    var root = link.closest("[data-site-catalog]");
    if (!root) return;
    mouse.preventDefault();
    var q = link.hasAttribute("data-catalog-page") ? current(root) : changeQuery(root, link);
    if (link.hasAttribute("data-catalog-page")) q.set("page", link.getAttribute("data-catalog-page"));
    navigate(root, q, true);
  });
  global.document.addEventListener("input", function(event) {
    var slider = event.target.closest('[data-catalog-price-form] input[type="range"]');
    if (slider) slider.nextElementSibling.value = slider.value;
  });
  global.document.addEventListener("submit", function(event) {
    var form = event.target;
    if (form.hasAttribute("data-site-search-form")) {
      event.preventDefault();
      var root = form.closest("[data-site-search]");
      if (!global.WPSitePreview?.active) {
        var u = new URL(global.location.href);
        u.searchParams.set("q", form.querySelector('[name="q"]').value);
        global.history.pushState(null, "", u.pathname + u.search + u.hash);
      }
      global.WPSiteData.refresh(root);
    }
    if (form.hasAttribute("data-catalog-price-form")) {
      event.preventDefault();
      var catalogRoot = form.closest("[data-site-catalog]"), q = current(catalogRoot);
      new FormData(form).forEach(function(value, key) {
        if (filterKey(key)) q.set(key, String(value));
      });
      q.set("page", "1");
      navigate(catalogRoot, q, true);
    }
  });
  global.addEventListener("popstate", function() {
    global.document.querySelectorAll("[data-site-catalog],[data-site-search]").forEach(function(root) {
      if (root.hasAttribute("data-site-search")) root._searchReady = false;
      global.WPSiteData.refresh(root);
    });
  });
})(window);
