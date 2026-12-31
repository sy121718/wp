// 由 go run ./cmd/workbench-contracts 生成；请修改实际 Go JSON 契约。

export interface CanvasMeta {
    mediaBaseUrl: string;
    businessPresets: Array<BusinessPreset> | null;
    componentActions: Record<string, Array<EditorActionSpec> | null> | null;
    target: EditTarget;
    pageId: string;
    projectId: string;
    siteId?: string;
    draftPath: string;
    blocks: Array<BlockSummary> | null;
    version?: number;
    saveBase?: string;
    themeId?: string;
    themeSettings?: unknown;
    blockName?: string;
    kind?: string;
    returnUrl?: string;
    templateName?: string;
    entityType?: string;
    entityId?: string;
    noEntity?: boolean;
    instanceMode?: boolean;
    renderMode?: string;
    lang?: string;
}

export interface PageJSON {
    editor?: EditorMetadata;
    settings: PageSettings;
    root: Array<NodeJSON | null> | null;
}

export interface NodeJSON {
    id: string;
    type: string;
    props: unknown;
    children: Array<NodeJSON | null> | null;
    actions?: Record<string, ActionTarget>;
    bindings?: Record<string, PropBinding>;
    name?: string;
    hidden: boolean;
    locked: boolean;
}

export interface WorkflowRule {
    id?: string;
    trigger: Trigger;
    when?: CondGroup;
    actions: Array<Action> | null;
    otherwise?: Array<Action>;
    once?: boolean;
    disabled?: boolean;
}

export interface AnimationTrack {
    target?: string;
    device?: string;
    id?: string;
    name?: string;
    preset?: string;
    durationMs: number;
    easing?: string;
    delayMs: number;
    iterations?: string;
    fromX?: string;
    toX?: string;
    staggerMs: number;
    frames?: Array<AnimationFrame>;
    scroll?: AnimationScroll;
}

export interface ControlSchema {
    key: string;
    kind: string;
    label?: string;
    section?: string;
    default?: string;
    min: number;
    max: number;
    step: number;
    maxLen: number;
    numeric?: boolean;
    unit?: string;
    options?: Array<ControlOption>;
    hidden: boolean;
    placeholder?: string;
    help?: string;
    showIf?: Array<ShowIfCondition>;
    dynamicKind?: string;
}

export interface PaletteSpec {
    items: Record<string, PaletteMeta> | null;
}

export interface AlignedRepeaterSpec {
    type: string;
    alignKey: string;
    field: string;
    noun: string;
    label: string;
    addText: string;
    extra?: Array<RepeaterExtra>;
    plain: boolean;
}

export interface BusinessPreset {
    presetKey: string;
    presetVersion: number;
    label: string;
    description?: string;
    category?: string;
    kind?: string;
    entityType?: string;
    templateRole?: string;
}

export interface EditorActionSpec {
    key: string;
    allowedKinds: Array<string> | null;
}

export interface EditTarget {
    type: string;
    save: TargetEndpoint;
    saveBody: TargetSaveBody;
    caps: TargetCapabilities;
}

export interface BlockSummary {
    id: string;
    projectId: string;
    name: string;
    kind: string;
    category: string;
    reuseMode: string;
    presetKey: string | null;
    presetVersion: number | null;
}

export interface EditorMetadata {
    designOrigins?: Record<string, string>;
    sourceThemeId?: string;
    themeTemplateIds?: Array<string>;
    guides?: Record<string, Array<EditorGuide> | null>;
}

export interface PageSettings {
    layout: PageLayout;
    base: BaseStyle;
    theme?: ThemeSettings;
    themeOverride?: ThemeSettings;
    seo: SEO;
    bodyClasses?: Array<string>;
    access?: AccessGuardSettings;
    structure?: StructureBindings;
    structureOverride?: StructureOverride;
    headerBehavior?: HeaderBehavior;
}

export interface ActionTarget {
    kind: string;
    pageId?: string;
    instanceId?: string;
    nodeId?: string;
    partKey?: string;
    url?: string;
    newTab?: boolean;
}

export interface PropBinding {
    field: string;
    entityType?: string;
    entityId?: string;
    before?: string;
    after?: string;
    fallback?: string;
    hideWhenEmpty?: boolean;
}

