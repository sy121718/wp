// 由 go run ./cmd/workbench-contracts 生成；请修改实际 Go JSON 契约。

export interface JSONResponse {
    code: number;
    message: string;
    data?: unknown;
}

export interface CartSnapshot {
    shippingProgress?: ShippingProgress;
    couponName: string;
    automaticCoupon: boolean;
    couponDiscount: number;
    membershipDiscount: number;
    canCheckout: boolean;
    items: Array<CartItem | null> | null;
    lineCount: number;
    itemCount: number;
    total: number;
    currency: string;
    ruleDiscount: number;
    freeShipping: boolean;
    payableTotal: number;
    empty: boolean;
}

export interface VisitorOrderListResp {
    pagination: Page;
    list: Array<VisitorOrderResp | null> | null;
    total: number;
}

export interface VisitorOrderDetailResp {
    head: VisitorOrderResp | null;
    items: Array<VisitorOrderItemResp | null> | null;
    logs: Array<VisitorOrderLogResp | null> | null;
}

export interface ReturnableResp {
    canRequest: boolean;
    items: Array<ReturnableItem | null> | null;
    returnableTotal: number;
}

export interface VisitorReturnListResp {
    list: Array<VisitorReturnResp | null> | null;
    total: number;
}

export interface SiteSessionResp {
    authenticated: boolean;
    subject: string;
}

export interface AccountResp {
    userId: number;
    username: string;
    email: string;
    emailVerified: boolean;
    nickname: string;
    displayName: string;
    avatar: string;
    status: number;
    registeredAt: number | null;
    lastLoginTime: number | null;
    lastLoginIp: string;
    lastLoginLocation: string;
    profileLocale: string;
    profileTimezone: string;
    firstName: string;
    lastName: string;
    gender: number;
    birthday: string;
    bio: string;
    website: string;
    country: string;
    province: string;
    city: string;
    address: string;
    postcode: string;
    phone: string;
    company: string;
    theme: string;
    locale: string;
    timezone: string;
    pageSize: number;
    emailNotify: boolean;
    smsNotify: boolean;
    profileVisibility: string;
    showOnline: boolean;
}

export interface SiteDevice {
    id: string;
    userAgent: string;
    ip: string;
    location: string;
    lastActiveAt: number | null;
    createdAt: number | null;
    current: boolean;
}

export interface PublicVariantResp {
    id: string;
    known: boolean;
    enabled: boolean;
    price: number | null;
    available: number | null;
}

export interface PublicCatalogResp {
    pagination: Page;
    items: Array<PublicCatalogItemResp> | null;
    total: number;
    page: number;
    pageSize: number;
}

export interface PublicProductOptionsResp {
    id: string;
    name: string;
    options: Array<PublicProductOptionResp> | null;
    variants: Array<PublicProductVariantOptionResp> | null;
}

export interface PublicSearchData {
    articles: Array<PublicArticleHit> | null;
    products: Array<PublicProductHit> | null;
}

export interface MediaListResp {
    pagination: Page;
    total: number;
    page: number;
    limit: number;
    list: Array<AttachmentResp> | null;
    next_cursor?: string;
}

export interface CategoryTreeNode {
    id: number;
    category_name: string;
    category_code: string;
    parent_id: number;
    sort_order: number;
    children?: Array<CategoryTreeNode>;
}

export interface MediaVariantResp {
    variant_type: string;
    status: string;
    file_path?: string;
    url?: string;
    file_size: number;
    width: number;
    height: number;
    mime_type?: string;
}

