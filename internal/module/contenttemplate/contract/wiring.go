package contenttemplatecontract

import "go_wp/pkg/wiring"

// 本模块提供给装配期其他模块的能力键。
const CapContentTemplateService wiring.Key = "contenttemplate.ContentTemplateService"

// CapStructureTemplatePort 是构建期的结构模板文档端口
// （值类型 pipeline.StructureTemplatePort）：页面的构建把 header / footer 结构模板
// 解析成文档，实现留在内容模板模块，消费方按此接口取用。
const CapStructureTemplatePort wiring.Key = "contenttemplate.StructureTemplatePort"
