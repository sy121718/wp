import { roles, isRoleMatch } from '../ui/ai-role';
export { isRoleMatch };
import { isAnalysisKey } from '../ui/ai-skill';
// HTTP JSON 与 SSE 走各自的 Go 声明。这里只对实际用于渲染和发起操作的字段收窄。
import type { WorkbenchWorkflowStep, TaskResp, WorkbenchBootstrapResp, WorkbenchTurnsResp, SessionEventItem } from '../ui/browser-contracts.generated';
import type { ActionConfirmCardResp, WorkbenchStreamChunk, WorkbenchReplicaResp } from '../ui/application-json.generated';

export type ActionCard = Pick<ActionConfirmCardResp, 'actionId' | 'summary' | 'path' | 'method' | 'diffPreview' | 'expiresAt' | 'previewUrl' | 'warnings'>;
export type Summary = Pick<TaskResp, 'id' | 'goal' | 'status' | 'archived'> & Partial<Pick<TaskResp, 'sourceEntry'>>;
export type EventRow = Pick<SessionEventItem, 'seq' | 'kind' | 'content' | 'meta' | 'seoSuggestion'>;

export function record(value: unknown): value is Record<string, unknown> {
    return !!value && typeof value === 'object' && !Array.isArray(value);
}

function optionalText(value: unknown) {
    return value === undefined || typeof value === 'string';
}

export async function responseData(response: Response): Promise<unknown> {
    if (!response.ok || response.redirected || response.headers.get('Content-Type')?.split(';')[0].trim() !== 'application/json') {
        throw new Error('HTTP ' + response.status);
    }
    const body: unknown = await response.json();
    if (!record(body) || body.code !== response.status || !('data' in body)) throw new Error('response');
    return body.data;
}

export function isSummary(row: unknown): row is Summary {
    return record(row) && typeof row.id === 'string' && !!row.id && typeof row.goal === 'string' &&
        typeof row.status === 'string' && !!row.status && typeof row.archived === 'boolean' && optionalText(row.sourceEntry);
}

function isCard(row: unknown): row is ActionCard {
    return record(row) && typeof row.actionId === 'string' && !!row.actionId.trim() &&
        typeof row.method === 'string' && typeof row.path === 'string' && typeof row.summary === 'string' &&
        optionalText(row.expiresAt) && optionalText(row.previewUrl) &&
        (row.warnings === undefined || (Array.isArray(row.warnings) && row.warnings.every(w => typeof w === 'string')));
}

function isContext(value: unknown) {
    return value === undefined || (record(value) && ['contextWindow', 'systemToolsTokens', 'conversationTokens',
        'usedTokens', 'availableTokens', 'usedPct'].every(key => Number.isFinite(value[key])));
}

function isTelemetry(value: unknown) {
    return value === undefined || (record(value) && typeof value.hasCacheStats === 'boolean' &&
        ['turns', 'toolSteps', 'totalTokens', 'tokensPerSec', 'cacheHitPct', 'cachedTokens', 'uncachedTokens'].every(key => Number.isFinite(value[key])));
}

function isWorkflowStep(value: unknown): value is WorkbenchWorkflowStep {
    return record(value) && typeof value.runId === 'string' && !!value.runId &&
        typeof value.turnSeq === 'number' && Number.isSafeInteger(value.turnSeq) && value.turnSeq > 0 &&
        typeof value.workflow === 'string' && ['operations','seo','reference','team','skill'].includes(value.workflow) &&
        typeof value.source === 'string' && (isAnalysisKey(value.source) || ['overview','orders','analytics','seo','seo_research','handoff','inventory','pages','knowledge','reference','screenshot','planner','reviewer','audit_report',...roles,'report'].includes(value.source)) &&
        typeof value.status === 'string' && ['running','success','forbidden','skipped','failed','empty'].includes(value.status);
}

export function isChunk(value: Record<string, unknown>): value is Record<string, unknown> & WorkbenchStreamChunk {
    return typeof value.kind === 'string' && optionalText(value.taskId) && optionalText(value.text) &&
        (value.sessionId === undefined || Number.isSafeInteger(value.sessionId)) &&
        (value.kind === 'role_match' ? isRoleMatch(value.roleMatch) : value.roleMatch === undefined) &&
        (value.kind === 'workflow_step' ? isWorkflowStep(value.workflowStep) : value.workflowStep === undefined) &&
        (value.actionConfirm === undefined || isCard(value.actionConfirm)) &&
        (value.preview === undefined || (record(value.preview) && typeof value.preview.previewUrl === 'string' &&
            optionalText(value.preview.title) && optionalText(value.preview.summary))) &&
        isContext(value.context) && isTelemetry(value.telemetry);
}

