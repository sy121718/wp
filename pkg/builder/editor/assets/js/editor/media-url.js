// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
const URL_SCHEME = /^[a-z][a-z0-9+.-]*:/i;
const ALLOWED_PROTOCOL = /^https?:$/;
const STORAGE_PREFIX = /^\/?storage\//;
const URL_PATH_DELIMITER = /[/?#]/;
const TRAILING_SLASHES = /\/+$/;
const QUERY_OR_HASH = /[?#]/;
const CAPTION_PROP_PATH = /captionsSrc$/i;
const DOCUMENT_EXTENSION = /\.(vtt|srt|pdf|docx?|xlsx?|pptx?|txt|csv|zip)$/;
const VIDEO_EXTENSION = /\.(mp4|webm|mov|m4v|mkv|avi)$/;
const AUDIO_EXTENSION = /\.(mp3|wav|ogg|m4a|flac|aac)$/;
function hasUnsafeURLChars(raw) {
  for (const char of raw) {
    const code = char.codePointAt(0);
    if (char === "\\" || code <= 32 || code === 127) return true;
  }
  return false;
}
function escapesMediaBase(segment) {
  try {
    const decoded = decodeURIComponent(segment);
    return decoded === ".." || decoded === ".";
  } catch {
    return true;
  }
}
function externalMediaURL(raw) {
  const parsed = new URL(raw);
  if (!ALLOWED_PROTOCOL.test(parsed.protocol)) return "";
  if (!parsed.hostname || parsed.username || parsed.password) return "";
  return parsed.href;
}
function relativeMediaURL(relative, baseURL) {
  const base = new URL(baseURL);
  if (!ALLOWED_PROTOCOL.test(base.protocol) || !base.hostname || base.username || base.password) return "";
  if (relative.startsWith("/")) return "";
  if (relative.split(URL_PATH_DELIMITER).some(escapesMediaBase)) return "";
  const baseHref = base.href.replace(TRAILING_SLASHES, "") + "/";
  return new URL(relative, baseHref).href;
}
function normalizeMediaURL(value, baseURL) {
  const raw = String(value ?? "").trim();
  if (!raw) return "";
  if (hasUnsafeURLChars(raw)) return "";
  try {
    const absolute = raw.startsWith("//") ? "https:" + raw : raw;
    if (URL_SCHEME.test(absolute)) return externalMediaURL(absolute);
    return relativeMediaURL(absolute.replace(STORAGE_PREFIX, ""), baseURL);
  } catch {
    return "";
  }
}
function mediaPreviewKind(value, propPath) {
  const name = String(value || "").split(QUERY_OR_HASH)[0].toLowerCase();
  if (CAPTION_PROP_PATH.test(propPath || "")) return "file";
  if (DOCUMENT_EXTENSION.test(name)) return "file";
  if (VIDEO_EXTENSION.test(name)) return "video";
  if (AUDIO_EXTENSION.test(name)) return "audio";
  return "image";
}
export {
  mediaPreviewKind,
  normalizeMediaURL
};