export interface ProductResp {
    rating: RatingResp | null;
    id: string;
    projectId: string;
    name: string;
    subtitle: string;
    description: unknown;
    slug: string;
    skuCode: string;
    status: string;
    draftRevision?: string;
    publishedAt: number | null;
    sort: number;
    unit: string;
    weight: number | null;
    seoTitle: string;
    seoDescription: string;
    images: Array<string> | null;
    imageAlts: Array<string> | null;
    attributeIds: Array<string> | null;
    categoryIds: Array<string> | null;
    primaryCategoryId: string;
    tagIds: Array<string> | null;
    relatedIds: Array<string> | null;
    brandId: string;
    extraBlockId: string;
    productType: string;
    skuUnconfigured: boolean;
    availableTotal: number;
    customAttributes: unknown;
    bundleConfig: unknown;
    pageViews?: number;
    visitors?: number;
    defaultPrice: number | null;
    defaultImage: string;
    metadata: unknown;
    priceMin: number;
    priceMax: number;
    variantCount: number;
    variants?: Array<VariantResp | null>;
    attributes?: Array<AttributeResp | null>;
    categories?: Array<CategoryResp | null>;
    brand?: BrandResp;
    tags?: Array<TagResp | null>;
    createdAt: number | null;
    updatedAt: number | null;
    stockState: string;
    stockTotal: number;
    stockUnknown?: boolean;
    stockWarehouses?: Array<ProductWarehouseStockResp | null>;
}

export interface CategoryResp {
    id: string;
    projectId: string;
    parentId: string;
    name: string;
    slug: string;
    description: string;
    image: string;
    seoTitle: string;
    seoDescription: string;
    sort: number;
    depth: number;
    hasChildren?: boolean;
    matched?: boolean;
    children?: Array<CategoryResp | null>;
    createdAt: number | null;
    updatedAt: number | null;
}

export interface TagProductsListResp {
    pagination: Page;
    tagId: string;
    tagName: string;
    total: number;
    page: number;
    pageSize: number;
    items: Array<TagProductResp | null> | null;
}

export interface PreviewVariantResp {
    productId: string;
    mode: string;
    total: number;
    skipped: number;
    removeIndices: Array<number> | null;
    rows: Array<VariantPreviewResp> | null;
}

export interface RuleDomainDetail {
    domain: string;
    domain_label: string;
    table_name: string;
    fields: Array<RuleFieldDef> | null;
}

export interface TransferStockOptionResp {
    stockId: string;
    productId: string;
    productName: string;
    variantLabel: string;
    name: string;
    skuCode: string;
    variantId: string;
    quantity: number;
    reservedQuantity: number;
    availableQuantity: number;
}

export interface NavigationCreateResp {
    id: string;
    title: string;
    path: string;
    kind: string;
    label: string;
}

export interface ArticleSearchItem {
    id: string;
    title: string;
    slug: string;
    updatedAt: number | null;
}

export interface ProductSearchItem {
    id: string;
    sku: string;
    name: string;
    slug: string;
    defaultImage: string;
}

export interface NodePreviewResp {
    html: string;
    css: string;
}

export interface CollectionSchemasResp {
    collections: Array<CollectionSchema> | null;
}

export interface PageResp {
    id: string;
    projectId: string;
    themeId?: string;
    kind: string;
    contentTargetType: string;
    contentTargetId?: string;
    sourceArticleId?: string;
    draftPath: string;
    activePath?: string;
    stagedArtifactId?: string;
    activeArtifactId?: string;
    draftDocument: unknown;
    draftVersion: number;
    documentDigest?: string;
    stale: boolean;
    createdAt: number | null;
    updatedAt: number | null;
    publications?: Array<PagePublicationResp>;
    langStatus?: string;
}

export interface InstanceResp {
    siteId: string;
    publications?: Array<InstancePublicationResp>;
    id: string;
    projectId: string;
    entityType: string;
    entityId: string;
    instanceRole?: string;
    urlPath: string;
    templateId: string;
    renderMode?: string;
    draftVersion: number;
    sourceTemplateVersionId?: string;
    status: string;
    stale: boolean;
    artifactId?: string;
    artifactHash?: string;
    snapshotId?: string;
    document?: unknown;
    updatedAt: string;
}

export interface PreviewInstanceResp {
    html: string;
    entityType: string;
    entityId: string;
    templateId: string;
    templateName: string;
    templateVersionId: string;
    templateVersion: number;
}

