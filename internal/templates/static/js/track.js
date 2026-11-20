// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  var C_SRC = "gw_src";
  var C_FIRST = "gw_first";
  var C_SESS = "gw_sess";
  var C_TRAIL = "gw_trail";
  var C_VIS = "gw_vis";
  var PERSIST_DAYS = 180;
  var VISITOR_DAYS = 365;
  var MAX_TRAIL = 8;
  var MAX_TITLE = 60;
  var MAX_PATH = 120;
  var COLLECT_URL = "/analytics/collect";
  var SEARCH = [
    "google.",
    "bing.",
    "yahoo.",
    "baidu.",
    "yandex.",
    "duckduckgo.",
    "ask.",
    "ecosia.",
    "sogou.",
    "so.com",
    "naver.",
    "qwant.",
    "brave.",
    "startpage.",
    "360.cn"
  ];
  var CLICK_IDS = [
    { key: "gclid", platform: "google", medium: "cpc", campaign: "google_cpc" },
    { key: "gbraid", platform: "google", medium: "cpc", campaign: "google_cpc" },
    { key: "wbraid", platform: "google", medium: "cpc", campaign: "google_cpc" },
    { key: "fbclid", platform: "facebook", medium: "cpc", campaign: "facebook_cpc" },
    { key: "ttclid", platform: "tiktok", medium: "cpc", campaign: "tiktok_cpc" },
    { key: "msclkid", platform: "bing", medium: "cpc", campaign: "bing_cpc" }
  ];
  function readCookie(name) {
    var parts = document.cookie ? document.cookie.split("; ") : [];
    for (var i = 0; i < parts.length; i++) {
      var idx = parts[i].indexOf("=");
      if (idx > 0 && parts[i].slice(0, idx) === name) return parts[i].slice(idx + 1);
    }
    return "";
  }
  function writeCookie(name, value, days) {
    var c = name + "=" + value + "; Path=/; SameSite=Lax";
    if (days) c += "; Max-Age=" + days * 24 * 60 * 60;
    if (location.protocol === "https:") c += "; Secure";
    document.cookie = c;
  }
  function parseKV(raw) {
    var out = {};
    if (!raw) return out;
    var s;
    try {
      s = decodeURIComponent(raw);
    } catch (e) {
      return out;
    }
    var parts = s.split("&");
    for (var i = 0; i < parts.length; i++) {
      var idx = parts[i].indexOf("=");
      if (idx > 0) out[parts[i].slice(0, idx)] = parts[i].slice(idx + 1);
    }
    return out;
  }
  function buildKV(obj) {
    var parts = [];
    for (var k in obj) {
      if (!Object.prototype.hasOwnProperty.call(obj, k)) continue;
      var v = obj[k];
      if (v === "" || v === null || v === void 0) continue;
      parts.push(k + "=" + encodeURIComponent(String(v)));
    }
    return parts.join("&");
  }
  function deviceType() {
    var ua = navigator.userAgent || "";
    if (/iPad|Tablet|PlayBook|Silk/i.test(ua)) return "tablet";
    if (/Mobi|Android|iPhone|iPod|Windows Phone/i.test(ua)) return "mobile";
    if (!ua) {
      var w = window.innerWidth || 0;
      if (w && w < 768) return "mobile";
      if (w && w < 1025) return "tablet";
    }
    return "desktop";
  }
  function hostOf(url) {
    try {
      return new URL(url, location.href).hostname.toLowerCase();
    } catch (e) {
      return "";
    }
  }
  function matchDomain(host, list) {
    for (var i = 0; i < list.length; i++) if (host.indexOf(list[i]) >= 0) return list[i];
    return "";
  }
  function nowSec() {
    return Math.floor(Date.now() / 1e3);
  }
  function queryParams() {
    var out = {};
    var q = location.search;
    if (!q || q.length < 2) return out;
    var pairs = q.slice(1).split("&");
    for (var i = 0; i < pairs.length; i++) {
      var idx = pairs[i].indexOf("=");
      if (idx <= 0) continue;
      var k = pairs[i].slice(0, idx).toLowerCase();
      var v = pairs[i].slice(idx + 1);
      try {
        v = decodeURIComponent(v.replace(/\+/g, " "));
      } catch (e) {
      }
      if (!out[k]) out[k] = v;
    }
    return out;
  }
  function detect() {
    var q = queryParams();
    var ref = document.referrer || "";
    var refHost = ref ? hostOf(ref) : "";
    var selfHost = location.hostname.toLowerCase();
    var click = null;
    var i;
    for (i = 0; i < CLICK_IDS.length; i++) {
      if (q[CLICK_IDS[i].key]) {
        click = {
          key: CLICK_IDS[i].key,
          platform: CLICK_IDS[i].platform,
          medium: CLICK_IDS[i].medium,
          campaign: CLICK_IDS[i].campaign,
          value: q[CLICK_IDS[i].key] || ""
        };
        break;
      }
    }
    if (q.utm_source || click) {
      return {
        t: "utm",
        s: q.utm_source || (click ? click.platform : ""),
        m: q.utm_medium || (click ? click.medium : ""),
        c: q.utm_campaign || (click ? click.campaign : ""),
        n: q.utm_content || "",
        k: q.utm_term || "",
        i: q.utm_id || "",
        r: refHost,
        click
      };
    }
    if (refHost && refHost !== selfHost) {
      var isSearch = matchDomain(refHost, SEARCH);
      return {
        t: isSearch ? "organic" : "referral",
        s: refHost,
        m: isSearch ? "organic" : "referral",
        c: "",
        n: "",
        k: "",
        r: refHost
      };
    }
    if (refHost && refHost === selfHost) return null;
    return { t: "typein", s: "(direct)", m: "(none)", c: "", n: "", k: "", r: "" };
  }
  function shouldOverride(candidate, existing, hasSession) {
    if (!existing) return true;
    if (candidate.t === "typein") return false;
    if (candidate.t === "utm" || candidate.t === "organic" || candidate.t === "paid") return true;
    if (candidate.t === "referral") return !hasSession;
    return false;
  }
  function touch() {
    var sess = parseKV(readCookie(C_SESS));
    var hasSession = !!sess.e;
    var pages = parseInt(sess.p || "", 10);
    if (isNaN(pages) || pages < 0) pages = 0;
    pages += 1;
    if (!sess.e) {
      sess.e = location.pathname;
      sess.st = String(nowSec());
    }
    sess.p = String(pages);
    if (!sess.d) sess.d = deviceType();
    sess.sc = screen.width + "x" + screen.height;
    writeCookie(C_SESS, buildKV({ e: sess.e, p: sess.p, st: sess.st, d: sess.d, sc: sess.sc }), 0);
    var vis = parseKV(readCookie(C_VIS));
    var visits = parseInt(vis.n || "", 10);
    if (isNaN(visits) || visits < 0) visits = 0;
    if (!hasSession) visits += 1;
    if (!vis.f) vis.f = String(nowSec());
    writeCookie(C_VIS, buildKV({ n: String(visits), f: vis.f }), VISITOR_DAYS);
    var det = detect();
    if (det) {
      var cur = parseKV(readCookie(C_SRC));
      if (shouldOverride(det, cur, hasSession)) {
        var next = {
          t: det.t,
          s: det.s,
          m: det.m,
          c: det.c,
          n: det.n,
          k: det.k,
          i: det.i,
          r: det.r,
          ts: String(nowSec())
        };
        if (det.click && det.click.value) {
          next["id_" + det.click.key] = det.click.value;
          next.cid = det.click.value;
        }
        writeCookie(C_SRC, buildKV(next), PERSIST_DAYS);
      }
    }
    var first = parseKV(readCookie(C_FIRST));
    if (det) {
      var strong = det.t === "utm" || det.t === "paid" || det.t === "organic";
      var firstWeak = !first.t || first.t === "typein" || first.t === "referral";
      if (!first.t || strong && firstWeak) {
        var f = {
          t: det.t,
          s: det.s,
          m: det.m,
          c: det.c,
          n: det.n,
          k: det.k,
          r: det.r,
          rp: location.pathname,
          ts: String(nowSec())
        };
        if (det.click && det.click.value) f["id_" + det.click.key] = det.click.value;
        writeCookie(C_FIRST, buildKV(f), PERSIST_DAYS);
      }
    }
    var trail = [];
    try {
      trail = JSON.parse(decodeURIComponent(readCookie(C_TRAIL)) || "[]");
      if (!(trail instanceof Array)) trail = [];
    } catch (e) {
      trail = [];
    }
    var path = location.pathname.slice(0, MAX_PATH);
    var title = (document.title || "").slice(0, MAX_TITLE);
    var ts = nowSec();
    var last = trail.length ? trail[trail.length - 1] : null;
    if (last && last.length >= 3 && last[0] === path) {
      last[1] = title;
      last[2] = ts;
    } else {
      trail.push([path, title, ts]);
    }
    while (trail.length > MAX_TRAIL) trail.shift();
    var encoded = "";
    while (trail.length > 0) {
      encoded = encodeURIComponent(JSON.stringify(trail));
      if (encoded.length <= 3500) break;
      trail.shift();
    }
    if (encoded) writeCookie(C_TRAIL, encoded, 0);
  }
  function report() {
    if (!navigator.sendBeacon || typeof URLSearchParams === "undefined") return;
    var cfg = window.__skyTrack;
    if (!cfg || !cfg.projectId) return;
    var sess = parseKV(readCookie(C_SESS));
    var vis = parseKV(readCookie(C_VIS));
    var body = new URLSearchParams();
    body.set("projectId", cfg.projectId);
    body.set("path", location.pathname.slice(0, MAX_PATH));
    body.set("lang", cfg.lang || "");
    body.set("referrer", document.referrer ? hostOf(document.referrer) : "");
    body.set("session", sess.st ? "s" + sess.st : "");
    body.set("visitor", vis.f ? "v" + vis.f + "-" + (vis.n || "") : "");
    navigator.sendBeacon(COLLECT_URL, body);
  }
  try {
    touch();
  } catch (e) {
  }
  try {
    report();
  } catch (e) {
  }
})();
