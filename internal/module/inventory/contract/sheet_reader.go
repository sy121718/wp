package inventorycontract

import "context"

// SheetReader 读媒体库里已入库的表格附件内容（Excel / CSV 批量导入用）。
// 实现由启动层注入：文件入库与存储归媒体模块，库存只读内容。
type SheetReader interface {
	ReadSheet(ctx context.Context, projectID string, attachmentID int64) (fileName string, content []byte, err error)
}