export interface CloneResp {
    document: unknown;
}

export interface AutomationItem {
    id: number;
    name: string;
    description: string;
    triggerType: string;
    triggerParams?: Record<string, unknown>;
    definition: unknown;
    entry: string;
    nodes: Array<AutomationNodeItem> | null;
    triggerFrequency: string;
    status: string;
    version: number;
    createTime: string;
}

export interface TemplateItem {
    id: number;
    templateKey: string;
    locale: string;
    name: string;
    subject: string;
    bodyHtml: string;
    bodyText: string;
    bodyJson?: unknown;
    bodyCompiledHtml?: string;
    bodyCompiledText?: string;
    variables: Array<string> | null;
    status: number;
    version: number;
    updateTime: string;
    isSystem: boolean;
}

export interface FabHistoryResp {
    items: Array<DialogueTurn> | null;
}

export interface WorkbenchTurnsResp {
    workflowSteps?: Array<WorkbenchWorkflowStep>;
    canSend: boolean;
    pendingActions?: Array<ActionConfirmCardResp>;
    task: TaskResp | null;
    sessionId: number;
    items: Array<SessionEventItem> | null;
    context?: SessionContextStatusResp;
    telemetry?: SessionTelemetryResp;
}

export interface WorkbenchBootstrapResp {
    experts: Array<WorkbenchExpert> | null;
    providers: Array<WorkbenchProvider> | null;
    defaultProvider: string;
    defaultModel: string;
    tools: Array<WorkbenchToolItem> | null;
    skills: Array<WorkbenchSkillItem> | null;
    projects: Array<WorkbenchProjectItem> | null;
    sites: Array<WorkbenchSiteItem> | null;
    suggestedPrompts?: Array<string>;
    reasoningLevels: Array<string> | null;
    executionModes: Array<string> | null;
}

export interface WorkbenchTargetResp {
    projectId: string;
    projectName: string;
    siteId: string;
    siteName: string;
    readOnly: boolean;
}

export interface TaskListCountsResp {
    running: number;
    waitingConfirm: number;
    waitingInput: number;
    paused: number;
    reconciling: number;
    completed: number;
    failed: number;
    archivedCount: number;
    tasks: Array<TaskResp> | null;
}

export interface AvailableChannel {
    code: string;
    driver: string;
    title: string;
    description: string;
    icon_url: string;
    action_mode: string;
    iframe_js_url?: string;
    client_token?: string;
    sdk_params?: Record<string, string>;
}

export interface AttachmentResp {
    id: string;
    category_id: number | null;
    file_name: string;
    file_size: number;
    file_type: string;
    mime_type: string;
    storage_type: string;
    url: string;
    md5: string;
    extra_info: string;
    create_time: string;
    generation: number;
    duplicate?: boolean;
    variants?: Array<MediaVariantResp>;
}

export interface ShippingProgress {
    net: number;
    threshold: number;
    remaining: number;
    eligible: boolean;
}

export interface CartItem {
    lineId: string;
    selections?: Array<PurchaseSelectionReq>;
    purchase: PurchaseSnapshotResp;
    minimumQuantity: number;
    variantId: string;
    productId: string;
    productName: string;
    variantLabel: string;
    sku: string;
    unitPrice: number;
    quantity: number;
    lineTotal: number;
    hasAvailabilityBound: boolean;
    availabilityBound: number;
    availabilityKnown: boolean;
    available: number | null;
    state: string;
    priceValid: boolean;
    canChangeQuantity: boolean;
    canDelete: boolean;
    maxQuantity: number;
}

export interface Page {
    Total: number;
    Page: number;
    Limit: number;
    Pages: number;
    Start: number;
    End: number;
    HasPagination: boolean;
    HasPrev: boolean;
    HasNext: boolean;
    PrevPage: number;
    NextPage: number;
    window: Array<Item> | null;
}

