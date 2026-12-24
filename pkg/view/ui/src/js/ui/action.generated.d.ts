// 由 go run ./cmd/workbench-contracts 生成；请修改实际 Go JSON 契约。

export interface ActionResponse {
    code: number;
    message: string;
    data?: UIMessage;
}

export interface UIMessage {
    fields?: Record<string, string>;
    items?: Array<UIItem>;
}

export interface UIItem {
    id?: string;
    name?: string;
    message: string;
}
