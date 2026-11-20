// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
const WEBHOOK_SCHEME_RE = /^https:\/\//i;
const LIST_SEPARATOR_RE = /[，、]/g;
function readJSON(id, fallback) {
  var el = document.getElementById(id);
  if (!el) {
    return fallback;
  }
  try {
    return JSON.parse(el.textContent || "");
  } catch (e) {
    return fallback;
  }
}
var PARAM_HINT_FALLBACK = {
  trigger: "入口不需要参数。",
  delay: "等待分钟数，例如 1440 表示一天。",
  email: "邮件模板的 template_key。",
  tag: "要加的标签（逗号分隔），减标签用「- 标签」。",
  filter: "条件（逗号分隔）：opened / clicked / subscribed / has_tag:标签。",
  list_status_branch: "按联系人状态分流，不需要参数。",
  ab_test: "变体与权重在图上编辑；权重之和必须是 100。",
  webhook: "https 回调地址（内网地址会被拒绝）。",
  end: "结束不需要参数。"
};
function parseParam(type, raw) {
  var v = (raw || "").trim();
  if (type === "delay") {
    var n = parseInt(v, 10);
    if (!isFinite(n) || n <= 0) {
      return { ok: false, error: "等待分钟数要填正整数" };
    }
    return { ok: true, params: { minutes: n } };
  }
  if (type === "email") {
    if (!v) {
      return { ok: false, error: "发信节点要选邮件模板" };
    }
    return { ok: true, params: { template_key: v } };
  }
  if (type === "tag") {
    var tags = splitList(v);
    if (!tags.length) {
      return { ok: false, error: "标签节点要填要加的标签" };
    }
    return { ok: true, params: { add: tags } };
  }
  if (type === "branch" || type === "filter") {
    var conds = splitList(v);
    if (!conds.length) {
      return { ok: false, error: "条件分支至少填一个条件" };
    }
    return { ok: true, params: { conditions: conds } };
  }
  if (type === "webhook") {
    if (!WEBHOOK_SCHEME_RE.test(v)) {
      return { ok: false, error: "回调地址必须以 https:// 开头" };
    }
    return { ok: true, params: { url: v } };
  }
  return { ok: true, params: {} };
}
function splitList(raw) {
  return (raw || "").replace(LIST_SEPARATOR_RE, ",").split(",").map(function(s) {
    return s.trim();
  }).filter(function(s) {
    return s !== "";
  });
}
export {
  PARAM_HINT_FALLBACK,
  parseParam,
  readJSON,
  splitList
};