export interface VisitorOrderResp {
    id: string;
    orderNo: string;
    status: string;
    currency: string;
    subtotal: number;
    discountTotal: number;
    shippingTotal: number;
    taxTotal: number;
    total: number;
    shipName: string;
    shipPhone: string;
    shipProvince: string;
    shipCity: string;
    shipDistrict: string;
    shipAddress: string;
    shipZip: string;
    shipCountry: string;
    paymentMethod: string;
    paymentMethodTitle: string;
    paidAt: number | null;
    completedAt: number | null;
    remark: string;
    cancelReason: string;
    createTime: number | null;
}

export interface VisitorOrderItemResp {
    id: string;
    productName: string;
    variantLabel: string;
    sku: string;
    unitPrice: number;
    quantity: number;
    lineTotal: number;
}

export interface VisitorOrderLogResp {
    fromStatus: string;
    toStatus: string;
    createTime: number | null;
}

export interface ReturnableItem {
    orderItemId: string;
    returnable: number;
    quantity: number;
}

export interface VisitorReturnResp {
    id: string;
    orderId: string;
    orderNo: string;
    returnNo: string;
    status: string;
    reason: string;
    refundAmount: number;
    items: Array<VisitorReturnItemResp | null> | null;
    reviewedAt: number | null;
    receivedAt: number | null;
    refundedAt: number | null;
    createTime: number | null;
}

export interface PublicCatalogItemResp {
    id: string;
    name: string;
    subtitle: string;
    url: string;
    images: Array<string> | null;
    imageAlt: string;
    price: number | null;
    comparePrice: number | null;
    maxPrice: number | null;
    tags: Array<string> | null;
    slug: string;
    unit: string;
    isNew: boolean;
}

export interface PublicProductOptionResp {
    key: string;
    name: string;
    values: Array<PublicProductOptionValueResp> | null;
}

export interface PublicProductVariantOptionResp {
    id: string;
    sku: string;
    options: Record<string, string> | null;
    price: number;
    comparePrice: number | null;
}

export interface PublicArticleHit {
    id: string;
    title: string;
    excerpt: string;
    url: string;
}

export interface PublicProductHit {
    id: string;
    name: string;
    subtitle: string;
    url: string;
}

export interface RatingResp {
    projectId: string;
    productId: string;
    items: Array<RatingItemResp> | null;
    rating: number;
    ratingCount: number;
    hasRating: boolean;
}

export interface VariantResp {
    id: string;
    productId: string;
    skuCode: string;
    barcode: string;
    price: number;
    comparePrice: number | null;
    costPrice: number | null;
    image: string;
    optionValues: unknown;
    skuLines: Array<VariantSKULineResp> | null;
    enabled: boolean;
    sort: number;
    available: number;
    warehouseAvailable: number;
    stockLimit: number | null;
    stockTotal: number;
    createdAt: number | null;
    updatedAt: number | null;
    belowCost: boolean;
}

export interface AttributeResp {
    id: string;
    projectId: string;
    key: string;
    name: string;
    isVariation: boolean;
    sort: number;
    values: Array<AttributeValueResp> | null;
    valueCount: number;
    variationValueCount: number;
    createdAt: number | null;
    updatedAt: number | null;
}

export interface BrandResp {
    id: string;
    projectId: string;
    name: string;
    slug: string;
    logo: string;
    description: string;
    seoTitle: string;
    seoDescription: string;
    sort: number;
    createdAt: number | null;
    updatedAt: number | null;
    matched?: boolean;
}

export interface TagResp {
    id: string;
    projectId: string;
    name: string;
    slug: string;
    kind: string;
    ruleType: string;
    ruleParams: unknown;
    ruleValues: RuleValuesResp;
    recalcAt: number | null;
    productCount: number;
    sort: number;
    products?: Array<TagProductResp | null>;
    createdAt: number | null;
    updatedAt: number | null;
}

