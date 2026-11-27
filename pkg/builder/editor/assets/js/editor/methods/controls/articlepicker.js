// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { get, commit } from "./base.js";
import { getHost } from "../../core.js";
const SEARCH_DEBOUNCE_MS = 300;
const SEARCH_LIMIT = 20;
function splitIDs(value) {
  var out = [];
  value.split(",").forEach(function(part) {
    var id = part.trim();
    if (id && out.indexOf(id) < 0) out.push(id);
  });
  return out;
}
function formatUpdatedAt(ms) {
  if (!ms) return "";
  var d = new Date(ms);
  if (isNaN(d.getTime())) return "";
  var pad = function(n) {
    return n < 10 ? "0" + n : String(n);
  };
  return d.getFullYear() + "-" + pad(d.getMonth() + 1) + "-" + pad(d.getDate()) + " " + pad(d.getHours()) + ":" + pad(d.getMinutes());
}
function shortID(id) {
  return id.slice(0, 8) + "…";
}
function searchArticles(query) {
  var fn = getHost().searchArticles;
  if (typeof fn !== "function") return Promise.reject(new Error("当前宿主未提供文章搜索"));
  return fn(query);
}
function articlePickerControl(ctx, label, path) {
  var readonly = !!ctx.node.locked;
  var ids = splitIDs(get(ctx, path) == null ? "" : String(get(ctx, path)));
  var titles = {};
  var hits = [];
  var seq = 0;
  var mountedDocument = ctx.self.doc;
  function active() {
    return wrap.isConnected && ctx.self.doc === mountedDocument && ctx.self.findNode(ctx.node.id) === ctx.node;
  }
  var timer = null;
  var status = "";
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  var cap = document.createElement("label");
  cap.textContent = label;
  wrap.appendChild(cap);
  var box = document.createElement("div");
  box.className = "wb-ap";
  wrap.appendChild(box);
  var searchRow = document.createElement("div");
  searchRow.className = "wb-ap-search";
  var input = document.createElement("input");
  input.type = "search";
  input.className = "wb-ap-q";
  input.placeholder = "搜索文章标题…";
  input.disabled = readonly;
  searchRow.appendChild(input);
  box.appendChild(searchRow);
  var hint = document.createElement("p");
  hint.className = "wb-ap-status";
  box.appendChild(hint);
  var hitList = document.createElement("div");
  hitList.className = "wb-ap-hits";
  box.appendChild(hitList);
  var picked = document.createElement("div");
  picked.className = "wb-ap-picked";
  box.appendChild(picked);
  function paintStatus(pending) {
    hint.textContent = pending ? "搜索中…" : status;
  }
  function paintHits() {
    hitList.textContent = "";
    hits.forEach(function(hit) {
      var row = document.createElement("button");
      row.type = "button";
      row.className = "wb-ap-hit";
      row.disabled = readonly;
      var chosen = ids.indexOf(hit.id) >= 0;
      if (chosen) row.classList.add("is-picked");
      var title = document.createElement("span");
      title.className = "wb-ap-hit-title";
      title.textContent = hit.title || "（无标题）";
      row.appendChild(title);
      if (hit.slug) {
        var slug = document.createElement("span");
        slug.className = "wb-ap-hit-slug";
        slug.textContent = hit.slug;
        row.appendChild(slug);
      }
      var stamp = document.createElement("span");
      stamp.className = "wb-ap-hit-time";
      stamp.textContent = formatUpdatedAt(hit.updatedAt);
      row.appendChild(stamp);
      if (chosen) {
        var badge = document.createElement("span");
        badge.className = "wb-ap-hit-flag";
        badge.textContent = "已选";
        row.appendChild(badge);
      }
      row.addEventListener("click", function() {
        if (chosen) return;
        write(ids.concat([hit.id]));
        if (!titles[hit.id]) titles[hit.id] = hit;
        paintHits();
        paintPicked();
      });
      hitList.appendChild(row);
    });
  }
  function paintPicked() {
    picked.textContent = "";
    var head = document.createElement("div");
    head.className = "wb-ap-pick-head";
    head.textContent = ids.length ? "已选 " + ids.length + " 篇 · 顺序即展示顺序" : "还没有指定文章";
    picked.appendChild(head);
    if (!ids.length) {
      var empty = document.createElement("p");
      empty.className = "wb-ap-empty";
      empty.textContent = "在上方搜索标题，点一下结果就加进来；不选则按组件的默认取文逻辑。";
      picked.appendChild(empty);
      return;
    }
    var list = document.createElement("ol");
    list.className = "wb-ap-list";
    ids.forEach(function(id, idx) {
      var row = document.createElement("li");
      row.className = "wb-ap-row";
      var no = document.createElement("span");
      no.className = "wb-ap-idx";
      no.textContent = String(idx + 1);
      row.appendChild(no);
      var main = document.createElement("div");
      main.className = "wb-ap-main";
      var title = document.createElement("span");
      title.className = "wb-ap-title";
      var known = titles[id];
      title.textContent = known && known.title ? known.title : shortID(id);
      if (!known) title.classList.add("is-pending");
      main.appendChild(title);
      if (known && known.slug) {
        var slug = document.createElement("span");
        slug.className = "wb-ap-slug";
        slug.textContent = known.slug;
        main.appendChild(slug);
      }
      row.appendChild(main);
      var acts = document.createElement("span");
      acts.className = "wb-ap-act";
      acts.appendChild(actButton("↑", "上移", idx === 0, function() {
        write(move(ids, idx, idx - 1));
      }));
      acts.appendChild(actButton("↓", "下移", idx === ids.length - 1, function() {
        write(move(ids, idx, idx + 1));
      }));
      acts.appendChild(actButton("×", "移除", false, function() {
        var next = ids.slice();
        next.splice(idx, 1);
        write(next);
        paintHits();
      }));
      row.appendChild(acts);
      list.appendChild(row);
    });
    picked.appendChild(list);
  }
  function actButton(text, title, disabled, run) {
    var b = document.createElement("button");
    b.type = "button";
    b.className = "wb-ap-btn";
    b.textContent = text;
    b.title = title;
    b.disabled = disabled || readonly;
    b.addEventListener("click", run);
    return b;
  }
  function move(list, from, to) {
    if (to < 0 || to >= list.length || from === to) return list;
    var next = list.slice();
    var moved = next.splice(from, 1)[0];
    next.splice(to, 0, moved);
    return next;
  }
  function write(next) {
    if (!active()) return;
    ids = next;
    commit(ctx, path, ids.join(","));
    paintPicked();
  }
  function bootstrap() {
    var wanted = ids.filter(function(id) {
      return !titles[id];
    });
    if (wanted.length) {
      searchArticles({ q: "", limit: wanted.length, ids: wanted }).then(function(rows) {
        if (!active()) return;
        rows.forEach(function(row) {
          titles[row.id] = row;
        });
        paintPicked();
      }, function() {
      });
    }
    runSearch("");
  }
  function runSearch(keyword) {
    var mine = ++seq;
    status = "";
    paintStatus(true);
    searchArticles({ q: keyword, limit: SEARCH_LIMIT }).then(function(rows) {
      if (mine !== seq || !active()) return;
      rows.forEach(function(row) {
        titles[row.id] = row;
      });
      hits = rows;
      status = rows.length ? "命中 " + rows.length + " 篇" : "没有匹配的文章";
      paintStatus(false);
      paintHits();
      paintPicked();
    }, function(err) {
      if (mine !== seq || !active()) return;
      hits = [];
      status = err instanceof Error ? err.message : "搜索失败，请重试";
      paintStatus(false);
      paintHits();
    });
  }
  input.addEventListener("input", function() {
    ++seq;
    if (timer !== null) window.clearTimeout(timer);
    var keyword = input.value.trim();
    timer = window.setTimeout(function() {
      timer = null;
      runSearch(keyword);
    }, SEARCH_DEBOUNCE_MS);
  });
  ctx.panel.appendChild(wrap);
  paintPicked();
  bootstrap();
}
export {
  articlePickerControl
};