export interface Trigger {
    type: string;
    target?: string;
    value?: string;
    block?: boolean;
}

export interface CondGroup {
    id?: string;
    match?: string;
    negate?: boolean;
    leaves?: Array<CondLeaf>;
    groups?: Array<CondGroup>;
}

export interface Action {
    id?: string;
    type: string;
    target?: string;
    value?: string;
}

export interface AnimationFrame {
    id?: string;
    offset: number;
    transform?: string;
    opacity?: string;
    filter?: string;
}

export interface AnimationScroll {
    trigger?: string;
    start?: string;
    end?: string;
    scrub: boolean;
    once: boolean;
}

export interface ControlOption {
    value: string;
    label?: string;
}

export interface ShowIfCondition {
    key: string;
    values: Array<string> | null;
}

export interface PaletteMeta {
    motionParts?: Array<string>;
    workflowText?: string;
    workflowSwitch: boolean;
    type: string;
    displayName: string;
    hint: string;
    category: string;
    icon?: string;
    keywords?: Array<string>;
    defaultProps?: Record<string, unknown>;
    requiredEntityTypes?: Array<string>;
}

export interface RepeaterExtra {
    key: string;
    label: string;
    kind?: string;
    options?: Array<RepeaterOption>;
    showWhen?: RepeaterShowWhen;
}

export interface TargetEndpoint {
    path: string;
}

export interface TargetSaveBody {
    idKey: string;
    documentKey: string;
    versionKey?: string;
    pathKey?: string;
    extras?: Record<string, string>;
}

export interface TargetCapabilities {
    publish: boolean;
    build: boolean;
    rollback: boolean;
    history: boolean;
    url: boolean;
}

export interface EditorGuide {
    id: string;
    axis: string;
    position: number;
}

export interface PageLayout {
    mode: string;
    maxWidth?: string;
    mainLandmark: boolean;
    safePadding?: {
        desktop?: string;
        tablet?: string;
        mobile?: string;
    };
}

export interface BaseStyle {
    backgroundColor?: string;
    backgroundImage?: string;
    backgroundFixed: boolean;
}

export interface ThemeSettings {
    schemaVersion: number;
    colors?: ThemeColors;
    typography?: ThemeTypography;
    button?: ThemeButton;
    surface?: ThemeSurface;
    motion?: ThemeMotion;
    images?: ThemeImages;
    mobileToolbar?: ThemeMobileToolbar;
    themeId?: string;
}

export interface SEO {
    title?: string;
    description?: string;
    focusKeyword?: string;
    secondaryKeywords?: Array<string>;
    canonical?: string;
    ogImage?: string;
    intent?: string;
    schemaType?: string;
    productOffer?: ProductOfferLD;
    robotsIndex?: string;
    robotsFollow?: string;
}

export interface AccessGuardSettings {
    type?: string;
    passwordHash?: string;
}

export interface StructureBindings {
    headerTemplateId?: string;
    footerTemplateId?: string;
    slotTemplates?: Record<string, string>;
}

export interface StructureOverride {
    headerTemplateId?: string;
    footerTemplateId?: string;
    announcementTemplateId?: string;
    popupTemplateId?: string;
    headerOverlap?: string;
    headerSticky?: string;
}

export interface HeaderBehavior {
    overlap: boolean;
    stickyMode?: string;
    stickyBg?: string;
    stickyTextColor?: string;
    stickyBlur: boolean;
    stickyShadow: boolean;
    scrollThresholdPx: number;
}

export interface CondLeaf {
    id?: string;
    source: string;
    key?: string;
    op: string;
    value?: string;
    value2?: string;
}

export interface RepeaterOption {
    value: string;
    label?: string;
}

export interface RepeaterShowWhen {
    key: string;
    values: Array<string> | null;
}

export interface ThemeColors {
    primary?: string;
    secondary?: string;
    accent?: string;
    success?: string;
    warning?: string;
    danger?: string;
    text?: string;
    heading?: string;
    background?: string;
    surface?: string;
    border?: string;
    dark?: ThemeColors;
    colorSchemeMode?: string;
}

export interface ThemeTypography {
    heading?: ThemeHeadingStyle;
    body?: ThemeBodyStyle;
    link?: ThemeLinkStyle;
    scale?: string;
    accent?: string;
    customFonts?: Array<ThemeCustomFont>;
}