export interface ProductWarehouseStockResp {
    warehouseId: string;
    warehouseCode: string;
    warehouseName: string;
    skuCode: string;
    state: string;
    trackQuantity: boolean;
    quantity: number;
    costPrice: number | null;
}

export interface TagProductResp {
    id: string;
    name: string;
    slug: string;
    status: string;
}

export interface VariantPreviewResp {
    variantId: string;
    optionValues: unknown;
    skuCode: string;
}

export interface RuleFieldDef {
    field: string;
    label: string;
    operators: Array<string> | null;
}

export interface CollectionSchema {
    Source: string;
    Label: string;
    LabelKey: string;
    Fields: Array<string> | null;
    Filters: Array<CollectionFilter> | null;
    OrderBy: Array<string> | null;
}

export interface PagePublicationResp {
    lang: string;
    activePath: string;
    artifactId?: string;
    artifactHash?: string;
    publishedAt?: number | null;
}

export interface InstancePublicationResp {
    lang: string;
    activePath: string;
    artifactId?: string;
    artifactHash: string;
}

export interface AutomationNodeItem {
    key: string;
    type: string;
    params?: Record<string, unknown>;
    out: Record<string, string> | null;
    x?: number;
    y?: number;
}

export interface DialogueTurn {
    roleMatch?: RoleMatch;
    role: string;
    text: string;
    reasoning?: string;
    imageLabels?: Array<string>;
}

export interface WorkbenchWorkflowStep {
    runId: string;
    turnSeq: number;
    workflow: string;
    source: string;
    status: string;
}

export interface ActionConfirmCardResp {
    actionId: string;
    method: string;
    path: string;
    summary: string;
    wouldAffectCount?: number;
    warnings?: Array<string>;
    diffPreview?: unknown;
    previewUrl?: string;
    expiresAt?: string;
}

export interface TaskResp {
    id: string;
    sessionId: number;
    ownerId: number;
    projectId: string;
    siteId: string;
    lang: string;
    sourceEntry: string;
    sourceContext: unknown;
    goal: string;
    forbidden: Array<string> | null;
    acceptance: Array<string> | null;
    planVersion: number;
    plan: TaskPlan;
    status: string;
    stopReason: string;
    budget: TaskBudgetConfig;
    usage: TaskUsage;
    activeRunId: string;
    nextSeq: number;
    archived: boolean;
    createTime: string;
    updateTime: string;
}

export interface SessionEventItem {
    seoSuggestion?: WorkbenchSEOSuggestion;
    seq: number;
    kind: string;
    surfaceOp: string;
    replaceFromSeq: number;
    replaceToSeq: number;
    content: string;
    contentTokens: number;
    createTime: number | null;
    meta?: Record<string, unknown>;
}

export interface SessionContextStatusResp {
    sessionId: number;
    providerKey: string;
    model: string;
    contextWindow: number;
    systemToolsTokens: number;
    conversationTokens: number;
    usedTokens: number;
    availableTokens: number;
    usedPct: number;
    compactCount: number;
    canCompact: boolean;
    estimatedSave: number;
    reason?: string;
}

export interface SessionTelemetryResp {
    uncachedTokens: number;
    turns: number;
    toolSteps: number;
    callCount: number;
    totalInputTokens: number;
    totalOutputTokens: number;
    totalTokens: number;
    cachedTokens: number;
    cacheHitPct: number;
    hasCacheStats: boolean;
    tokensPerSec: number;
    totalLatencyMs: number;
    compactCount: number;
}

export interface WorkbenchExpert {
    id: string;
    version: number;
    name: string;
    base: string;
    skillKey?: string;
    reviewer?: string;
}

export interface WorkbenchProvider {
    providerKey: string;
    displayName: string;
    models: Array<WorkbenchModel> | null;
}

export interface WorkbenchToolItem {
    name: string;
    description: string;
}

export interface WorkbenchSkillItem {
    key: string;
    name: string;
    description: string;
    tools?: Array<string>;
}

export interface WorkbenchProjectItem {
    id: string;
    name: string;
}

