// 由 go run ./cmd/workbench-contracts 生成；请修改实际 Go JSON 契约。

export interface AutomationCanvasMeta {
    automationId: number;
    name: string;
    description: string;
    triggerType: string;
    triggerParams: Record<string, unknown> | null;
    triggerFrequency: string;
    exitOnReply: boolean;
    entry: string;
    status: string;
    version: number;
    isNew: boolean;
    structureEditable: boolean;
    nodeTypes: Array<AutomationNodeType> | null;
}

export interface AutomationNodeItem {
    key: string;
    type: string;
    params?: Record<string, unknown>;
    next?: string;
    yes?: string;
    no?: string;
    x: number;
    y: number;
}

export interface TemplateEditorMeta {
    tree: Record<string, unknown> | null;
    compiledHtml: string;
    compiledText: string;
}

export interface FabStreamChunk {
    kind: string;
    text?: string;
    answer?: string;
    note?: string;
}

export interface SaveAutomationReq {
    id: number;
    name: string;
    description: string;
    triggerType: string;
    triggerParams: Record<string, unknown> | null;
    triggerFrequency: string;
    exitOnReply: boolean | null;
    definition: unknown;
    operatorId: number;
}

export interface SaveAutomationLayoutReq {
    id: number;
    positions: Record<string, AutomationPosition> | null;
}

export interface SaveTemplateReq {
    templateKey: string;
    locale: string;
    name: string;
    subject: string;
    bodyHtml: string;
    bodyText: string;
    bodyJson: unknown;
    variables: Array<string> | null;
    operatorId: number;
}

export interface CloneReq {
    id: string;
}

export interface BuildReq {
    id: string;
    expectedVersion: number;
    lang: string;
}

export interface PublishReq {
    id: string;
    lang: string;
    allLangs: boolean;
}

export interface SettingsPanelReq {
    document: unknown;
    projectId?: string;
    entityType?: string;
    accessPassword: string;
}

export interface SeoScorePanelReq {
    document: unknown;
    url: string;
}

export interface GlobalPanelReq {
    themeId: string;
    settings: unknown;
}

export interface DiagnosticsReq {
    document: unknown;
}

export interface CreateTransferReq {
    projectId: string;
    fromWarehouseId: string;
    toWarehouseId: string;
    remark: string;
    operatorId: number;
    requestId: string;
    lines: Array<TransferLineReq> | null;
    attachmentIds: Array<number> | null;
}

export interface StockImportCommitReq {
    projectId: string;
    warehouseId: string;
    remark: string;
    rows: Array<StockImportCommitRow> | null;
}

export interface NavigationTranslationsReq {
    action: string;
    project: string;
    lang: string;
    rows: Array<TranslationWriteRow> | null;
}

export interface SaveModelsReq {
    providerId: number;
    version: number;
    models: Array<ModelEntry> | null;
}

export interface ProductUpdateReq {
    id: string;
    projectId: string;
    name: string | null;
    subtitle: string | null;
    description: unknown;
    slug: string | null;
    sku: string | null;
    status: string | null;
    unit: string | null;
    weight: number | null;
    seoTitle: string | null;
    seoDescription: string | null;
    images: Array<string> | null;
    imageAlts: Array<string> | null;
    attributeIds: Array<string> | null;
    categoryIds: Array<string> | null;
    primaryCategoryId: string | null;
    tagIds: Array<string> | null;
    relatedIds: Array<string> | null;
    brandId: string | null;
    extraBlockId: string | null;
    defaultPrice: number | null;
    defaultImage: string | null;
    metadata: unknown;
    clearDefaultPrice: boolean;
    clearWeight: boolean;
}

export interface CreateTagReq {
    projectId: string;
    name: string;
    slug: string;
    kind: string;
    ruleType: string;
    ruleParams: unknown;
    sort: number;
}

export interface UpdateTagReq {
    id: string;
    projectId: string;
    name: string | null;
    slug: string | null;
    kind: string | null;
    ruleType: string | null;
    ruleParams: unknown;
    sort: number | null;
}

export interface CreateCategoryReq {
    projectId: string;
    parentId: string;
    name: string;
    slug: string;
    description: string;
    image: string;
    seoTitle: string;
    seoDescription: string;
    sort: number;
}

export interface UpdateCategoryReq {
    id: string;
    projectId: string;
    parentId: string | null;
    name: string | null;
    slug: string | null;
    description: string | null;
    image: string | null;
    seoTitle: string | null;
    seoDescription: string | null;
    sort: number | null;
}

export interface BulkPricingJSONReq {
    ids: Array<string> | null;
    projectId: string;
    note: string;
    ruleType: string;
    multiplier: string;
    amount: string;
    margin: string;
    rounding: string;
}

export interface SaveVariantListReq {
    productId: string;
    projectId: string;
    warehouseId: string;
    rows: Array<VariantListResp> | null;
}

export interface SetAttributeValuesReq {
    id: string;
    projectId: string;
    values: Array<AttributeValueReq> | null;
}

export interface CreateAttributeReq {
    projectId: string;
    key: string;
    name: string;
    isVariation: boolean | null;
    sort: number;
    values: Array<AttributeValueReq> | null;
}

export interface UpdateAttributeReq {
    id: string;
    projectId: string;
    key: string | null;
    name: string | null;
    isVariation: boolean | null;
    sort: number | null;
}

export interface AutomationNodeType {
    value: string;
    label: string;
    hint: string;
    outlets: Array<string> | null;
    disabled?: boolean;
    disabledReason?: string;
}

export interface AutomationPosition {
    x: number;
    y: number;
}

export interface TransferLineReq {
    stockId: string;
    quantity: number;
}

export interface StockImportCommitRow {
    stockId: string;
    skuCode: string;
    name: string;
    targetQuantity: number;
    createNew: boolean;
}

export interface TranslationWriteRow {
    context: string;
    hash: string;
    target: string;
}

export interface ModelEntry {
    id: string;
    displayName: string;
    contextWindow: number;
    maxOutputTokens: number;
    inputTypes: Array<string> | null;
}

export interface VariantListResp {
    variantId: string;
    skuCode: string;
    optionValues: unknown;
    stocks: Array<VariantStockRowResp> | null;
}

export interface AttributeValueReq {
    id: string;
    key: string;
    label: string;
    sort: number;
    enabled: boolean | null;
}

export interface VariantStockRowResp {
    warehouseId: string;
    stockId: string;
    skuCode: string;
    quantity: number;
    trackQuantity: boolean;
    warehouseCode: string;
    warehouseName: string;
    name: string;
    imageUrl: string;
}