export interface ThemeButton {
    background?: string;
    color?: string;
    radius?: string;
    fontWeight?: string;
    paddingY?: string;
    paddingX?: string;
    hoverBackground?: string;
    hoverColor?: string;
    borderWidth?: string;
    borderStyle?: string;
    borderColor?: string;
    shadow?: string;
}

export interface ThemeSurface {
    radius?: string;
    borderWidth?: string;
    borderColor?: string;
    shadow?: string;
    density?: string;
}

export interface ThemeMotion {
    profile?: string;
    defaultHover?: string;
    defaultActive?: string;
    transitionDuration?: string;
    easing?: string;
    defaultEntrance?: string;
    viewTransitions?: boolean;
    viewTransitionStyle?: string;
    scrollRevealDefault?: boolean;
    scrollProgress?: string;
}

export interface ThemeImages {
    lazyLoad?: string;
    skeleton?: boolean;
}

export interface ThemeMobileToolbar {
    enabled?: string;
    items?: string;
    custom?: Array<ThemeMobileToolbarItem>;
    showLabels?: string;
    scheme?: string;
    autoHide?: string;
    themeToggle?: string;
}

export interface ProductOfferLD {
    sku?: string;
    price?: string;
    priceCurrency?: string;
    availability?: string;
    ratingValue: number;
    ratingCount: number;
}

export interface ThemeHeadingStyle {
    color?: string;
    fontWeight?: string;
    fontSize?: string;
    spacing?: string;
    fontFamily?: string;
}

export interface ThemeBodyStyle {
    color?: string;
    fontSize?: string;
    lineHeight?: string;
    fontFamily?: string;
}

export interface ThemeLinkStyle {
    color?: string;
    hoverColor?: string;
    underline?: string;
}

export interface ThemeCustomFont {
    family?: string;
    url?: string;
    weight?: string;
    style?: string;
}

export interface ThemeMobileToolbarItem {
    label?: string;
    url?: string;
    icon?: string;
}

export interface MotionChoices {
  activeEffect: "glow" | "pop" | "press" | "ring" | "sink";
  entrance: "anticipate-in" | "back-in-down" | "back-in-left" | "back-in-right" | "back-in-up" | "blur-in" | "bounce-in" | "bounce-in-down" | "bounce-in-left" | "bounce-in-right" | "bounce-in-up" | "fade-in" | "fade-in-bottom-left" | "fade-in-bottom-right" | "fade-in-down" | "fade-in-left" | "fade-in-right" | "fade-in-top-left" | "fade-in-top-right" | "fade-in-up" | "flip-in-x" | "flip-in-y" | "glitch-in" | "jack-in-the-box" | "light-speed-in-left" | "light-speed-in-right" | "mask-in" | "pop-in" | "roll-in" | "rotate-in" | "rotate-in-down-left" | "rotate-in-down-right" | "rotate-in-up-left" | "rotate-in-up-right" | "slide-in-down" | "slide-in-left" | "slide-in-right" | "slide-in-up" | "zoom-in" | "zoom-in-down" | "zoom-in-left" | "zoom-in-out" | "zoom-in-right" | "zoom-in-up";
  entranceEasing: "back-out" | "bouncy" | "circ-in-out" | "circ-out" | "classic" | "quint-in-out" | "soft" | "spring";
  hoverEffect: "border-glow" | "card-glow" | "card-light" | "glow" | "grow" | "hard-lift" | "img-blur" | "img-bright" | "img-flip" | "img-gray" | "img-hue" | "img-rotate" | "img-sepia" | "img-zoom" | "img-zoom-out" | "lift" | "scale" | "shadow" | "shine" | "sink" | "skew" | "straighten" | "text-glow" | "tilt" | "underline" | "wipe-up";
  loopEffect: "blob" | "bounce" | "drift" | "flash" | "float" | "glow" | "head-shake" | "heartbeat" | "jello" | "neon" | "pulse" | "rubber-band" | "shake" | "spin" | "squash" | "swing" | "tada" | "wobble";
  pointerEffect: "light" | "magnet" | "tilt" | "tilt-light";
  scrollStory: "curtain" | "fade" | "parallax" | "rise" | "stage" | "zoom";
}