export interface WorkbenchSiteItem {
    id: string;
    name: string;
}

export interface PurchaseSelectionReq {
    itemId: string;
    variantId: string;
    quantity: number;
}

export interface PurchaseSnapshotResp {
    categoryIds?: Array<string>;
    compositionSource?: string;
    compositionReason?: string;
    compositionOperatorId?: number;
    originalSkuLines?: Array<SKULineReq>;
    manualSkuLines?: Array<SKULineReq>;
    overrideUnitPrice?: number;
    version: number;
    baseUnitPrice: number;
    unitPrice: number;
    ruleId?: string;
    minimumQuantity: number;
    tierMinimumQuantity?: number;
    pricingMode?: string;
    discountPercent?: number;
    extraPrice: number;
    selections?: Array<PurchaseSelectionResp>;
}

export interface Item {
    Gap: boolean;
    Page: number;
    Current: boolean;
}

export interface VisitorReturnItemResp {
    orderItemId: string;
    productName: string;
    variantLabel: string;
    sku: string;
    quantity: number;
    receivedQuantity: number;
    unitPrice: number;
    refundAmount: number;
}

export interface PublicProductOptionValueResp {
    key: string;
    name: string;
}

export interface RatingItemResp {
    id: string;
    productId: string;
    score: number;
    source: string;
    createdAt: number | null;
}

export interface VariantSKULineResp {
    skuCode: string;
    qty: number;
}

export interface AttributeValueResp {
    id: string;
    key: string;
    label: string;
    sort: number;
    enabled: boolean;
}

export interface RuleValuesResp {
    Days: number;
    HasDays: boolean;
    Value: number;
    HasValue: boolean;
    MinPrice: number;
    HasMinPrice: boolean;
    MaxPrice: number;
    HasMaxPrice: boolean;
}

export interface CollectionFilter {
    key: string;
    enum?: Array<string>;
    prefix?: boolean;
}

export interface RoleMatch {
    plan?: string;
    base: string;
    source: string;
    reason: string;
    name?: string;
    skillKey?: string;
    reviewer?: string;
}

export interface TaskPlan {
    version: number;
    summary?: string;
    steps: Array<TaskPlanStep> | null;
    gapMessage?: string;
    missing?: number;
}

export interface TaskBudgetConfig {
    maxDurationSec: number;
    maxModelRounds: number;
    maxToolCalls: number;
    maxCostUsd: number;
    maxIdleTurns: number;
    maxConcurrency: number;
    maxAutoRevision: number;
}

export interface TaskUsage {
    modelRounds: number;
    toolCalls: number;
    knownCostUsd: number;
    unknownCostCount: number;
    idleTurns: number;
    autoRevisions: number;
}

export interface WorkbenchSEOSuggestion {
    reportId: string;
    projectId: string;
    title: string;
    description: string;
}

export interface WorkbenchModel {
    id: string;
    displayName?: string;
    contextWindow?: number;
}

export interface SKULineReq {
    skuCode: string;
    qty: number;
}

export interface PurchaseSelectionResp {
    itemId: string;
    productId: string;
    variantId: string;
    productName: string;
    variantLabel: string;
    sku: string;
    quantity: number;
    unitPrice: number;
    extraPrice: number;
}

export interface TaskPlanStep {
    stepUid: string;
    title: string;
    tool?: string;
    deps?: Array<string>;
    status: string;
}

