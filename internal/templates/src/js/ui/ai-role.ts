import type { RoleMatch } from './application-json.generated';

export const roles = new Set(['localization','market_us','market_gb','market_jp','market_de','security','privacy','sysops','incident','strategy_seo','editor','marketing','cro','email','analyst','supply','support','designer','accessibility','researcher','quality']);
export function isRoleMatch(value: unknown): value is RoleMatch {
    if (!value || typeof value !== 'object' || Array.isArray(value)) return false;
    const row = value as Record<string, unknown>;
    return (row.plan === undefined || typeof row.plan === 'string' && ['solo','regular','cross','review'].includes(row.plan)) &&
        typeof row.source === 'string' && ['auto','manual','none','disabled','ambiguous'].includes(row.source) &&
        typeof row.reason === 'string' && ['manual','profile','builtin','conflict','excluded','disabled','none'].includes(row.reason) &&
        typeof row.base === 'string' && (!row.base || roles.has(row.base)) && (row.name === undefined || typeof row.name === 'string') &&
        (row.skillKey === undefined || typeof row.skillKey === 'string') && (row.reviewer === undefined || typeof row.reviewer === 'string' && roles.has(row.reviewer));
}
