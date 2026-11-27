// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { get, set } from "./base.js";
import { paletteItems } from "../../core.js";
const WF_PATH = "props.advanced.workflow";
const MAX_RULES = 50;
const MAX_ACTIONS = 10;
const MAX_LEAVES = 20;
const MAX_GROUPS = 5;
const MAX_DEPTH = 3;
const MAX_DELAY = 3600;
const TRIGGERS = [
  ["click", "点击时"],
  ["inview", "滚入视口时"],
  ["load", "页面加载后"],
  ["delay", "停留 N 秒后"],
  ["submit", "表单提交成功后"],
  ["resize", "视口尺寸变化时"]
];
const ACTIONS = [
  ["show", "显示"],
  ["hide", "隐藏"],
  ["toggle", "切换显示"],
  ["load", "加载（显示）"],
  ["addclass", "添加类名"],
  ["removeclass", "移除类名"],
  ["scrollto", "滚动到"],
  ["settext", "替换文字"],
  ["goto", "跳转链接"]
];
const SOURCES = [
  ["url", "网址参数"],
  ["field", "表单字段"],
  ["viewport", "视口宽度"],
  ["device", "设备类型"],
  ["time", "时间"]
];
const OPS = [
  ["eq", "等于"],
  ["ne", "不等于"],
  ["contains", "包含"],
  ["exists", "存在"],
  ["in", "属于其中之一"],
  ["gt", "大于"],
  ["lt", "小于"],
  ["gte", "不小于"],
  ["lte", "不大于"],
  ["between", "介于"]
];
const DEVICES = [["desktop", "桌面"], ["tablet", "平板"], ["mobile", "手机"]];
const SOURCE_OPS = {
  url: ["eq", "ne", "contains", "exists", "in"],
  field: ["eq", "ne", "contains", "exists", "in", "gt", "lt", "gte", "lte"],
  viewport: ["eq", "ne", "gt", "lt", "gte", "lte", "between"],
  device: ["eq", "ne", "in"],
  time: ["between", "in", "eq", "ne"]
};
const ACTION_NEEDS = {
  show: { target: true, value: "none" },
  hide: { target: true, value: "none" },
  toggle: { target: true, value: "none" },
  load: { target: true, value: "none" },
  scrollto: { target: true, value: "none" },
  addclass: { target: true, value: "classes" },
  removeclass: { target: true, value: "classes" },
  settext: { target: true, value: "text" },
  goto: { target: false, value: "url" }
};
function clone(value) {
  return JSON.parse(JSON.stringify(value));
}
function pairLabel(pairs, value) {
  for (var i = 0; i < pairs.length; i++) {
    if (pairs[i][0] === value) {
      return pairs[i][1];
    }
  }
  return value;
}
function readWorkflow(ctx) {
  var raw = get(ctx, WF_PATH);
  if (!raw || !Array.isArray(raw.rules)) {
    return { rules: [] };
  }
  return clone(raw);
}
function documentNodes(ctx) {
  var out = [];
  if (!ctx.self || !ctx.self.doc || !Array.isArray(ctx.self.doc.root)) {
    return out;
  }
  ctx.self.walk(ctx.self.doc.root, function(n) {
    out.push(n);
  });
  return out;
}
function nodeLabel(node) {
  for (var i = 0; i < paletteItems.length; i++) {
    if (paletteItems[i].type === node.type) {
      return paletteItems[i].label + " · " + node.id;
    }
  }
  return node.type + " · " + node.id;
}
function nodeChoices(nodes, keep) {
  var out = [];
  var seen = {};
  nodes.forEach(function(n) {
    seen[n.id] = true;
    out.push([n.id, nodeLabel(n)]);
  });
  if (keep && !seen[keep]) {
    out.push([keep, "（已删除）" + keep]);
  }
  return out;
}
function validateRule(r, label, nodes) {
  var errs = [];
  var ids = {};
  nodes.forEach(function(n) {
    ids[n.id] = true;
  });
  var trig = r.trigger || { type: "" };
  if (!trig.type) {
    errs.push(label + "：请选择触发方式");
  } else if (TRIGGERS.every(function(t) {
    return t[0] !== trig.type;
  })) {
    errs.push(label + "：触发方式「" + trig.type + "」不认识");
  }
  if (trig.type === "click") {
    if (trig.target && !ids[trig.target]) {
      errs.push(label + "：点击目标已不在页面上");
    }
  } else if (trig.type === "inview") {
    var ratio = Number(trig.value);
    if (trig.value == null || trig.value === "" || !isFinite(ratio) || ratio < 0 || ratio > 100) {
      errs.push(label + "：可见比例要在 0-100 之间");
    }
  } else if (trig.type === "delay") {
    var secs = Number(trig.value);
    if (trig.value == null || trig.value === "" || !isFinite(secs) || secs < 0 || secs > MAX_DELAY) {
      errs.push(label + "：停留秒数要在 0-" + MAX_DELAY + " 之间");
    }
  }
  if (!Array.isArray(r.actions) || r.actions.length === 0) {
    errs.push(label + "：至少要有一个动作");
  } else if (r.actions.length > MAX_ACTIONS) {
    errs.push(label + "：动作最多 " + MAX_ACTIONS + " 个");
  }
  (r.actions || []).forEach(function(a, ai) {
    var at = label + " · 动作 " + (ai + 1);
    var need = ACTION_NEEDS[a.type];
    if (!need) {
      errs.push(at + "：动作类型「" + a.type + "」不认识");
      return;
    }
    if (need.target) {
      if (!a.target) {
        errs.push(at + "：请选择目标组件");
      } else if (!ids[a.target]) {
        errs.push(at + "：目标组件已不在页面上");
      }
    }
    if (need.value === "none" && a.value) {
      errs.push(at + "：这个动作不需要填值");
    }
    if (need.value === "text" && !(a.value || "").trim()) {
      errs.push(at + "：请填写要替换的文字");
    }
    if (need.value === "classes" && !(a.value || "").trim()) {
      errs.push(at + "：请填写类名");
    }
    if (need.value === "url") {
      var v = (a.value || "").trim();
      if (!v) {
        errs.push(at + "：请填写跳转地址");
      } else if (/^(javascript|data|vbscript|file|blob):/i.test(v) || v.slice(0, 2) === "//") {
        errs.push(at + "：只允许 / 开头的站内路径或 http(s) 链接");
      } else if (v.charAt(0) !== "/" && !/^https?:\/\//i.test(v)) {
        errs.push(at + "：只允许 / 开头的站内路径或 http(s) 链接");
      }
    }
  });
  if (r.when) {
    errs = errs.concat(validateGroup(r.when, label + " · 条件", 1, nodes));
  }
  return errs;
}
function validateGroup(g, label, depth, nodes) {
  var errs = [];
  if (depth > MAX_DEPTH) {
    errs.push(label + "：条件嵌套最多 " + MAX_DEPTH + " 层");
    return errs;
  }
  var leaves = g.leaves || [];
  var groups = g.groups || [];
  if (leaves.length > MAX_LEAVES) {
    errs.push(label + "：条件最多 " + MAX_LEAVES + " 条");
  }
  if (groups.length > MAX_GROUPS) {
    errs.push(label + "：子条件组最多 " + MAX_GROUPS + " 个");
  }
  leaves.forEach(function(leaf, i) {
    errs = errs.concat(validateLeaf(leaf, label + " · 第 " + (i + 1) + " 条", nodes));
  });
  groups.forEach(function(child, i) {
    errs = errs.concat(validateGroup(child, label + " · 组 " + (i + 1), depth + 1, nodes));
  });
  return errs;
}
function validateLeaf(leaf, label, nodes) {
  var errs = [];
  var allowed = SOURCE_OPS[leaf.source];
  if (!allowed) {
    return [label + "：条件来源「" + leaf.source + "」不认识"];
  }
  if (allowed.indexOf(leaf.op) < 0) {
    errs.push(label + "：" + pairLabel(SOURCES, leaf.source) + "不支持「" + pairLabel(OPS, leaf.op) + "」");
  }
  if (leaf.source === "url" || leaf.source === "field") {
    if (!(leaf.key || "").trim()) {
      errs.push(label + "：请填写参数名");
    }
  }
  if (leaf.source === "time") {
    if (leaf.key === "weekday") {
      if (!(leaf.value || "").trim()) {
        errs.push(label + "：请填写星期（1-7，逗号分隔）");
      }
    } else if (!/^\d{2}:\d{2}\s*-\s*\d{2}:\d{2}$/.test((leaf.value || "").trim())) {
      errs.push(label + "：时段要写成 09:00-18:00");
    }
    return errs;
  }
  if (leaf.op !== "exists" && !(leaf.value || "").trim()) {
    errs.push(label + "：请填写比较值");
  }
  if (leaf.op === "exists" && (leaf.value || "").trim()) {
    errs.push(label + "：「存在」不需要填值");
  }
  if (leaf.op === "between" && !(leaf.value2 || "").trim()) {
    errs.push(label + "：「介于」需要第二个值");
  }
  return errs;
}
function validateWorkflow(w, nodes) {
  var errs = [];
  if (w.rules.length > MAX_RULES) {
    errs.push("规则最多 " + MAX_RULES + " 条");
  }
  w.rules.forEach(function(r, i) {
    if (r.disabled) {
      return;
    }
    errs = errs.concat(validateRule(r, "规则 " + (i + 1), nodes));
  });
  return errs;
}
function workflowPanel(ctx) {
  var nodes = documentNodes(ctx);
  var root = document.createElement("div");
  root.className = "wb-wf";
  ctx.panel.appendChild(root);
  var errBox = document.createElement("div");
  errBox.className = "wb-wf-errors";
  errBox.hidden = true;
  function current() {
    return readWorkflow(ctx);
  }
  function paintErrors(errs) {
    errBox.textContent = "";
    if (!errs.length) {
      errBox.hidden = true;
      return;
    }
    errBox.hidden = false;
    errs.slice(0, 6).forEach(function(msg) {
      var line = document.createElement("div");
      line.className = "wb-wf-error";
      line.textContent = msg;
      errBox.appendChild(line);
    });
    if (errs.length > 6) {
      var more = document.createElement("div");
      more.className = "wb-wf-error";
      more.textContent = "还有 " + (errs.length - 6) + " 处问题…";
      errBox.appendChild(more);
    }
  }
  function save(next, structural) {
    if (ctx.node.locked) {
      return;
    }
    var errs = validateWorkflow(next, nodes);
    ctx.self.snapshot();
    set(ctx, WF_PATH, next.rules.length ? next : null);
    ctx.self.renderTree();
    ctx.self.renderUI();
    if (!errs.length) {
      ctx.self.patchCanvas(ctx.node.id);
    }
    if (structural) {
      if (ctx.self.syncInspector) {
        ctx.self.syncInspector();
      }
    } else {
      paintErrors(errs);
    }
  }
  function update(fn, structural) {
    var w = current();
    fn(w);
    save(w, structural);
  }
  function selectRow(label, value, pairs, onChange, extra) {
    var wrap = document.createElement("div");
    wrap.className = "wb-field wb-wf-field";
    var cap = document.createElement("label");
    cap.textContent = label;
    wrap.appendChild(cap);
    var sel = document.createElement("select");
    pairs.forEach(function(pair) {
      var opt = document.createElement("option");
      opt.value = pair[0];
      opt.textContent = pair[1];
      if (pair[0] === value) {
        opt.selected = true;
      }
      sel.appendChild(opt);
    });
    sel.addEventListener("change", function() {
      onChange(sel.value);
    });
    wrap.appendChild(sel);
    (extra || []).forEach(function(el) {
      wrap.appendChild(el);
    });
    return wrap;
  }
  function textRow(label, value, placeholder, onChange, structural) {
    var wrap = document.createElement("div");
    wrap.className = "wb-field wb-wf-field";
    var cap = document.createElement("label");
    cap.textContent = label;
    wrap.appendChild(cap);
    var input = document.createElement("input");
    input.type = "text";
    input.value = value == null ? "" : String(value);
    if (placeholder) {
      input.placeholder = placeholder;
    }
    input.addEventListener("change", function() {
      onChange(input.value.trim());
    });
    wrap.appendChild(input);
    return wrap;
  }
  function checkRow(label, checked, onChange) {
    var wrap = document.createElement("label");
    wrap.className = "wb-check-field wb-wf-check";
    var input = document.createElement("input");
    input.type = "checkbox";
    input.checked = !!checked;
    input.addEventListener("change", function() {
      onChange(input.checked);
    });
    wrap.appendChild(input);
    wrap.appendChild(document.createTextNode(label));
    return wrap;
  }
  function rangeRow(label, value, min, max, unit, onChange) {
    var wrap = document.createElement("div");
    wrap.className = "wb-field wb-wf-field";
    var cap = document.createElement("label");
    cap.textContent = label;
    wrap.appendChild(cap);
    var row = document.createElement("div");
    row.className = "wb-wf-range";
    var range = document.createElement("input");
    range.type = "range";
    range.className = "wb-range";
    range.min = String(min);
    range.max = String(max);
    range.step = "1";
    range.value = String(value);
    var num = document.createElement("input");
    num.type = "number";
    num.min = String(min);
    num.max = String(max);
    num.step = "1";
    num.value = String(value);
    var timer = null;
    function flush(delay) {
      if (timer) {
        clearTimeout(timer);
        timer = null;
      }
      timer = setTimeout(function() {
        timer = null;
        var v = Number(num.value === "" ? range.value : num.value);
        if (!isFinite(v)) {
          return;
        }
        v = Math.min(max, Math.max(min, Math.round(v)));
        onChange(v);
      }, delay);
    }
    range.addEventListener("input", function() {
      num.value = range.value;
      flush(160);
    });
    range.addEventListener("change", function() {
      num.value = range.value;
      flush(0);
    });
    num.addEventListener("change", function() {
      if (num.value !== "") {
        range.value = num.value;
      }
      flush(0);
    });
    row.appendChild(range);
    row.appendChild(num);
    wrap.appendChild(row);
    if (unit) {
      var suf = document.createElement("div");
      suf.className = "wb-field-hint is-help";
      suf.textContent = unit;
      wrap.appendChild(suf);
    }
    return wrap;
  }
  function iconBtn(text, title, onClick) {
    var b = document.createElement("button");
    b.type = "button";
    b.className = "wb-btn wb-btn-sm wb-btn-secondary wb-wf-iconbtn";
    b.textContent = text;
    b.title = title;
    b.addEventListener("click", onClick);
    return b;
  }
  function addBtn(text, onClick) {
    var b = document.createElement("button");
    b.type = "button";
    b.className = "wb-btn wb-btn-sm wb-btn-secondary wb-wf-add";
    b.textContent = text;
    b.addEventListener("click", onClick);
    return b;
  }
  function triggerSection(rule, idx) {
    var box = document.createElement("div");
    box.className = "wb-wf-sec";
    var title = document.createElement("div");
    title.className = "wb-wf-sec-title";
    title.textContent = "触发";
    box.appendChild(title);
    box.appendChild(selectRow("什么时候", rule.trigger.type || "click", TRIGGERS, function(v) {
      update(function(w) {
        var r = w.rules[idx];
        var next = { type: v };
        if (v === "click") {
          if (r.trigger.target) {
            next.target = r.trigger.target;
          }
          next.block = r.trigger.block ? true : void 0;
        } else if (v === "inview") {
          next.value = r.trigger.type === "inview" ? r.trigger.value : "50";
        } else if (v === "delay") {
          next.value = r.trigger.type === "delay" ? r.trigger.value : "3";
        }
        if (next.block === void 0) {
          delete next.block;
        }
        r.trigger = next;
      }, true);
    }));
    if (rule.trigger.type === "click") {
      var selfChoice = [["", "（触发元素自身）"]];
      var choices = selfChoice.concat(nodeChoices(nodes, rule.trigger.target || ""));
      box.appendChild(selectRow("点击哪个目标", rule.trigger.target || "", choices, function(v) {
        update(function(w) {
          if (v) {
            w.rules[idx].trigger.target = v;
          } else {
            delete w.rules[idx].trigger.target;
          }
        }, true);
      }));
      box.appendChild(checkRow("拦截链接跳转（不跟着 href 走）", !!rule.trigger.block, function(v) {
        update(function(w) {
          if (v) {
            w.rules[idx].trigger.block = true;
          } else {
            delete w.rules[idx].trigger.block;
          }
        }, false);
      }));
    } else if (rule.trigger.type === "inview") {
      box.appendChild(rangeRow(
        "可见比例",
        Number(rule.trigger.value || "50") || 0,
        0,
        100,
        "元素露出多少（%）算「进入视口」。",
        function(v) {
          update(function(w) {
            w.rules[idx].trigger.value = String(v);
          }, false);
        }
      ));
    } else if (rule.trigger.type === "delay") {
      box.appendChild(rangeRow(
        "停留秒数",
        Number(rule.trigger.value || "3") || 0,
        0,
        MAX_DELAY,
        "页面打开后等这么多秒再执行（最多 " + MAX_DELAY + " 秒）。",
        function(v) {
          update(function(w) {
            w.rules[idx].trigger.value = String(v);
          }, false);
        }
      ));
    } else if (rule.trigger.type === "load") {
      box.appendChild(hintLine("页面一加载就执行，适合改初始状态。"));
    } else if (rule.trigger.type === "submit") {
      box.appendChild(hintLine("表单提交成功后执行；原生表单提交即触发，HTMX 表单等请求成功。"));
    } else if (rule.trigger.type === "resize") {
      box.appendChild(hintLine("视口跨过 768 / 1024 像素时执行，可用于按设备改布局。"));
    }
    return box;
  }
  function hintLine(text) {
    var el = document.createElement("div");
    el.className = "wb-field-hint is-help";
    el.textContent = text;
    return el;
  }
  function leafRow(leaf, path, depth) {
    var row = document.createElement("div");
    row.className = "wb-wf-cond";
    var opsFor = SOURCE_OPS[leaf.source] || ["eq"];
    var opPairs = OPS.filter(function(o) {
      return opsFor.indexOf(o[0]) >= 0;
    });
    var isTime = leaf.source === "time";
    var timeMode = isTime && leaf.key === "weekday" ? "weekday" : "range";
    var head2 = document.createElement("div");
    head2.className = "wb-wf-cond-head";
    head2.appendChild(selectRow("来源", leaf.source || "url", SOURCES, function(v) {
      mutateLeaf(path, function(l) {
        l.source = v;
        var allowed = SOURCE_OPS[v] || ["eq"];
        if (allowed.indexOf(l.op) < 0) {
          l.op = allowed[0];
        }
        if (v === "viewport") {
          delete l.key;
        }
        if (v === "device") {
          delete l.key;
          l.value = "mobile";
          delete l.value2;
        }
        if (v === "time") {
          delete l.key;
          l.op = "between";
          l.value = "09:00-18:00";
          delete l.value2;
        }
        if (v === "url" || v === "field") {
          if (!l.key) {
            l.key = "utm_source";
          }
        }
        if (l.op === "exists") {
          delete l.value;
          delete l.value2;
        }
      }, true);
    }));
    if (isTime) {
      head2.appendChild(selectRow(
        "判断",
        timeMode === "weekday" ? "weekday" : "range",
        [["range", "一天中的时段"], ["weekday", "星期几"]],
        function(v) {
          mutateLeaf(path, function(l) {
            if (v === "weekday") {
              l.key = "weekday";
              l.op = "in";
              l.value = "1,2,3,4,5";
              delete l.value2;
            } else {
              delete l.key;
              l.op = "between";
              l.value = "09:00-18:00";
              delete l.value2;
            }
          }, true);
        }
      ));
      if (timeMode === "weekday") {
        head2.appendChild(textRow("星期几", leaf.value || "", "1-7，逗号分隔（1=周一）", function(v) {
          mutateLeaf(path, function(l) {
            l.value = v;
          }, false);
        }));
      } else {
        head2.appendChild(textRow("时段", leaf.value || "", "09:00-18:00（可跨零点，如 22:00-02:00）", function(v) {
          mutateLeaf(path, function(l) {
            l.value = v;
          }, false);
        }));
      }
    } else {
      if (leaf.source === "url" || leaf.source === "field") {
        head2.appendChild(textRow("参数名", leaf.key || "", leaf.source === "field" ? "name 属性" : "utm_source", function(v) {
          mutateLeaf(path, function(l) {
            l.key = v;
          }, false);
        }));
      }
      head2.appendChild(selectRow("比较", leaf.op || "eq", opPairs, function(v) {
        mutateLeaf(path, function(l) {
          l.op = v;
          if (v === "exists") {
            delete l.value;
            delete l.value2;
          } else if (v === "between") {
            if (!l.value) {
              l.value = "0";
            }
            l.value2 = l.value2 || "100";
          } else {
            delete l.value2;
          }
        }, true);
      }));
      if (leaf.op !== "exists") {
        if (leaf.source === "device") {
          head2.appendChild(selectRow("值", leaf.value || "mobile", DEVICES, function(v) {
            mutateLeaf(path, function(l) {
              l.value = v;
            }, false);
          }));
        } else if (leaf.source === "viewport") {
          head2.appendChild(textRow(leaf.op === "between" ? "从" : "宽度", leaf.value || "", "像素，如 768", function(v) {
            mutateLeaf(path, function(l) {
              l.value = v;
            }, false);
          }));
          if (leaf.op === "between") {
            head2.appendChild(textRow("到", leaf.value2 || "", "像素，如 1024", function(v) {
              mutateLeaf(path, function(l) {
                l.value2 = v;
              }, false);
            }));
          }
        } else {
          head2.appendChild(textRow(
            leaf.op === "between" ? "从" : "值",
            leaf.value || "",
            leaf.source === "field" ? "字段值，如 1" : "值，可用逗号分隔多个",
            function(v) {
              mutateLeaf(path, function(l) {
                l.value = v;
              }, false);
            }
          ));
          if (leaf.op === "between") {
            head2.appendChild(textRow("到", leaf.value2 || "", "值", function(v) {
              mutateLeaf(path, function(l) {
                l.value2 = v;
              }, false);
            }));
          }
        }
      }
    }
    var del = iconBtn("×", "删除这条条件", function() {
      removeLeaf(path);
    });
    head2.appendChild(del);
    row.appendChild(head2);
    if (depth > 1) {
      row.classList.add("is-nested");
    }
    return row;
  }
  function mutateLeaf(path, fn, structural) {
    update(function(w) {
      var owner = groupAt(w.rules[path[0]].when, path);
      if (!owner) {
        return;
      }
      var leaf = owner.leaves ? owner.leaves[path[path.length - 1]] : void 0;
      if (!leaf) {
        return;
      }
      fn(leaf);
    }, structural);
  }
  function groupAt(root2, path) {
    var cur = root2;
    for (var i = 1; i < path.length - 1; i++) {
      var next = (cur.groups || [])[path[i]];
      if (!next) {
        return null;
      }
      cur = next;
    }
    return cur;
  }
  function removeLeaf(path) {
    update(function(w) {
      var owner = groupAt(w.rules[path[0]].when, path);
      if (!owner || !owner.leaves) {
        return;
      }
      owner.leaves.splice(path[path.length - 1], 1);
      pruneEmptyGroups(w.rules[path[0]]);
    }, true);
  }
  function pruneEmptyGroups(rule) {
    function clean(g) {
      if (g.groups) {
        g.groups = g.groups.filter(function(child) {
          return clean(child);
        });
        if (!g.groups.length) {
          delete g.groups;
        }
      }
      return (g.leaves || []).length > 0 || (g.groups || []).length > 0;
    }
    if (rule.when && !clean(rule.when)) {
      delete rule.when;
    }
  }
  function groupBlock(rule, ruleIdx, group, path, depth) {
    var box = document.createElement("div");
    box.className = "wb-wf-group";
    if (depth > 1) {
      box.classList.add("is-nested");
    }
    var bar = document.createElement("div");
    bar.className = "wb-wf-group-bar";
    bar.appendChild(selectRow(
      "满足",
      (group.match || "all") === "any" ? "any" : "all",
      [["all", "全部条件"], ["any", "任一条件"]],
      function(v) {
        update(function(w) {
          var owner = groupAt(w.rules[ruleIdx].when, path.concat([-1]));
          if (owner) {
            owner.match = v;
          }
        }, false);
      }
    ));
    bar.appendChild(checkRow("取反（全部不满足时才算成立）", !!group.negate, function(v) {
      update(function(w) {
        var owner = groupAt(w.rules[ruleIdx].when, path.concat([-1]));
        if (owner) {
          if (v) {
            owner.negate = true;
          } else {
            delete owner.negate;
          }
        }
      }, false);
    }));
    box.appendChild(bar);
    (group.leaves || []).forEach(function(leaf, li) {
      box.appendChild(leafRow(leaf, [ruleIdx].concat(path, [li]), depth));
    });
    (group.groups || []).forEach(function(child, gi) {
      box.appendChild(groupBlock(rule, ruleIdx, child, path.concat([gi]), depth + 1));
    });
    var tools = document.createElement("div");
    tools.className = "wb-inline-btns";
    var leafCap = (group.leaves || []).length >= MAX_LEAVES;
    var addLeaf = addBtn("＋ 添加条件", function() {
      update(function(w) {
        var owner = groupAt(w.rules[ruleIdx].when, path.concat([-1]));
        if (!owner) {
          return;
        }
        if (!owner.leaves) {
          owner.leaves = [];
        }
        owner.leaves.push({ source: "url", key: "utm_source", op: "exists" });
      }, true);
    });
    addLeaf.disabled = leafCap;
    tools.appendChild(addLeaf);
    var canGroup = depth < MAX_DEPTH && (group.groups || []).length < MAX_GROUPS;
    var addGroup = addBtn("＋ 添加条件组", function() {
      update(function(w) {
        var owner = groupAt(w.rules[ruleIdx].when, path.concat([-1]));
        if (!owner) {
          return;
        }
        if (!owner.groups) {
          owner.groups = [];
        }
        owner.groups.push({ match: "all", leaves: [{ source: "url", key: "utm_source", op: "exists" }] });
      }, true);
    });
    addGroup.disabled = !canGroup;
    if (!canGroup) {
      addGroup.title = depth >= MAX_DEPTH ? "条件嵌套最多 " + MAX_DEPTH + " 层" : "一层里最多 " + MAX_GROUPS + " 个条件组";
    }
    tools.appendChild(addGroup);
    box.appendChild(tools);
    return box;
  }
  function conditionsSection(rule, idx) {
    var box = document.createElement("div");
    box.className = "wb-wf-sec";
    var det = document.createElement("details");
    det.className = "wb-wf-details";
    det.open = true;
    var summary = document.createElement("summary");
    summary.className = "wb-wf-sec-title";
    summary.textContent = rule.when ? "条件（满足才执行）" : "条件（未设置 = 一定执行）";
    det.appendChild(summary);
    if (!rule.when) {
      det.appendChild(hintLine("不设条件时，触发一到就执行。"));
    } else {
      var wrap = document.createElement("div");
      wrap.appendChild(groupBlock(rule, idx, rule.when, [], 1));
      det.appendChild(wrap);
    }
    det.appendChild(addBtn(rule.when ? "＋ 添加条件" : "＋ 添加第一条条件（设置条件）", function() {
      update(function(w) {
        var r = w.rules[idx];
        if (!r.when) {
          r.when = { match: "all", leaves: [] };
        }
        if (!r.when.leaves) {
          r.when.leaves = [];
        }
        r.when.leaves.push({ source: "url", key: "utm_source", op: "exists" });
      }, true);
    }));
    box.appendChild(det);
    return box;
  }
  function actionRow(rule, ruleIdx, action, ai) {
    var row = document.createElement("div");
    row.className = "wb-wf-act";
    var need = ACTION_NEEDS[action.type] || ACTION_NEEDS.show;
    row.appendChild(selectRow("动作", action.type || "show", ACTIONS, function(v) {
      update(function(w) {
        var a = w.rules[ruleIdx].actions[ai];
        var next = { type: v };
        var n = ACTION_NEEDS[v];
        if (n.target) {
          next.target = a.target || ctx.node.id;
        }
        if (n.value === "url") {
          next.value = a.value && /^[\/]|^https?:/i.test(a.value) ? a.value : "/";
        } else if (n.value === "text") {
          next.value = "";
        } else if (n.value === "classes") {
          next.value = "is-open";
        }
        w.rules[ruleIdx].actions[ai] = next;
      }, true);
    }));
    var targetChoices = nodeChoices(nodes, action.target || "");
    if (need.target) {
      row.appendChild(selectRow("目标", action.target || "", targetChoices, function(v) {
        update(function(w) {
          w.rules[ruleIdx].actions[ai].target = v;
        }, false);
      }));
    }
    if (need.value !== "none") {
      var label = need.value === "url" ? "跳转地址" : need.value === "text" ? "替换成" : "类名";
      var placeholder = need.value === "url" ? "/new-path 或 https://…" : need.value === "text" ? "要显示的文字" : "类名，空格分隔多个";
      row.appendChild(textRow(label, action.value || "", placeholder, function(v) {
        update(function(w) {
          if (v) {
            w.rules[ruleIdx].actions[ai].value = v;
          } else {
            delete w.rules[ruleIdx].actions[ai].value;
          }
        }, false);
      }));
    }
    var del = iconBtn("×", "删除这个动作", function() {
      update(function(w) {
        w.rules[ruleIdx].actions.splice(ai, 1);
      }, true);
    });
    row.appendChild(del);
    return row;
  }
  function actionsSection(rule, idx) {
    var box = document.createElement("div");
    box.className = "wb-wf-sec";
    var title = document.createElement("div");
    title.className = "wb-wf-sec-title";
    title.textContent = "动作（按顺序执行）";
    box.appendChild(title);
    (rule.actions || []).forEach(function(action, ai) {
      box.appendChild(actionRow(rule, idx, action, ai));
    });
    var add = addBtn("＋ 添加动作", function() {
      update(function(w) {
        if (!w.rules[idx].actions) {
          w.rules[idx].actions = [];
        }
        w.rules[idx].actions.push({ type: "show", target: ctx.node.id });
      }, true);
    });
    if ((rule.actions || []).length >= MAX_ACTIONS) {
      add.disabled = true;
      add.title = "一条规则最多 " + MAX_ACTIONS + " 个动作";
    }
    box.appendChild(add);
    return box;
  }
  function ruleCard(rule, idx, total) {
    var card = document.createElement("div");
    card.className = "wb-wf-rule" + (rule.disabled ? " is-disabled" : "");
    var head2 = document.createElement("div");
    head2.className = "wb-wf-rule-head";
    var titleEl = document.createElement("span");
    titleEl.className = "wb-wf-rule-title";
    titleEl.textContent = "规则 " + (idx + 1);
    head2.appendChild(titleEl);
    var tools = document.createElement("div");
    tools.className = "wb-wf-rule-tools";
    var enable = document.createElement("label");
    enable.className = "wb-wf-switch";
    var enableInput = document.createElement("input");
    enableInput.type = "checkbox";
    enableInput.checked = !rule.disabled;
    enableInput.addEventListener("change", function() {
      update(function(w) {
        if (enableInput.checked) {
          delete w.rules[idx].disabled;
        } else {
          w.rules[idx].disabled = true;
        }
      }, true);
    });
    enable.appendChild(enableInput);
    var enableText = document.createElement("span");
    enableText.textContent = rule.disabled ? "已停用" : "启用";
    enable.appendChild(enableText);
    tools.appendChild(enable);
    var up = iconBtn("↑", "上移", function() {
      update(function(w) {
        if (idx === 0) {
          return;
        }
        var moved = w.rules.splice(idx, 1)[0];
        w.rules.splice(idx - 1, 0, moved);
      }, true);
    });
    up.disabled = idx === 0;
    tools.appendChild(up);
    var down = iconBtn("↓", "下移", function() {
      update(function(w) {
        if (idx >= total - 1) {
          return;
        }
        var moved = w.rules.splice(idx, 1)[0];
        w.rules.splice(idx + 1, 0, moved);
      }, true);
    });
    down.disabled = idx >= total - 1;
    tools.appendChild(down);
    var del = iconBtn("删除", "删除这条规则", function() {
      if (del.dataset.armed !== "1") {
        del.dataset.armed = "1";
        del.classList.add("is-armed");
        del.textContent = "确认删除";
        setTimeout(function() {
          if (!del.dataset.armed) {
            return;
          }
          del.dataset.armed = "";
          del.classList.remove("is-armed");
          del.textContent = "删除";
        }, 3e3);
        return;
      }
      update(function(w) {
        w.rules.splice(idx, 1);
      }, true);
    });
    tools.appendChild(del);
    head2.appendChild(tools);
    card.appendChild(head2);
    card.appendChild(triggerSection(rule, idx));
    card.appendChild(conditionsSection(rule, idx));
    card.appendChild(actionsSection(rule, idx));
    var foot = document.createElement("div");
    foot.className = "wb-wf-rule-foot";
    foot.appendChild(checkRow("只执行一次", !!rule.once, function(v) {
      update(function(w) {
        if (v) {
          w.rules[idx].once = true;
        } else {
          delete w.rules[idx].once;
        }
      }, false);
    }));
    card.appendChild(foot);
    return card;
  }
  var wf = current();
  var head = document.createElement("div");
  head.className = "wb-wf-head";
  var count = document.createElement("span");
  count.className = "wb-wf-count";
  count.textContent = wf.rules.length ? wf.rules.length + " 条规则" : "还没有规则";
  head.appendChild(count);
  var addRule = addBtn("＋ 添加规则", function() {
    update(function(w) {
      w.rules.push({
        trigger: { type: "click" },
        actions: [{ type: "show", target: ctx.node.id }]
      });
    }, true);
  });
  if (wf.rules.length >= MAX_RULES) {
    addRule.disabled = true;
    addRule.title = "最多 " + MAX_RULES + " 条规则";
  }
  head.appendChild(addRule);
  root.appendChild(head);
  root.appendChild(errBox);
  if (!wf.rules.length) {
    var empty = document.createElement("button");
    empty.type = "button";
    empty.className = "wb-gallery-empty wb-wf-empty";
    empty.textContent = "还没有逻辑规则。添加一条，让这个组件在满足条件时才做事。";
    empty.addEventListener("click", function() {
      update(function(w) {
        w.rules.push({ trigger: { type: "click" }, actions: [{ type: "show", target: ctx.node.id }] });
      }, true);
    });
    root.appendChild(empty);
  } else {
    var list = document.createElement("div");
    list.className = "wb-wf-list";
    wf.rules.forEach(function(rule, i) {
      list.appendChild(ruleCard(rule, i, wf.rules.length));
    });
    root.appendChild(list);
    root.appendChild(hintLine("规则按顺序匹配；「条件」不设置时，触发一到就执行。停用的规则不会出现在页面上。"));
  }
  paintErrors(validateWorkflow(wf, nodes));
}
export {
  workflowPanel
};