declare global {
    interface WPBrowserEndpoints {
        "GET /api/content/collections": { method: "GET"; path: "/api/content/collections"; encoding: "none"; input: never; data: CollectionSchemasResp };
        "GET /api/inventory/transfer/stock-options": { method: "GET"; path: "/api/inventory/transfer/stock-options"; encoding: "query"; input: { projectId?: string; warehouseId: string; keyword?: string; limit?: `${bigint}`; }; data: Array<TransferStockOptionResp | null> | null };
        "GET /api/media/category/tree": { method: "GET"; path: "/api/media/category/tree"; encoding: "none"; input: never; data: Array<CategoryTreeNode> | null };
        "GET /api/media/list": { method: "GET"; path: "/api/media/list"; encoding: "query"; input: { page?: `${bigint}`; limit?: `${bigint}`; file_type?: string; category_id?: `${bigint}`; search?: string; uncategorized?: "true" | "false"; cursor?: string; }; data: MediaListResp | null };
        "GET /api/page/detail": { method: "GET"; path: "/api/page/detail"; encoding: "query"; input: { projectId: string; id: string; }; data: PageResp | null };
        "GET /api/page/list": { method: "GET"; path: "/api/page/list"; encoding: "query"; input: { projectId: string; siteId?: string; themeId?: string; lang?: string; state?: string; actionTargetsOnly?: "true" | "false"; keyword?: string; status?: string[]; page?: `${bigint}`; limit?: `${bigint}`; }; data: Array<PageResp> | null };
        "GET /api/presentation/get": { method: "GET"; path: "/api/presentation/get"; encoding: "query"; input: { id: string; projectId?: string; }; data: InstanceResp | null };
        "GET /api/presentation/list": { method: "GET"; path: "/api/presentation/list"; encoding: "query"; input: { lang?: string; actionTargetsOnly?: "true" | "false"; entityType?: string; projectId?: string; siteId?: string; }; data: Array<InstanceResp | null> | null };
        "GET /api/product/category/parents": { method: "GET"; path: "/api/product/category/parents"; encoding: "query"; input: { projectId?: string; project?: string; keyword?: string; variation?: string; page?: `${bigint}`; size?: `${bigint}`; }; data: Array<CategoryResp | null> | null };
        "GET /api/product/tag/products": { method: "GET"; path: "/api/product/tag/products"; encoding: "query"; input: { id: string; projectId?: string; page?: `${bigint}`; size?: `${bigint}`; }; data: TagProductsListResp | null };
        "GET /api/site/checkout/payment-methods": { method: "GET"; path: "/api/site/checkout/payment-methods"; encoding: "query"; input: { giftCard?: "true" | "false"; project: string; currency: string; amount?: `${bigint}`; country?: string; }; data: Array<AvailableChannel> | null };
        "GET /api/site/product/catalog": { method: "GET"; path: "/api/site/product/catalog"; encoding: "query"; input: { q?: string; lang?: string; filter?: string; sort?: string; page?: `${bigint}`; pageSize?: `${bigint}`; }; data: PublicCatalogResp | null };
        "GET /api/site/product/options": { method: "GET"; path: "/api/site/product/options"; encoding: "query"; input: { productId: string; lang?: string; }; data: PublicProductOptionsResp | null };
        "POST /api/block/clone": { method: "POST"; path: "/api/block/clone"; encoding: "json"; input: import('./application-json.generated.d.ts').CloneReq; data: CloneResp | null };
        "POST /api/media/upload": { method: "POST"; path: "/api/media/upload"; encoding: "multipart"; input: { file: File; category_id?: string; }; data: AttachmentResp | null };
        "POST /workbench/article-search": { method: "POST"; path: "/workbench/article-search"; encoding: "json"; input: import('./application-json.generated.d.ts').ArticleSearchReq; data: Array<ArticleSearchItem> | null };
        "POST /workbench/navigation/create": { method: "POST"; path: "/workbench/navigation/create"; encoding: "form"; input: { projectId: string; title: string; path: string; kind: string; }; data: NavigationCreateResp };
        "POST /workbench/preview/node": { method: "POST"; path: "/workbench/preview/node"; encoding: "json"; input: import('./application-json.generated.d.ts').NodePreviewReq; data: NodePreviewResp | null };
        "POST /workbench/product-search": { method: "POST"; path: "/workbench/product-search"; encoding: "json"; input: import('./application-json.generated.d.ts').ProductSearchReq; data: Array<ProductSearchItem> | null };
    }
}
