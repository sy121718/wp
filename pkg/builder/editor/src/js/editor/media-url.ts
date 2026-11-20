// 媒体 URL 只从可信媒体基址补全；外部 HTTP(S) 地址保留原域名。
//
// 本文件是 TypeScript 真源，转译产物为 assets/js/editor/media-url.js。
// 源在 embed 目录外、产物回原位，判据见 docs/frontend-typescript.md。
//
// 每一条正则都承担一条安全判定，因此一律取名而不是内联：改判定时看名字
// 就知道影响哪一条，不必回头逐字符读字符类。

/** RFC 3986 的 scheme 前缀：`https:` / `data:` / `javascript:` 都会命中。 */
const URL_SCHEME = /^[a-z][a-z0-9+.-]*:/i;

/** 唯一放行的协议。data / blob / javascript / file 一律视为不安全。 */
const ALLOWED_PROTOCOL = /^https?:$/;

/** 媒体库逻辑键前缀：`storage/` 或 `/storage/`，补全前要去掉。 */
const STORAGE_PREFIX = /^\/?storage\//;

/** 把相对路径切成段，逐段判越界；查询串与片段的起点也算分隔。 */
const URL_PATH_DELIMITER = /[/?#]/;

/** 基址末尾的斜杠，补全前要去掉，否则会拼出 `//文件名`。 */
const TRAILING_SLASHES = /\/+$/;

/** 查询串与片段起点：取扩展名之前要先截掉。 */
const QUERY_OR_HASH = /[?#]/;

/** 组件的 props 路径以 captionsSrc 结尾时，一律按字幕文件处理。 */
const CAPTION_PROP_PATH = /captionsSrc$/i;

/** 不做媒体预览、按文件卡片展示的类型：字幕、文档、压缩包。 */
const DOCUMENT_EXTENSION = /\.(vtt|srt|pdf|docx?|xlsx?|pptx?|txt|csv|zip)$/;

/** 视频容器。 */
const VIDEO_EXTENSION = /\.(mp4|webm|mov|m4v|mkv|avi)$/;

/** 音频容器。 */
const AUDIO_EXTENSION = /\.(mp3|wav|ogg|m4a|flac|aac)$/;

/** 媒体预览形态：DOM 侧据此决定用 img / video / audio / 文件卡片。 */
export type MediaPreviewKind = 'image' | 'video' | 'audio' | 'file';

/**
 * URL 里不允许出现的字符：反斜杠、控制字符与空白、DEL。
 *
 * 反斜杠 —— 浏览器把它当路径分隔符，`https:\\evil.test` 能绕过同源判断；
 * U+0000–U+0020 与 DEL —— 会被截断解析，或注入到响应头里。
 * 用逐字符判而不是字符类正则，是因为这些码位在源码里不可见，写进字符类没法审。
 */
function hasUnsafeURLChars(raw: string): boolean {
    for (const char of raw) {
        const code = char.codePointAt(0) as number;
        if (char === '\\' || code <= 0x20 || code === 0x7f) return true;
    }
    return false;
}

/**
 * 判断一个路径段是否试图跳出媒体基址。
 *
 * `..` 与 `.` 都算越界：`.` 本身不跳出，但它让解析结果贴着基址边界，
 * 与 `..` 同等对待。百分号编码（`%2e%2e`）先解码再判；解码失败说明编码
 * 本身非法，同样拒绝 —— 浏览器可能按另一种解释去解码它。
 */
function escapesMediaBase(segment: string): boolean {
    try {
        const decoded = decodeURIComponent(segment);
        return decoded === '..' || decoded === '.';
    } catch {
        return true;
    }
}

/** 绝对地址只放行无凭据的 http/https；域名保留原样，不做替换。 */
function externalMediaURL(raw: string): string {
    const parsed = new URL(raw);
    if (!ALLOWED_PROTOCOL.test(parsed.protocol)) return '';
    if (!parsed.hostname || parsed.username || parsed.password) return '';
    return parsed.href;
}

/** 相对路径按可信媒体基址补全；基址本身也必须是无凭据的 http/https。 */
function relativeMediaURL(relative: string, baseURL: string): string {
    const base = new URL(baseURL);
    if (!ALLOWED_PROTOCOL.test(base.protocol) || !base.hostname || base.username || base.password) return '';

    // 带前导斜杠的是站点绝对路径，不属于媒体库逻辑键。
    if (relative.startsWith('/')) return '';
    if (relative.split(URL_PATH_DELIMITER).some(escapesMediaBase)) return '';

    const baseHref = base.href.replace(TRAILING_SLASHES, '') + '/';
    return new URL(relative, baseHref).href;
}

/**
 * 把媒体库返回值归一成可直接放进 img/video 的 URL。
 *
 * 依次判定：空值 → 危险字符 → 绝对地址 → 相对地址。任一判定不过返回空串。
 * 这个函数是外部输入进 DOM 之前的唯一收窄点：宁可少显示一张图，
 * 也不放行一个来历不明的地址。
 */
export function normalizeMediaURL(value: string | null | undefined, baseURL: string): string {
    const raw = String(value ?? '').trim();
    if (!raw) return '';
    if (hasUnsafeURLChars(raw)) return '';

    try {
        // 协议相对地址（`//host/x`）按当前页面的 https 补全。
        const absolute = raw.startsWith('//') ? 'https:' + raw : raw;

        if (URL_SCHEME.test(absolute)) return externalMediaURL(absolute);
        return relativeMediaURL(absolute.replace(STORAGE_PREFIX, ''), baseURL);
    } catch {
        return '';
    }
}

/** 按扩展名判定媒体预览形态；字幕与文档统一归 file。 */
export function mediaPreviewKind(value: string | null | undefined, propPath?: string): MediaPreviewKind {
    // 先截掉查询串与片段，扩展名才在末尾。
    const name = String(value || '').split(QUERY_OR_HASH)[0].toLowerCase();
    if (CAPTION_PROP_PATH.test(propPath || '')) return 'file';
    if (DOCUMENT_EXTENSION.test(name)) return 'file';
    if (VIDEO_EXTENSION.test(name)) return 'video';
    if (AUDIO_EXTENSION.test(name)) return 'audio';
    return 'image';
}
