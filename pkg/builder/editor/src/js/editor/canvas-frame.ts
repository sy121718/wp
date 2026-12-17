/**
 * editor/canvas-frame.ts — 画布 iframe 的取用入口。
 *
 * 父页（后台编辑器）直接拿 `#wb-canvas` 元素；几何模块同时被桥脚本打包进
 * 画布 iframe（sandbox 不透明源）运行，此时 iframe 内没有 `#wb-canvas` 元素，
 * 由桥脚本注册一个虚拟 frame（contentDocument=document、contentWindow=window）
 * 供同一份几何代码使用。
 */

var virtualCanvasFrame: HTMLIFrameElement | null = null;

/** registerCanvasFrame 由画布桥脚本调用：注册 iframe 内视角的虚拟画布帧。 */
export function registerCanvasFrame(frame: HTMLIFrameElement | null): void {
    virtualCanvasFrame = frame;
}

export function canvasFrameElement(): HTMLIFrameElement | null {
    if (virtualCanvasFrame) return virtualCanvasFrame;
    if (typeof document === 'undefined') return null;
    return document.getElementById('wb-canvas') as HTMLIFrameElement | null;
}
