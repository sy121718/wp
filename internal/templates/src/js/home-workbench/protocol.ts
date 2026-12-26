import { isAnalysisKey } from '../ui/ai-skill';
// HTTP JSON 与 SSE 走各自的 Go 声明。这里只对实际用于渲染和发起操作的字段收窄。
import type { WorkbenchWorkflowStep, TaskResp, WorkbenchBootstrapResp, WorkbenchTurnsResp, SessionEventItem } from '../ui/browser-contracts.generated';
import type { ActionConfirmCardResp, WorkbenchStreamChunk } from '../ui/application-json.generated';

export type ActionCard = Pick<ActionConfirmCardResp, 'actionId' | 'summary' | 'path' | 'method' | 'diffPreview' | 'expiresAt' | 'previewUrl' | 'warnings'>;
export type Summary = Pick<TaskResp, 'id' | 'goal' | 'status' | 'archived'>;
export type EventRow = Pick<SessionEventItem, 'seq' | 'kind' | 'content' | 'meta'>;

function record(value: unknown): value is Record<string, unknown> {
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
        typeof row.status === 'string' && !!row.status && typeof row.archived === 'boolean';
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
        typeof value.source === 'string' && (isAnalysisKey(value.source) || ['overview','orders','analytics','seo','pages','knowledge','reference','screenshot','planner','reviewer','audit_report','strategy_seo','editor','designer','analyst','researcher','quality','supply','marketing','report'].includes(value.source)) &&
        typeof value.status === 'string' && ['running','success','forbidden','skipped','failed','empty'].includes(value.status);
}

export function isChunk(value: Record<string, unknown>): value is Record<string, unknown> & WorkbenchStreamChunk {
    return typeof value.kind === 'string' && optionalText(value.taskId) && optionalText(value.text) &&
        (value.sessionId === undefined || Number.isSafeInteger(value.sessionId)) &&
        (value.kind === 'workflow_step' ? isWorkflowStep(value.workflowStep) : value.workflowStep === undefined) &&
        (value.actionConfirm === undefined || isCard(value.actionConfirm)) &&
        (value.preview === undefined || (record(value.preview) && typeof value.preview.previewUrl === 'string' &&
            optionalText(value.preview.title) && optionalText(value.preview.summary))) &&
        isContext(value.context) && isTelemetry(value.telemetry);
}

export function isTurns(value: unknown, id: string): value is WorkbenchTurnsResp & {task: TaskResp} {
    if (!record(value) || !record(value.task) || value.task.id !== id ||
        typeof value.task.projectId !== 'string' || typeof value.task.siteId !== 'string' ||
        !Number.isSafeInteger(value.sessionId) || value.sessionId !== value.task.sessionId || !isSummary(value.task) ||
        typeof value.canSend !== 'boolean' || !isContext(value.context) || !isTelemetry(value.telemetry)) return false;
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
        (value.skills === undefined || (Array.isArray(value.skills) &&
            value.skills.every(s => record(s) && typeof s.key === 'string' && typeof s.name === 'string'))) &&
        (value.tools === undefined || (Array.isArray(value.tools) &&
            value.tools.every(t => record(t) && typeof t.name === 'string'))) &&
        (value.suggestedPrompts === undefined || (Array.isArray(value.suggestedPrompts) && value.suggestedPrompts.every(s => typeof s === 'string')));
}
