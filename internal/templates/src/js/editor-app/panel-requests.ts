/* editor-app/panel-requests.js — 工作台三块业务面板的 JSON 请求对象。
 *
 * 发送与交换全部交给写基座（ui/write-base.js）：CSRF、HTML 校验、失败区、
 * 迟到响应代数隔离都在那一处。这里只回答「这一跳要提交什么对象」。
 *
 * 面板输入是整份编辑器文档与主题对象 —— 复杂编辑器只提供结构化对象，
 * 不把 JSON stringify 进普通表单字段（internal/templates/CLAUDE.md「写操作」）。
 */
import type { EditorDocument, EditorMeta } from '../../../../../pkg/builder/editor/src/js/editor/contracts.ts';
import type { SettingsPanelReq, SeoScorePanelReq, DiagnosticsReq, GlobalPanelReq } from '../ui/application-json.generated.d.ts';

/** metaOf 消费的元数据子集：只读面板真正使用的字段。 */
type PanelMetaView = Pick<EditorMeta, 'draftPath' | 'siteId' | 'themeId' | 'themeSettings' | 'projectId' | 'entityType' | 'saveBase'>;

/** 把任意值收成按字符串键读取的对象视图；不是对象时返回 null。 */
function recordOf(value: unknown): Record<string, unknown> | null {
    return typeof value === 'object' && value !== null ? (value as Record<string, unknown>) : null;
}

(function (global: Window & typeof globalThis) {
    'use strict';
    var ui = global.WBUI;
    if (!ui || !ui.writeBase) { return; }

    // docOf 以编辑器实例的当前文档为准；测试/驱动环境没有实例时给空文档，
    // 键仍然存在（对象形状不因环境改变）。
    function docOf(): EditorDocument {
        var wb = global.__wb;
        if (!wb || !wb.doc) { return { settings: {}, root: [] }; }
        return wb.doc;
    }

    // metaOf 读编辑器**当前**元数据（主题 id / 主题设置 / 草稿路径）。
    //
    // 以编辑器实例持有的 live meta 为准：保存成功后它会被合回新值，
    // 而 #wb-meta 数据岛是页面加载时的事实、不会再变。重新解析数据岛会让
    // 「保存一次颜色，再打开面板又提交旧值」——两个状态源并存。
    // 没有实例时（驱动环境）才退回数据岛。
    function metaOf(): PanelMetaView {
        var wb = global.__wb;
        if (wb && wb.meta) {
            var live: PanelMetaView = wb.meta;
            return live;
        }
        var doc = global.document;
        var el = doc && doc.getElementById ? doc.getElementById('wb-meta') : null;
        if (!el || !el.textContent) { return {}; }
        var parsed: unknown;
        try { parsed = JSON.parse(el.textContent); } catch (e) { return {}; }
        var view = recordOf(parsed);
        if (!view) { return {}; }
        var draftPath = view['draftPath'];
        var themeId = view['themeId'];
        var themeSettings = recordOf(view['themeSettings']);
        var projectId = view['projectId'];
        var entityType = view['entityType'];
        var saveBase = view['saveBase'];
        return {
            siteId: typeof view['siteId'] === 'string' ? view['siteId'] : undefined,
            draftPath: typeof draftPath === 'string' ? draftPath : undefined,
            themeId: typeof themeId === 'string' ? themeId : undefined,
            themeSettings: themeSettings || undefined,
            projectId: typeof projectId === 'string' ? projectId : undefined,
            entityType: typeof entityType === 'string' ? entityType : undefined,
            saveBase: typeof saveBase === 'string' ? saveBase : undefined,
        };
    }

    // 仅密码表单可提交明文。可见输入通过 form 属性关联，不保留隐藏副本。
    ui.writeBase.registerPayloadBuilder('workbench-settings', function (form) {
        var pwd = form.getAttribute('id') === 'wb-settings-password-form'
            ? new FormData(form).get('wb-access-password') : '';
        var meta = metaOf();
        var projectId = meta.saveBase === 'block' ? '' : (meta.projectId || '');
        return {
            document: docOf(),
            accessPassword: typeof pwd === 'string' ? pwd : '',
            projectId: projectId,
            siteId: projectId ? meta.siteId : undefined,
            themeId: projectId ? meta.themeId : undefined,
            entityType: meta.entityType || '',
        } satisfies SettingsPanelReq;
    });

    ui.writeBase.registerPayloadBuilder('workbench-seo', function () {
        return { document: docOf(), url: metaOf().draftPath || '' } satisfies SeoScorePanelReq;
    });

    // 检查面板只读：提交编辑器当前文档，不携带页面 id / 版本，也不写库。
    // 文档形状与保存、预览完全一致，端点侧直接走 builder.ParsePage。
    ui.writeBase.registerPayloadBuilder('workbench-diagnostics', function () {
        return { document: docOf() } satisfies DiagnosticsReq;
    });

    ui.writeBase.registerPayloadBuilder('workbench-global', function () {
        var meta = metaOf();
        return { siteId: meta.siteId, themeId: meta.themeId || '', projectId: meta.projectId || '', settings: meta.themeSettings || {} } satisfies GlobalPanelReq;
    });

    // 页眉/页脚/公告槽隐藏域随片段下发（服务端事实）；这些字段不参与对象组装，
    // 它们由 wb-global-save 表单按原生表单编码提交。
})(window);