export function isTurns(value: unknown, id: string): value is WorkbenchTurnsResp & {task: TaskResp} {
    if (!record(value) || !record(value.task) || value.task.id !== id ||
        typeof value.task.projectId !== 'string' || typeof value.task.siteId !== 'string' ||
        !Number.isSafeInteger(value.sessionId) || value.sessionId !== value.task.sessionId ||
        !isSummary(value.task) || typeof value.canSend !== 'boolean' || !isContext(value.context) || !isTelemetry(value.telemetry)) return false;
    return Array.isArray(value.items) && value.items.every(row => record(row) &&
        (row.seq === undefined || Number.isSafeInteger(row.seq)) &&
        typeof row.kind === 'string' && typeof row.content === 'string' && (row.meta === undefined || record(row.meta))) &&
        (value.workflowSteps === undefined || (Array.isArray(value.workflowSteps) && value.workflowSteps.every(isWorkflowStep))) &&
        (value.pendingActions === undefined || (Array.isArray(value.pendingActions) && value.pendingActions.every(isCard)));
}

export function isBootstrap(value: unknown): value is WorkbenchBootstrapResp {
    if (!record(value) || !Array.isArray(value.providers) ||
        !optionalText(value.defaultProvider) || !optionalText(value.defaultModel)) return false;
    return value.providers.every(provider => record(provider) && typeof provider.providerKey === 'string' &&
        !!provider.providerKey && typeof provider.displayName === 'string' && Array.isArray(provider.models) &&
        provider.models.every(model => record(model) && typeof model.id === 'string' && !!model.id &&
            optionalText(model.displayName) && (model.contextWindow === undefined || Number.isFinite(model.contextWindow)))) &&
        [value.projects, value.sites].every(list => Array.isArray(list) &&
            list.every(p => record(p) && typeof p.id === 'string' && !!p.id && typeof p.name === 'string')) &&
        (value.experts == null || (Array.isArray(value.experts) && value.experts.every(e => record(e) &&
            typeof e.id === 'string' && /^[0-9a-f-]{36}$/i.test(e.id) && typeof e.name === 'string' && !!e.name &&
            typeof e.version === 'number' && Number.isSafeInteger(e.version) && e.version > 0 && typeof e.base === 'string' &&
            roles.has(e.base) && optionalText(e.skillKey) && (e.reviewer === undefined || typeof e.reviewer === 'string' && roles.has(e.reviewer))))) &&
        (value.skills === undefined || (Array.isArray(value.skills) &&
            value.skills.every(s => record(s) && typeof s.key === 'string' && typeof s.name === 'string'))) &&
        (value.tools === undefined || (Array.isArray(value.tools) &&
            value.tools.every(t => record(t) && typeof t.name === 'string'))) &&
        (value.suggestedPrompts === undefined || (Array.isArray(value.suggestedPrompts) && value.suggestedPrompts.every(s => typeof s === 'string')));
}

// 比较图只允许后端编码的 JPEG，不接受远程来源或可执行的 SVG。
function comparison(value: unknown): boolean {
    return record(value) && [value.originalPreview,value.draftPreview].every(src =>
        typeof src === 'string' && /^data:image\/jpeg;base64,[a-zA-Z0-9+/]+=*$/.test(src)) &&
        [value.initialError,value.meanError,value.changedPct].every(n => typeof n === 'number' && n >= 0 && n <= 100);
}
export function isReplica(value: unknown, project: string, site: string): value is WorkbenchReplicaResp &
    {actionConfirm:{diffPreview:{siteId:string;draftPath:string}}} {
    if (!record(value) || !isCard(value.actionConfirm)) return false;
    const card = value.actionConfirm;
    const diff = card.diffPreview;
    return card.method === 'POST' && card.path === '/api/v1/pages' && record(diff) && diff.valid === true &&
        diff.projectId === project && typeof diff.siteId === 'string' && !!diff.siteId && (!site || site === diff.siteId) &&
        typeof diff.draftPath === 'string' && diff.draftPath.startsWith('/') &&
        typeof value.taskId === 'string' && !!value.taskId && typeof value.summary === 'string' &&
        typeof value.sections === 'number' && Number.isSafeInteger(value.sections) && value.sections > 0 &&
        comparison(value.desktop) && comparison(value.mobile) &&
        [value.corrections,value.limitations].every(rows=>rows===null || Array.isArray(rows) && rows.every(row=>typeof row==='string'));
}
