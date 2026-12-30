// 由 go run ./cmd/workbench-contracts 生成，请修改组件 Go 声明。
// 此文件随源码提交；检查：go run ./cmd/workbench-contracts -check
export const motionChoices = {
    "activeEffect": [
        "glow",
        "pop",
        "press",
        "ring",
        "sink"
    ],
    "entrance": [
        "anticipate-in",
        "back-in-down",
        "back-in-left",
        "back-in-right",
        "back-in-up",
        "blur-in",
        "bounce-in",
        "bounce-in-down",
        "bounce-in-left",
        "bounce-in-right",
        "bounce-in-up",
        "fade-in",
        "fade-in-bottom-left",
        "fade-in-bottom-right",
        "fade-in-down",
        "fade-in-left",
        "fade-in-right",
        "fade-in-top-left",
        "fade-in-top-right",
        "fade-in-up",
        "flip-in-x",
        "flip-in-y",
        "glitch-in",
        "jack-in-the-box",
        "light-speed-in-left",
        "light-speed-in-right",
        "mask-in",
        "pop-in",
        "roll-in",
        "rotate-in",
        "rotate-in-down-left",
        "rotate-in-down-right",
        "rotate-in-up-left",
        "rotate-in-up-right",
        "slide-in-down",
        "slide-in-left",
        "slide-in-right",
        "slide-in-up",
        "zoom-in",
        "zoom-in-down",
        "zoom-in-left",
        "zoom-in-out",
        "zoom-in-right",
        "zoom-in-up"
    ],
    "entranceEasing": [
        "back-out",
        "bouncy",
        "circ-in-out",
        "circ-out",
        "classic",
        "quint-in-out",
        "soft",
        "spring"
    ],
    "hoverEffect": [
        "border-glow",
        "card-glow",
        "card-light",
        "glow",
        "grow",
        "hard-lift",
        "img-blur",
        "img-bright",
        "img-flip",
        "img-gray",
        "img-hue",
        "img-rotate",
        "img-sepia",
        "img-zoom",
        "img-zoom-out",
        "lift",
        "scale",
        "shadow",
        "shine",
        "sink",
        "skew",
        "straighten",
        "text-glow",
        "tilt",
        "underline",
        "wipe-up"
    ],
    "loopEffect": [
        "blob",
        "bounce",
        "drift",
        "flash",
        "float",
        "glow",
        "head-shake",
        "heartbeat",
        "jello",
        "neon",
        "pulse",
        "rubber-band",
        "shake",
        "spin",
        "squash",
        "swing",
        "tada",
        "wobble"
    ],
    "pointerEffect": [
        "light",
        "magnet",
        "tilt",
        "tilt-light"
    ],
    "scrollStory": [
        "curtain",
        "fade",
        "parallax",
        "rise",
        "stage",
        "zoom"
    ]
};

export const alignedRepeaters = {
    "core.accordion": {
        "type": "core.accordion",
        "alignKey": "items",
        "field": "title",
        "noun": "折叠项",
        "label": "标题",
        "addText": "+ 添加折叠项（自动创建内容）",
        "extra": [
            {
                "key": "open",
                "label": "默认展开"
            }
        ],
        "plain": false
    },
    "core.acrylicorbit": {
        "type": "core.acrylicorbit",
        "alignKey": "items",
        "field": "title",
        "noun": "卡片",
        "label": "标题",
        "addText": "+ 添加卡片",
        "extra": [
            {
                "key": "tag",
                "label": "角标标签",
                "kind": "text"
            },
            {
                "key": "metric",
                "label": "突出指标",
                "kind": "text"
            },
            {
                "key": "desc",
                "label": "简介说明",
                "kind": "text"
            }
        ],
        "plain": true
    },
    "core.articleList": {
        "type": "core.articleList",
        "alignKey": "staticItems",
        "field": "title",
        "noun": "文章",
        "label": "标题",
        "addText": "+ 添加文章",
        "extra": [
            {
                "key": "slug",
                "label": "链接 slug",
                "kind": "text"
            },
            {
                "key": "featuredImage",
                "label": "封面图",
                "kind": "media"
            },
            {
                "key": "excerpt",
                "label": "摘要",
                "kind": "text"
            },
            {
                "key": "category",
                "label": "分类",
                "kind": "text"
            },
            {
                "key": "date",
                "label": "日期",
                "kind": "text"
            },
            {
                "key": "author",
                "label": "作者",
                "kind": "text"
            }
        ],
        "plain": true
    },
    "core.avatarstack": {
        "type": "core.avatarstack",
        "alignKey": "items",
        "field": "name",
        "noun": "成员",
        "label": "姓名",
        "addText": "+ 添加成员",
        "extra": [
            {
                "key": "initials",
                "label": "缩写",
                "kind": "text"
            },
            {
                "key": "role",
                "label": "角色/头衔",
                "kind": "text"
            },
            {
                "key": "imageUrl",
                "label": "头像图片",
                "kind": "media"
            }
        ],
        "plain": true
    },
    "core.breadcrumb": {
        "type": "core.breadcrumb",
        "alignKey": "items",
        "field": "label",
        "noun": "层级",
        "label": "层级名称",
        "addText": "+ 手工指定面包屑层级",
        "extra": [
            {
                "key": "url",
                "label": "链接（末项留空表示当前页）",
                "kind": "text"
            }
        ],
        "plain": true
    },
    "core.deckstage": {
        "type": "core.deckstage",
        "alignKey": "items",
        "field": "title",
        "noun": "展台卡片",
        "label": "标题",
        "addText": "+ 添加展台卡片",
        "extra": [
            {
                "key": "subtitle",
                "label": "来源/副标题",
                "kind": "text"
            },
            {
                "key": "category",
                "label": "分类标签",
                "kind": "text"
            },
            {
                "key": "desc",
                "label": "详细描述",
                "kind": "text"
            },
            {
                "key": "cover",
                "label": "封面图",
                "kind": "media"
            },
            {
                "key": "badge",
                "label": "底部徽标",
                "kind": "text"
            },
            {
                "key": "meta",
                "label": "元信息/路径",
                "kind": "text"
            },
            {
                "key": "buttonText",
                "label": "按钮文字",
                "kind": "text"
            },
            {
                "key": "link",
                "label": "跳转链接",
                "kind": "text"
            }
        ],
        "plain": true
    },
    "core.dockmenu": {
        "type": "core.dockmenu",
        "alignKey": "items",
        "field": "label",
        "noun": "图标",
        "label": "名称",
        "addText": "+ 添加图标",
        "extra": [
            {
                "key": "icon",
                "label": "图标",
                "kind": "icon"
            },
            {
                "key": "url",
                "label": "链接，如 /shop",
                "kind": "text"
            }
        ],
        "plain": true
    },
    "core.fabmenu": {
        "type": "core.fabmenu",
        "alignKey": "actions",
        "field": "label",
        "noun": "操作",
        "label": "名称",
        "addText": "+ 添加操作",
        "extra": [
            {
                "key": "kind",
                "label": "点击行为",
                "kind": "select",
                "options": [
                    {
                        "value": "link",
                        "label": "打开链接"
                    },
                    {
                        "value": "call",
                        "label": "拨打电话"
                    },
                    {
                        "value": "email",
                        "label": "发邮件"
                    },
                    {
                        "value": "qr",
                        "label": "显示二维码"
                    },
                    {
                        "value": "top",
                        "label": "回到顶部"
                    }
                ]
            },
            {
                "key": "url",
                "label": "链接，如 /contact",
                "kind": "text",
                "showWhen": {
                    "key": "kind",
                    "values": [
                        "link"
                    ]
                }
            },
            {
                "key": "phone",
                "label": "电话，如 400-000-0000",
                "kind": "text",
                "showWhen": {
                    "key": "kind",
                    "values": [
                        "call"
                    ]
                }
            },
            {
                "key": "email",
                "label": "邮箱，如 hi@example.com",
                "kind": "text",
                "showWhen": {
                    "key": "kind",
                    "values": [
                        "email"
                    ]
                }
            },
            {
                "key": "image",
                "label": "二维码图片",
                "kind": "media",
                "showWhen": {
                    "key": "kind",
                    "values": [
                        "qr"
                    ]
                }
            },
            {
                "key": "icon",
                "label": "图标",
                "kind": "icon"
            }
        ],
        "plain": true
    },
    "core.filterchips": {
        "type": "core.filterchips",
        "alignKey": "items",
        "field": "label",
        "noun": "标签",
        "label": "名称",
        "addText": "+ 添加标签",
        "extra": [
            {
                "key": "value",
                "label": "提交值",
                "kind": "text"
            },
            {
                "key": "active",
                "label": "默认选中"
            }
        ],
        "plain": true
    },
    "core.flowmenu": {
        "type": "core.flowmenu",
        "alignKey": "items",
        "field": "label",
        "noun": "菜单项",
        "label": "文字",
        "addText": "+ 添加菜单项",
        "extra": [
            {
                "key": "url",
                "label": "链接，如 /about",
                "kind": "text"
            },
            {
                "key": "previewImage",
                "label": "悬停预览图（可选）",
                "kind": "text"
            }
        ],
        "plain": true
    },
    "core.genevapager": {
        "type": "core.genevapager",
        "alignKey": "items",
        "field": "title",
        "noun": "页卡",
        "label": "标题",
        "addText": "+ 添加页卡",
        "extra": [
            {
                "key": "subtitle",
                "label": "副标题",
                "kind": "text"
            },
            {
                "key": "metric",
                "label": "右上角标值",
                "kind": "text"
            },
            {
                "key": "desc",
                "label": "说明正文",
                "kind": "text"
            }
        ],
        "plain": true
    },
    "core.glassmetrics": {
        "type": "core.glassmetrics",
        "alignKey": "items",
        "field": "title",
        "noun": "指标卡",
        "label": "标题",
        "addText": "+ 添加指标卡",
        "extra": [
            {
                "key": "value",
                "label": "数值",
                "kind": "text"
            },
            {
                "key": "delta",
                "label": "变化量",
                "kind": "text"
            },
            {
                "key": "tone",
                "label": "趋势色",
                "kind": "select",
                "options": [
                    {
                        "value": "up",
                        "label": "上升"
                    },
                    {
                        "value": "down",
                        "label": "下降"
                    },
                    {
                        "value": "neutral",
                        "label": "中性"
                    }
                ]
            },
            {
                "key": "caption",
                "label": "补充说明",
                "kind": "text"
            }
        ],
        "plain": true
    },
    "core.hamburger": {
        "type": "core.hamburger",
        "alignKey": "items",
        "field": "label",
        "noun": "菜单项",
        "label": "名称",
        "addText": "+ 添加菜单项",
        "extra": [
            {
                "key": "url",
                "label": "链接，如 /about",
                "kind": "text"
            }
        ],
        "plain": true
    },
    "core.multicard": {
        "type": "core.multicard",
        "alignKey": "cards",
        "field": "label",
        "noun": "卡片",
        "label": "标题",
        "addText": "+ 添加卡片",
        "extra": [
            {
                "key": "desc",
                "label": "描述",
                "kind": "text"
            },
            {
                "key": "value",
                "label": "提交值",
                "kind": "text"
            },
            {
                "key": "category",
                "label": "筛选分类",
                "kind": "text"
            },
            {
                "key": "checked",
                "label": "默认选中"
            }
        ],
        "plain": true
    },
    "core.pricingtoggle": {
        "type": "core.pricingtoggle",
        "alignKey": "plans",
        "field": "name",
        "noun": "套餐",
        "label": "套餐名称",
        "addText": "+ 添加定价套餐",
        "extra": [
            {
                "key": "desc",
                "label": "套餐简介",
                "kind": "text"
            },
            {
                "key": "monthlyPrice",
                "label": "月付价格",
                "kind": "text"
            },
            {
                "key": "yearlyPrice",
                "label": "年付价格",
                "kind": "text"
            },
            {
                "key": "features",
                "label": "权益清单(换行或分号分隔)",
                "kind": "text"
            },
            {
                "key": "ctaText",
                "label": "按钮文案",
                "kind": "text"
            },
            {
                "key": "ctaUrl",
                "label": "按钮链接",
                "kind": "url"
            },
            {
                "key": "badge",
                "label": "套餐角标",
                "kind": "text"
            },
            {
                "key": "featured",
                "label": "主推高亮"
            }
        ],
        "plain": true
    },
    "core.productBrands": {
        "type": "core.productBrands",
        "alignKey": "items",
        "field": "name",
        "noun": "品牌",
        "label": "品牌名称",
        "addText": "+ 添加示例品牌",
        "extra": [
            {
                "key": "slug",
                "label": "链接标识(Slug)",
                "kind": "text"
            },
            {
                "key": "logo",
                "label": "品牌 Logo",
                "kind": "media"
            }
        ],
        "plain": true
    },
    "core.productCategories": {
        "type": "core.productCategories",
        "alignKey": "items",
        "field": "name",
        "noun": "商品分类",
        "label": "分类名称",
        "addText": "+ 添加示例分类",
        "extra": [
            {
                "key": "slug",
                "label": "链接标识(Slug)",
                "kind": "text"
            },
            {
                "key": "image",
                "label": "封面图",
                "kind": "media"
            },
            {
                "key": "description",
                "label": "简介",
                "kind": "text"
            },
            {
                "key": "count",
                "label": "商品数",
                "kind": "number"
            },
            {
                "key": "subcats",
                "label": "子分类(名称:slug 逗号分隔)",
                "kind": "text"
            }
        ],
        "plain": true
    },
    "core.productGallery": {
        "type": "core.productGallery",
        "alignKey": "demoImages",
        "field": "alt",
        "noun": "图片",
        "label": "说明",
        "addText": "+ 添加画廊图片",
        "extra": [
            {
                "key": "url",
                "label": "图片",
                "kind": "media"
            }
        ],
        "plain": true
    },
    "core.productHotspot": {
        "type": "core.productHotspot",
        "alignKey": "spots",
        "field": "title",
        "noun": "热区锚点",
        "label": "商品名称",
        "addText": "+ 添加场景热区商品",
        "extra": [
            {
                "key": "x",
                "label": "横向坐标(%)",
                "kind": "number"
            },
            {
                "key": "y",
                "label": "纵向坐标(%)",
                "kind": "number"
            },
            {
                "key": "price",
                "label": "售价",
                "kind": "text"
            },
            {
                "key": "badge",
                "label": "角标",
                "kind": "text"
            },
            {
                "key": "image",
                "label": "缩略图",
                "kind": "media"
            },
            {
                "key": "url",
                "label": "商品链接",
                "kind": "url"
            }
        ],
        "plain": true
    },
    "core.productList": {
        "type": "core.productList",
        "alignKey": "staticItems",
        "field": "title",
        "noun": "商品",
        "label": "标题",
        "addText": "+ 添加商品",
        "extra": [
            {
                "key": "image",
                "label": "主图",
                "kind": "media"
            },
            {
                "key": "hoverImage",
                "label": "悬停第二图",
                "kind": "media"
            },
            {
                "key": "imageAlt",
                "label": "主图说明",
                "kind": "text"
            },
            {
                "key": "subtitle",
                "label": "商品摘要",
                "kind": "text"
            },
            {
                "key": "brand",
                "label": "品牌",
                "kind": "text"
            },
            {
                "key": "price",
                "label": "价格",
                "kind": "text"
            },
            {
                "key": "comparePrice",
                "label": "划线价",
                "kind": "text"
            },
            {
                "key": "tags",
                "label": "标签（逗号分隔）",
                "kind": "text"
            },
            {
                "key": "link",
                "label": "链接",
                "kind": "url"
            }
        ],
        "plain": true
    },
    "core.productSpecs": {
        "type": "core.productSpecs",
        "alignKey": "specs",
        "field": "name",
        "noun": "参数",
        "label": "参数名",
        "addText": "+ 添加规格参数",
        "extra": [
            {
                "key": "value",
                "label": "参数值",
                "kind": "text"
            },
            {
                "key": "group",
                "label": "所属分组",
                "kind": "text"
            }
        ],
        "plain": true
    },
    "core.productTabs": {
        "type": "core.productTabs",
        "alignKey": "tabs",
        "field": "title",
        "noun": "商品页签",
        "label": "页签名称",
        "addText": "+ 添加商品页签",
        "extra": [
            {
                "key": "categoryId",
                "label": "分类ID/Slug(留空全店)",
                "kind": "text"
            },
            {
                "key": "order",
                "label": "排序方式",
                "kind": "select",
                "options": [
                    {
                        "value": "newest",
                        "label": "最新上架"
                    },
                    {
                        "value": "price_asc",
                        "label": "价格从低到高"
                    },
                    {
                        "value": "price_desc",
                        "label": "价格从高到低"
                    }
                ]
            },
            {
                "key": "limit",
                "label": "展示条数",
                "kind": "number"
            }
        ],
        "plain": true
    },
    "core.productplan": {
        "type": "core.productplan",
        "alignKey": "items",
        "field": "slug",
        "noun": "预选商品",
        "label": "商品网址别名",
        "addText": "+ 添加商品",
        "extra": [
            {
                "key": "options",
                "label": "规格键值（如 size=m\u0026color=blue）",
                "kind": "text"
            }
        ],
        "plain": true
    },
    "core.reaction": {
        "type": "core.reaction",
        "alignKey": "items",
        "field": "label",
        "noun": "表情项",
        "label": "名称",
        "addText": "+ 添加表情",
        "extra": [
            {
                "key": "emoji",
                "label": "表情符号",
                "kind": "text"
            },
            {
                "key": "count",
                "label": "初始计数",
                "kind": "number"
            }
        ],
        "plain": true
    },
    "core.sidebarcollapse": {
        "type": "core.sidebarcollapse",
        "alignKey": "items",
        "field": "label",
        "noun": "菜单项",
        "label": "名称",
        "addText": "+ 添加菜单项",
        "extra": [
            {
                "key": "icon",
                "label": "图标",
                "kind": "icon"
            },
            {
                "key": "url",
                "label": "链接，如 /docs",
                "kind": "text"
            },
            {
                "key": "active",
                "label": "当前项"
            }
        ],
        "plain": true
    },
    "core.spacefit": {
        "type": "core.spacefit",
        "alignKey": "items",
        "field": "label",
        "noun": "规格",
        "label": "规格名称",
        "addText": "+ 添加规格",
        "extra": [
            {
                "key": "width",
                "label": "宽度或直径 (cm)",
                "kind": "text"
            },
            {
                "key": "depth",
                "label": "深度 (cm)，圆形留空",
                "kind": "text"
            },
            {
                "key": "url",
                "label": "详情链接",
                "kind": "text"
            },
            {
                "key": "linkText",
                "label": "链接文字",
                "kind": "text"
            },
            {
                "key": "options",
                "label": "商品规格，如 size=m",
                "kind": "text"
            }
        ],
        "plain": true
    },
    "core.stepmeter": {
        "type": "core.stepmeter",
        "alignKey": "steps",
        "field": "label",
        "noun": "步骤",
        "label": "步骤名",
        "addText": "+ 添加步骤",
        "extra": [
            {
                "key": "value",
                "label": "累计读数",
                "kind": "number"
            },
            {
                "key": "desc",
                "label": "操作说明",
                "kind": "text"
            },
            {
                "key": "fill",
                "label": "本步填充颜色",
                "kind": "color"
            }
        ],
        "plain": true
    },
    "core.stepper": {
        "type": "core.stepper",
        "alignKey": "steps",
        "field": "label",
        "noun": "步骤",
        "label": "步骤名",
        "addText": "+ 添加步骤",
        "extra": [
            {
                "key": "desc",
                "label": "步骤说明",
                "kind": "text"
            }
        ],
        "plain": true
    },
    "core.tabs": {
        "type": "core.tabs",
        "alignKey": "tabs",
        "field": "label",
        "noun": "页签",
        "label": "标签",
        "addText": "+ 添加页签（自动创建面板）",
        "extra": [
            {
                "key": "icon",
                "label": "前缀图标",
                "kind": "icon"
            }
        ],
        "plain": false
    },
    "core.timeline": {
        "type": "core.timeline",
        "alignKey": "items",
        "field": "title",
        "noun": "节点",
        "label": "标题",
        "addText": "+ 添加时间节点",
        "extra": [
            {
                "key": "tag",
                "label": "时间/序号",
                "kind": "text"
            },
            {
                "key": "desc",
                "label": "简述",
                "kind": "text"
            },
            {
                "key": "color",
                "label": "光环色",
                "kind": "color"
            },
            {
                "key": "badges",
                "label": "特性标签",
                "kind": "text"
            },
            {
                "key": "linkText",
                "label": "按钮文案",
                "kind": "text"
            },
            {
                "key": "linkUrl",
                "label": "链接地址",
                "kind": "url"
            },
            {
                "key": "icon",
                "label": "图标",
                "kind": "icon"
            },
            {
                "key": "image",
                "label": "配图",
                "kind": "media"
            }
        ],
        "plain": true
    }
};

export const paletteSpec = {
    "items": {
        "core.accordion": {
            "motionParts": [
                "title"
            ],
            "workflowSwitch": true,
            "type": "core.accordion",
            "displayName": "手风琴",
            "hint": "折叠展开",
            "category": "basic",
            "defaultProps": {
                "items": [
                    {
                        "open": true,
                        "title": "折叠项一"
                    }
                ]
            }
        },
        "core.acrylicorbit": {
            "motionParts": [
                "badge",
                "text",
                "title",
                "value"
            ],
            "workflowSwitch": true,
            "type": "core.acrylicorbit",
            "displayName": "亚克力环形卡",
            "hint": "半透明 3D 环形轨道聚焦卡",
            "category": "marketing",
            "icon": "component",
            "keywords": [
                "亚克力",
                "环形",
                "轨道",
                "3D",
                "卡片",
                "acrylic",
                "orbit"
            ],
            "defaultProps": {
                "blur": 14,
                "items": [
                    {
                        "desc": "本地状态即时响应，后台失败自动带弹簧回弹重试。",
                        "metric": "0ms",
                        "tag": "01",
                        "title": "全链路实时状态"
                    },
                    {
                        "desc": "磨砂折射与景深层次自动排列，点击侧卡平滑旋入正前焦点。",
                        "metric": "3D Orbit",
                        "tag": "02",
                        "title": "亚克力景深层级"
                    },
                    {
                        "desc": "全令牌化变量叠加双重渐变描边，静态发布亦维持高对比可读。",
                        "metric": "100%",
                        "tag": "03",
                        "title": "无主题安全兜底"
                    },
                    {
                        "desc": "支持方向键漫游切换及减弱动效直达切换，键盘路径全程可感。",
                        "metric": "Keyboard",
                        "tag": "04",
                        "title": "完整无障碍焦点"
                    }
                ]
            }
        },
        "core.addToCart": {
            "workflowSwitch": false,
            "type": "core.addToCart",
            "displayName": "加购按钮",
            "hint": "加入购物车（价格与库存由服务校验）",
            "category": "basic",
            "defaultProps": {
                "label": "加入购物车",
                "showQuantity": false
            },
            "requiredEntityTypes": [
                "product"
            ]
        },
        "core.announcementbar": {
            "motionParts": [
                "text"
            ],
            "workflowSwitch": false,
            "type": "core.announcementbar",
            "displayName": "公告条",
            "hint": "顶部促销/通知条",
            "category": "basic",
            "defaultProps": {
                "height": 36,
                "marquee": false,
                "speed": 20,
                "text": "限时优惠，全场包邮"
            }
        },
        "core.arcgallery": {
            "motionParts": [
                "caption",
                "image"
            ],
            "workflowSwitch": true,
            "type": "core.arcgallery",
            "displayName": "弧面画廊",
            "hint": "卡片弧形排布，可拖动吸附",
            "category": "basic",
            "defaultProps": {
                "arcSpan": "120deg",
                "aspectRatio": "4:3",
                "autoplay": 0,
                "cardRadius": "12px",
                "cardWidth": "260px",
                "gap": "16px",
                "items": [
                    {
                        "alt": "作品图 1",
                        "caption": "第一件作品",
                        "url": "/static/img/arc-sample-1.svg"
                    },
                    {
                        "alt": "作品图 2",
                        "url": "/static/img/arc-sample-2.svg"
                    },
                    {
                        "alt": "作品图 3",
                        "url": "/static/img/arc-sample-3.svg"
                    },
                    {
                        "alt": "作品图 4",
                        "url": "/static/img/arc-sample-4.svg"
                    },
                    {
                        "alt": "作品图 5",
                        "url": "/static/img/arc-sample-5.svg"
                    }
                ],
                "radius": "1100px"
            }
        },
        "core.articleContent": {
            "workflowSwitch": false,
            "type": "core.articleContent",
            "displayName": "文章正文",
            "hint": "富文本深度排版容器，内置标题锚点间距、代码块与引用样式及顶部阅读进度条",
            "category": "basic",
            "defaultProps": {
                "dataMode": "static",
                "demoBody": "\u003ch2 id=\"sec-1\"\u003e核心结构与排版节奏\u003c/h2\u003e\u003cp\u003e长文阅读体验首先取决于舒适的行宽、清晰的标题层级与可扫描的段落间距。良好的排版能让复杂观点自然流动。\u003c/p\u003e\u003cblockquote\u003e优秀的内容排版，是把注意力完完整整还给文字本身。\u003c/blockquote\u003e\u003ch2 id=\"sec-2\"\u003e实践要点\u003c/h2\u003e\u003cp\u003e在多端适配上，正文图片自动收口到容器宽度内，表格与代码区块支持横向平滑滚动。\u003c/p\u003e",
                "dropCap": false,
                "showReadingBar": true
            }
        },
        "core.articleList": {
            "motionParts": [
                "button",
                "image",
                "item",
                "text",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.articleList",
            "displayName": "文章列表",
            "hint": "显示后台已发布文章，也可手填卡片",
            "category": "basic",
            "defaultProps": {
                "arrowPosition": "inside",
                "arrowStyle": "solid",
                "collectionLimit": 6,
                "collectionSource": "content:article",
                "columns": "3",
                "dataMode": "collection",
                "display": "grid",
                "effect": "slide",
                "imageSize": "large",
                "pageSize": 9,
                "perViewDesktop": 3,
                "showArrows": true,
                "showDots": true,
                "showExcerpt": "on",
                "showImage": "on",
                "showMeta": "on",
                "slidesToScroll": 1,
                "staticItems": [],
                "titleTag": "h3"
            }
        },
        "core.articleTags": {
            "motionParts": [
                "label"
            ],
            "workflowSwitch": false,
            "type": "core.articleTags",
            "displayName": "文章标签与分享栏",
            "hint": "文章底部关键词标签胶囊组与零追踪社交分享/一键复制按钮",
            "category": "basic",
            "defaultProps": {
                "dataMode": "static",
                "demoTags": "设计系统,性能优化,响应式架构",
                "showCopyLink": true,
                "showShare": true,
                "tagsLabel": "标签："
            }
        },
        "core.articleToc": {
            "motionParts": [
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.articleToc",
            "displayName": "文章目录",
            "hint": "自动解析正文 H2-H4 锚点，支持吸顶、Scroll-Spy 高亮与移动端折叠",
            "category": "basic",
            "defaultProps": {
                "dataMode": "static",
                "demoItems": "引言：为什么需要信息层次\n视觉留白与阅读节奏\n响应式断点的工程实现\n总结与落地建议",
                "heading": "文章目录",
                "maxDepth": 3,
                "sticky": true
            }
        },
        "core.audio": {
            "motionParts": [
                "badge",
                "image",
                "subtitle",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.audio",
            "displayName": "音频播放器",
            "hint": "支持极简播放条与黑胶电台卡片双形态",
            "category": "media",
            "icon": "component",
            "keywords": [
                "音频",
                "音乐",
                "播客",
                "电台",
                "黑胶",
                "audio",
                "radio",
                "vinyl",
                "music"
            ],
            "defaultProps": {
                "loop": true,
                "subtitle": "CITY POP / LO-FI",
                "title": "Midnight Radio",
                "variant": "vinyl"
            }
        },
        "core.avatarstack": {
            "motionParts": [
                "caption",
                "image"
            ],
            "workflowSwitch": false,
            "type": "core.avatarstack",
            "displayName": "头像堆叠",
            "hint": "悬停展开波浪头像组",
            "category": "content",
            "icon": "component",
            "keywords": [
                "头像",
                "堆叠",
                "团队",
                "成员",
                "avatar",
                "stack",
                "team"
            ],
            "defaultProps": {
                "align": "center",
                "caption": "8 人正在查看",
                "extraCount": 5,
                "items": [
                    {
                        "initials": "L",
                        "name": "林晓",
                        "role": "交互设计"
                    },
                    {
                        "initials": "C",
                        "name": "陈默",
                        "role": "架构前端"
                    },
                    {
                        "initials": "Z",
                        "name": "周然",
                        "role": "动效工程"
                    }
                ],
                "showLiveDot": true,
                "size": "md"
            }
        },
        "core.badge": {
            "workflowSwitch": false,
            "type": "core.badge",
            "displayName": "徽章 / 角标",
            "hint": "文本胶囊、状态圆点或数字计数角标",
            "category": "basic",
            "defaultProps": {
                "text": "新品",
                "variant": "solid"
            }
        },
        "core.balancepoll": {
            "motionParts": [
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.balancepoll",
            "displayName": "天平投票",
            "hint": "双选项动态天平投票",
            "category": "marketing",
            "icon": "component",
            "keywords": [
                "天平",
                "投票",
                "PK",
                "对比",
                "balance",
                "poll",
                "vote"
            ],
            "defaultProps": {
                "leftLabel": "极简克制",
                "leftVotes": 58,
                "question": "你更偏爱哪一种交互节奏？",
                "rightLabel": "灵动弹性",
                "rightVotes": 42
            }
        },
        "core.barlist": {
            "motionParts": [
                "label",
                "title",
                "value"
            ],
            "workflowSwitch": false,
            "type": "core.barlist",
            "displayName": "条形分布图",
            "hint": "水平条形排行或分段占比条",
            "category": "basic",
            "defaultProps": {
                "items": [
                    {
                        "label": "自然搜索",
                        "value": 540
                    },
                    {
                        "label": "直接访问",
                        "value": 280
                    },
                    {
                        "label": "外部推荐",
                        "value": 180
                    }
                ],
                "mode": "bars",
                "showPercent": true,
                "title": "访问来源分布"
            }
        },
        "core.bottomsheet": {
            "motionParts": [
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.bottomsheet",
            "displayName": "底部弹出",
            "hint": "自由容器底部上滑面板",
            "category": "basic",
            "defaultProps": {
                "content": "这里放面板内容：可直接拖入表单、筛选条件或按钮组。",
                "overlay": true,
                "title": "面板标题",
                "trigger": "打开底部面板"
            }
        },
        "core.brandlogo": {
            "motionParts": [
                "subtitle",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.brandlogo",
            "displayName": "品牌标识",
            "hint": "图片或文字字标 + 链接",
            "category": "basic",
            "defaultProps": {
                "href": "/",
                "mode": "text",
                "text": "品牌名称"
            }
        },
        "core.breadcrumb": {
            "motionParts": [
                "text"
            ],
            "workflowSwitch": false,
            "type": "core.breadcrumb",
            "displayName": "面包屑",
            "hint": "当前页层级（自动按路径派生或手工指定）",
            "category": "basic"
        },
        "core.button": {
            "motionParts": [
                "icon",
                "text"
            ],
            "workflowText": "button",
            "workflowSwitch": false,
            "type": "core.button",
            "displayName": "按钮",
            "hint": "行动按钮",
            "category": "basic",
            "defaultProps": {
                "action": "internal",
                "text": "了解更多",
                "value": "/"
            }
        },
        "core.card": {
            "motionParts": [
                "badge",
                "button",
                "image",
                "text",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.card",
            "displayName": "卡片",
            "hint": "多向图文卡片",
            "category": "basic",
            "defaultProps": {
                "buttonLink": "/",
                "label": "了解更多",
                "text": "卡片正文内容。",
                "title": "卡片标题"
            }
        },
        "core.cardstack": {
            "workflowSwitch": true,
            "type": "core.cardstack",
            "displayName": "卡片堆叠",
            "hint": "悬停扇形/直排 · 滚动堆叠",
            "category": "basic",
            "defaultProps": {
                "count": 9,
                "hueStep": 50,
                "shape": "fan",
                "spreadAngle": 5,
                "spreadDistance": 120,
                "trigger": "hover"
            }
        },
        "core.cartIcon": {
            "motionParts": [
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.cartIcon",
            "displayName": "购物车图标",
            "hint": "页头购物车入口（下拉 / 抽屉 / 弹窗 / 悬停）",
            "category": "basic",
            "defaultProps": {
                "align": "right",
                "drawerSide": "right",
                "icon": "shopping-cart",
                "label": "购物车",
                "mode": "dropdown",
                "showCount": true,
                "showLabel": false
            }
        },
        "core.catalogExplorer": {
            "motionParts": [
                "image",
                "price",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.catalogExplorer",
            "displayName": "商城多维筛选目录",
            "hint": "集成分类/品牌/价格/特惠筛选、已选条件清除条、排序与 2/3/4/列表视图切换",
            "category": "basic",
            "defaultProps": {
                "currency": "¥",
                "dataMode": "static",
                "defaultCols": "3",
                "filterPos": "sidebar",
                "heading": "全部精选商品",
                "showPriceFilter": true,
                "showSaleOnly": true
            }
        },
        "core.checkoutForm": {
            "motionParts": [
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.checkoutForm",
            "displayName": "结算表单",
            "hint": "购物车结算：字段来自订单契约，标签与顺序可配",
            "category": "basic",
            "defaultProps": {
                "collectBilling": false,
                "fields": [
                    {
                        "key": "email"
                    },
                    {
                        "key": "name"
                    },
                    {
                        "key": "phone"
                    },
                    {
                        "key": "country"
                    },
                    {
                        "key": "province"
                    },
                    {
                        "key": "city"
                    },
                    {
                        "key": "district"
                    },
                    {
                        "key": "address"
                    },
                    {
                        "key": "zip"
                    },
                    {
                        "key": "remark"
                    },
                    {
                        "key": "billName"
                    },
                    {
                        "key": "billPhone"
                    },
                    {
                        "key": "billCountry"
                    },
                    {
                        "key": "billProvince"
                    },
                    {
                        "key": "billCity"
                    },
                    {
                        "key": "billDistrict"
                    },
                    {
                        "key": "billAddress"
                    },
                    {
                        "key": "billZip"
                    }
                ],
                "submitLabel": "提交订单"
            }
        },
        "core.collectionLoop": {
            "motionParts": [
                "item"
            ],
            "workflowSwitch": false,
            "type": "core.collectionLoop",
            "displayName": "集合循环",
            "hint": "按数据集合逐项复刻子节点（商品列表 / 文章列表 / 图片墙）",
            "category": "basic",
            "defaultProps": {
                "columns": 3,
                "emptyMode": "text",
                "limit": 6
            }
        },
        "core.compareimage": {
            "workflowSwitch": false,
            "type": "core.compareimage",
            "displayName": "前后对比",
            "hint": "拖动比较两张图",
            "category": "basic",
            "defaultProps": {
                "afterSrc": "/static/img/compare-after.svg",
                "beforeSrc": "/static/img/compare-before.svg",
                "height": "420px",
                "initialPos": 50
            }
        },
        "core.container": {
            "workflowSwitch": false,
            "type": "core.container",
            "displayName": "容器",
            "hint": "布局容器",
            "category": "basic",
            "defaultProps": {
                "advanced": {
                    "padding": {
                        "desktop": {
                            "bottom": "32px",
                            "left": "32px",
                            "right": "32px",
                            "top": "32px"
                        }
                    }
                },
                "layout": {
                    "engine": "flex",
                    "flex": {
                        "direction": {
                            "desktop": "column"
                        },
                        "gap": {
                            "desktop": "16px"
                        }
                    }
                },
                "tag": "section"
            }
        },
        "core.cookiebanner": {
            "motionParts": [
                "text"
            ],
            "workflowSwitch": false,
            "type": "core.cookiebanner",
            "displayName": "Cookie 提示",
            "hint": "同意浮层与本地持久化",
            "category": "basic",
            "defaultProps": {
                "acceptText": "接受",
                "persist": true,
                "position": "bottom",
                "rejectText": "拒绝",
                "storageKey": "sky-cookie-consent",
                "text": "我们使用 Cookie 改善您的浏览体验。"
            }
        },
        "core.countdown": {
            "motionParts": [
                "label",
                "value"
            ],
            "workflowSwitch": false,
            "type": "core.countdown",
            "displayName": "倒计时",
            "hint": "营销倒计时",
            "category": "basic",
            "defaultProps": {
                "showDays": true,
                "targetDate": "2030-01-01 00:00:00"
            }
        },
        "core.counter": {
            "motionParts": [
                "value"
            ],
            "workflowSwitch": false,
            "type": "core.counter",
            "displayName": "计数器",
            "hint": "数字统计",
            "category": "basic",
            "defaultProps": {
                "end": 100,
                "start": 0,
                "suffix": "+"
            }
        },
        "core.datalist": {
            "motionParts": [
                "label",
                "title",
                "value"
            ],
            "workflowSwitch": false,
            "type": "core.datalist",
            "displayName": "详情键值表",
            "hint": "参数规格与结构化键值清单",
            "category": "basic",
            "defaultProps": {
                "dividers": true,
                "items": [
                    {
                        "label": "主体材质",
                        "text": "航空级铝合金"
                    },
                    {
                        "label": "防护等级",
                        "text": "IP68"
                    },
                    {
                        "highlight": true,
                        "label": "质保周期",
                        "text": "3 年质保"
                    }
                ],
                "layout": "horizontal",
                "title": "产品参数"
            }
        },
        "core.deckstage": {
            "motionParts": [
                "badge",
                "image",
                "subtitle",
                "title"
            ],
            "workflowSwitch": true,
            "type": "core.deckstage",
            "displayName": "叠卡展台",
            "hint": "左叠卡切换 + 右侧详情展台",
            "category": "marketing",
            "icon": "component",
            "keywords": [
                "叠卡",
                "展台",
                "卡片",
                "切换",
                "详情",
                "deck",
                "stage",
                "showcase"
            ],
            "defaultProps": {
                "cardRatio": "3:4",
                "detailStyle": "card",
                "items": [
                    {
                        "badge": "STUDIO",
                        "buttonText": "Open",
                        "category": "Video",
                        "cover": "/static/img/arc-sample-1.svg",
                        "desc": "把四段光影剪成五秒成片，点击封面进入时间线编排。",
                        "link": "#remotion",
                        "meta": "plugins/video/remotion",
                        "subtitle": "plugins/video",
                        "title": "Remotion for Studio"
                    },
                    {
                        "badge": "WEBGL",
                        "buttonText": "Open",
                        "category": "3D",
                        "cover": "/static/img/arc-sample-2.svg",
                        "desc": "实时调校材质折射与光斑层级，导出轻量 CSS/WebGL 预设。",
                        "link": "#orbit",
                        "meta": "plugins/3d/orbit-shader",
                        "subtitle": "plugins/3d",
                        "title": "Orbit Shader Lab"
                    },
                    {
                        "badge": "MOTION",
                        "buttonText": "Open",
                        "category": "Motion",
                        "cover": "/static/img/arc-sample-3.svg",
                        "desc": "阻尼弹簧物理曲线驱动叠卡位移，支持拖动、滚轮与键盘联动。",
                        "link": "#spring",
                        "meta": "plugins/motion/spring-deck",
                        "subtitle": "plugins/motion",
                        "title": "Spring Deck Engine"
                    },
                    {
                        "badge": "AUDIO",
                        "buttonText": "Open",
                        "category": "Sound",
                        "cover": "/static/img/arc-sample-4.svg",
                        "desc": "按节拍吸附关键帧，自动匹配转场时长与微交互反馈声。",
                        "link": "#wave",
                        "meta": "plugins/sound/waveform-cut",
                        "subtitle": "plugins/sound",
                        "title": "Waveform Cut"
                    },
                    {
                        "badge": "SHIP",
                        "buttonText": "Open",
                        "category": "Video",
                        "cover": "/static/img/arc-sample-5.svg",
                        "desc": "一键编译为确定性静态 HTML/CSS/按需增强脚本，零冗余打包。",
                        "link": "#ship",
                        "meta": "plugins/ship/static-canvas",
                        "subtitle": "plugins/ship",
                        "title": "Static Canvas Ship"
                    }
                ],
                "loop": false,
                "showArrows": true,
                "showCounter": true,
                "showFilter": true
            }
        },
        "core.dialog": {
            "motionParts": [
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.dialog",
            "displayName": "对话框",
            "hint": "自由容器弹窗+外部唤起",
            "category": "basic",
            "defaultProps": {
                "closeText": "关闭",
                "content": "这里放对话框正文，也可直接向内部拖入表单、图片或按钮组。",
                "overlay": true,
                "role": "dialog",
                "title": "对话框标题",
                "trigger": "打开对话框",
                "visible": false
            }
        },
        "core.distanceboard": {
            "workflowSwitch": false,
            "type": "core.distanceboard",
            "displayName": "双点测距板",
            "hint": "移动两个点并比较到参考点的距离",
            "category": "marketing",
            "icon": "component",
            "defaultProps": {
                "center": "中心",
                "difference": "相差",
                "equal": "左右等距",
                "hint": "拖动标记或用方向键移动",
                "left": "L",
                "leftLabel": "左测量点",
                "reset": "恢复对称 ↺",
                "right": "R",
                "rightLabel": "右测量点",
                "span": 240,
                "title": "俯视图",
                "unit": "cm"
            }
        },
        "core.ditherbg": {
            "motionParts": [
                "caption"
            ],
            "workflowSwitch": false,
            "type": "core.ditherbg",
            "displayName": "像素氛围背景",
            "hint": "5 种预设动态背景（Dither / ASCII 双风格）",
            "category": "media",
            "icon": "component",
            "keywords": [
                "背景",
                "氛围",
                "像素",
                "抖色",
                "字符画",
                "棱柱",
                "等高线",
                "区块",
                "飞翼",
                "dither",
                "ascii",
                "canvas"
            ],
            "defaultProps": {
                "caption": "",
                "density": "balanced",
                "minHeight": "md",
                "preset": "orbit",
                "showToggle": false,
                "speed": "calm",
                "style": "dither",
                "subline": "",
                "tone": "auto"
            }
        },
        "core.divider": {
            "workflowSwitch": false,
            "type": "core.divider",
            "displayName": "分隔线",
            "hint": "内容分隔",
            "category": "basic",
            "defaultProps": {
                "style": "solid",
                "weight": "1px"
            }
        },
        "core.dockmenu": {
            "motionParts": [
                "icon",
                "label"
            ],
            "workflowSwitch": false,
            "type": "core.dockmenu",
            "displayName": "Dock 放大菜单",
            "hint": "光标邻近图标放大",
            "category": "basic",
            "defaultProps": {
                "items": [
                    {
                        "icon": "house",
                        "label": "首页",
                        "url": "/"
                    },
                    {
                        "icon": "shopping-bag",
                        "label": "商品",
                        "url": "/shop"
                    },
                    {
                        "icon": "newspaper",
                        "label": "文章",
                        "url": "/blog"
                    },
                    {
                        "icon": "mail",
                        "label": "联系",
                        "url": "/contact"
                    }
                ],
                "magnify": 1.6,
                "size": "56px"
            }
        },
        "core.entityComments": {
            "motionParts": [
                "title",
                "value"
            ],
            "workflowSwitch": false,
            "type": "core.entityComments",
            "displayName": "访客评论区",
            "hint": "对接 /api/site/comments 访客评论流与发表表单，支持嵌套回复与审核提示",
            "category": "basic",
            "defaultProps": {
                "dataMode": "static",
                "heading": "读者评价与讨论",
                "loginUrl": "/login",
                "pageSize": 10,
                "placeholder": "写下你的想法、问题或真实使用体验..."
            }
        },
        "core.entityExtraSlot": {
            "workflowSwitch": false,
            "type": "core.entityExtraSlot",
            "displayName": "单品附加区块槽位",
            "hint": "自动渲染当前商品或文章挂载的附加全局区块",
            "category": "basic"
        },
        "core.fabmenu": {
            "workflowSwitch": false,
            "type": "core.fabmenu",
            "displayName": "浮动菜单",
            "hint": "FAB 展开子操作",
            "category": "basic",
            "defaultProps": {
                "actions": [
                    {
                        "icon": "message-circle",
                        "kind": "link",
                        "label": "在线咨询",
                        "url": "/contact"
                    },
                    {
                        "icon": "qr-code",
                        "image": "/static/img/qr-sample.svg",
                        "kind": "qr",
                        "label": "关注我们"
                    },
                    {
                        "icon": "arrow-up",
                        "kind": "top",
                        "label": "回到顶部"
                    }
                ],
                "mainLabel": "快捷入口"
            }
        },
        "core.faq": {
            "motionParts": [
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.faq",
            "displayName": "常见问题",
            "hint": "问答折叠",
            "category": "basic",
            "defaultProps": {
                "items": [
                    {
                        "answer": "这里是回答内容。",
                        "open": true,
                        "question": "常见问题一？"
                    },
                    {
                        "answer": "这里是回答内容。",
                        "question": "常见问题二？"
                    }
                ]
            }
        },
        "core.filterchips": {
            "workflowSwitch": true,
            "type": "core.filterchips",
            "displayName": "筛选标签",
            "hint": "多选筛选胶囊",
            "category": "basic",
            "defaultProps": {
                "items": [
                    {
                        "label": "全部"
                    },
                    {
                        "label": "新品"
                    },
                    {
                        "label": "热卖"
                    }
                ]
            }
        },
        "core.flowmenu": {
            "motionParts": [
                "label"
            ],
            "workflowSwitch": false,
            "type": "core.flowmenu",
            "displayName": "流动菜单",
            "hint": "大字导航行，色带滑入",
            "category": "basic",
            "defaultProps": {
                "accentColor": "var(--sky-c-primary, #2563eb)",
                "fontSize": "clamp(1.5rem, 3.2vw, 2.5rem)",
                "hoverScrollOnly": true,
                "items": [
                    {
                        "label": "首页",
                        "url": "/"
                    },
                    {
                        "label": "产品",
                        "url": "/shop"
                    },
                    {
                        "label": "关于我们",
                        "url": "/about"
                    },
                    {
                        "label": "联系我们",
                        "url": "/contact"
                    }
                ],
                "scrollSpeed": 10
            }
        },
        "core.form": {
            "workflowSwitch": false,
            "type": "core.form",
            "displayName": "表单",
            "hint": "联系/订阅表单，提交进入站点表单记录",
            "category": "basic",
            "defaultProps": {
                "fields": [
                    {
                        "label": "姓名",
                        "maxLength": 50,
                        "name": "name",
                        "required": true,
                        "type": "text"
                    },
                    {
                        "label": "邮箱",
                        "name": "email",
                        "required": true,
                        "type": "email"
                    },
                    {
                        "label": "留言",
                        "name": "message",
                        "type": "textarea"
                    }
                ],
                "submitLabel": "提交"
            }
        },
        "core.gallery": {
            "workflowSwitch": false,
            "type": "core.gallery",
            "displayName": "图集",
            "hint": "图片网格 / 轮播",
            "category": "basic",
            "defaultProps": {
                "aspectRatio": "16:9",
                "grid": {
                    "columns": {
                        "desktop": 3
                    }
                },
                "items": [
                    {
                        "alt": "图集占位图",
                        "url": "https://placehold.co/1200x800/png"
                    }
                ],
                "mode": "grid",
                "objectFit": "cover",
                "radius": "8px"
            }
        },
        "core.genevapager": {
            "motionParts": [
                "subtitle",
                "text",
                "title",
                "value"
            ],
            "workflowSwitch": true,
            "type": "core.genevapager",
            "displayName": "槽轮翻页",
            "hint": "马耳他十字机构创意翻页卡",
            "category": "marketing",
            "icon": "component",
            "keywords": [
                "槽轮",
                "翻页",
                "分页",
                "轮播",
                "geneva",
                "pager"
            ],
            "defaultProps": {
                "autoplayMs": 0,
                "items": [
                    {
                        "desc": "打断继承速度、帧率无关子步进与异常 dt 钳制，告别机械线性缓动。",
                        "metric": "240Hz",
                        "subtitle": "机制 01",
                        "title": "阻尼物理内核"
                    },
                    {
                        "desc": "编译器识别页面特征，仅内联实际用到的行为与样式片段，拒绝全量打包。",
                        "metric": "0ms JS",
                        "subtitle": "机制 02",
                        "title": "确定性静产构建"
                    },
                    {
                        "desc": "亮暗模式与自定义品牌色全链路联动，无主题静态导出也保有完备兜底。",
                        "metric": "Tokens",
                        "subtitle": "机制 03",
                        "title": "主题令牌穿透"
                    },
                    {
                        "desc": "所有交互组件均支持方向键切换、语义聚焦环及 prefers-reduced-motion 直达终态。",
                        "metric": "A11y",
                        "subtitle": "机制 04",
                        "title": "键盘与减动效"
                    }
                ]
            }
        },
        "core.glassmetrics": {
            "motionParts": [
                "caption",
                "title",
                "value"
            ],
            "workflowSwitch": false,
            "type": "core.glassmetrics",
            "displayName": "流体玻璃指标卡",
            "hint": "指针光影与磨砂玻璃数据卡",
            "category": "marketing",
            "icon": "component",
            "keywords": [
                "玻璃",
                "磨砂",
                "指标",
                "数据卡",
                "glass",
                "metrics",
                "kpi"
            ],
            "defaultProps": {
                "blur": 16,
                "columns": 3,
                "items": [
                    {
                        "caption": "较上季度显著优化",
                        "delta": "-34%",
                        "title": "首屏交互响应",
                        "tone": "up",
                        "value": "18ms"
                    },
                    {
                        "caption": "边缘节点直接返回",
                        "delta": "+1.8%",
                        "title": "静态产物命中",
                        "tone": "up",
                        "value": "99.94%"
                    },
                    {
                        "caption": "仅合成层变换",
                        "delta": "零抖动",
                        "title": "动效稳定帧率",
                        "tone": "neutral",
                        "value": "60 fps"
                    }
                ]
            }
        },
        "core.hamburger": {
            "workflowSwitch": false,
            "type": "core.hamburger",
            "displayName": "汉堡菜单",
            "hint": "三横线展开菜单",
            "category": "basic",
            "defaultProps": {
                "items": [
                    {
                        "label": "首页",
                        "url": "/"
                    },
                    {
                        "label": "商品",
                        "url": "/shop"
                    },
                    {
                        "label": "关于",
                        "url": "/about"
                    }
                ]
            }
        },
        "core.heading": {
            "motionParts": [
                "subtitle",
                "title"
            ],
            "workflowText": "heading",
            "workflowSwitch": false,
            "type": "core.heading",
            "displayName": "标题",
            "hint": "文字标题",
            "category": "basic",
            "defaultProps": {
                "tag": "h2",
                "text": "新标题"
            }
        },
        "core.icon": {
            "workflowSwitch": false,
            "type": "core.icon",
            "displayName": "图标",
            "hint": "通用 SVG 图标",
            "category": "basic",
            "defaultProps": {
                "advanced": {
                    "height": {
                        "desktop": "24px"
                    },
                    "width": {
                        "desktop": "24px"
                    }
                },
                "iconName": "star"
            }
        },
        "core.image": {
            "motionParts": [
                "image"
            ],
            "workflowSwitch": false,
            "type": "core.image",
            "displayName": "图片",
            "hint": "外部图片",
            "category": "basic",
            "defaultProps": {
                "advanced": {
                    "width": {
                        "desktop": "100%"
                    }
                },
                "alt": "图片占位符",
                "objectFit": "cover",
                "src": {
                    "desktop": "https://placehold.co/1200x800/png"
                }
            }
        },
        "core.imagecarousel": {
            "motionParts": [
                "caption",
                "image",
                "title"
            ],
            "workflowSwitch": true,
            "type": "core.imagecarousel",
            "displayName": "图片轮播",
            "hint": "多图滑动（标题/链接）",
            "category": "basic",
            "defaultProps": {
                "aspectRatio": "16:9",
                "autoplay": 0,
                "captionAlign": "left",
                "captionMode": "overlay",
                "effect": "slide",
                "items": [
                    {
                        "alt": "轮播图 1",
                        "subtitle": "一句话副标题",
                        "title": "第一张标题",
                        "url": "https://placehold.co/1600x900/png?text=1"
                    },
                    {
                        "alt": "轮播图 2",
                        "title": "第二张标题",
                        "url": "https://placehold.co/1600x900/png?text=2"
                    },
                    {
                        "alt": "轮播图 3",
                        "title": "第三张标题",
                        "url": "https://placehold.co/1600x900/png?text=3"
                    }
                ],
                "objectFit": "cover",
                "overlayColor": "rgba(0,0,0,0.55)",
                "perView": {
                    "desktop": 1
                },
                "showArrows": true,
                "showDots": true,
                "slidesToScroll": 1
            }
        },
        "core.imagelens": {
            "workflowSwitch": false,
            "type": "core.imagelens",
            "displayName": "图片放大镜",
            "hint": "用触摸、指针或方向键查看局部细节",
            "category": "marketing",
            "icon": "component",
            "defaultProps": {
                "hint": "轻点、移动或按方向键查看细节",
                "src": "/static/img/compare-after.svg",
                "zoom": 250
            }
        },
        "core.infobox": {
            "motionParts": [
                "icon",
                "subtitle",
                "text"
            ],
            "workflowSwitch": false,
            "type": "core.infobox",
            "displayName": "信息框",
            "hint": "图标+标题+文本",
            "category": "basic",
            "defaultProps": {
                "align": "center",
                "icon": "shield",
                "text": "一句话描述你的服务或卖点。",
                "title": "信息框标题"
            }
        },
        "core.infoboxcarousel": {
            "motionParts": [
                "button",
                "icon",
                "subtitle",
                "text",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.infoboxcarousel",
            "displayName": "信息框轮播",
            "hint": "多张信息卡横向滑动",
            "category": "basic",
            "defaultProps": {
                "gap": 24,
                "items": [
                    {
                        "buttonText": "了解详情",
                        "content": "从需求梳理到上线复盘，每个环节都有专人对接。",
                        "iconText": "01.",
                        "link": "/about",
                        "subtitle": "服务流程",
                        "title": "全程陪跑",
                        "visualType": "number"
                    },
                    {
                        "content": "标准模板加组件化拼装，常规页面按天交付。",
                        "image": "/static/img/arc-sample-1.svg",
                        "subtitle": "交付节奏",
                        "title": "快速交付",
                        "visualType": "icon"
                    },
                    {
                        "buttonText": "开始搭建",
                        "content": "画布上直接改文字，改完即发布，不必等开发排期。",
                        "image": "/static/img/arc-sample-2.svg",
                        "link": "/start",
                        "overlay": 35,
                        "subtitle": "编辑体验",
                        "title": "随手可改",
                        "visualType": "background"
                    }
                ],
                "perView": 3,
                "showArrows": true,
                "showDots": true
            }
        },
        "core.interactivepad": {
            "motionParts": [
                "caption",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.interactivepad",
            "displayName": "物理互动画板",
            "hint": "7 种指针与触控物理微互动装置",
            "category": "marketing",
            "icon": "component",
            "keywords": [
                "物理",
                "互动",
                "磁吸",
                "涟漪",
                "琴弦",
                "时钟",
                "黑胶",
                "波面",
                "WebGL",
                "3D",
                "interactive",
                "physics",
                "vinyl"
            ],
            "defaultProps": {
                "hint": "移动鼠标或点击触碰画板体验反馈",
                "title": "物理微互动实验台",
                "variant": "magnet"
            }
        },
        "core.languages": {
            "workflowSwitch": false,
            "type": "core.languages",
            "displayName": "语言切换",
            "hint": "多语言站点切换链接",
            "category": "basic",
            "defaultProps": {
                "gap": "16px",
                "orientation": "horizontal"
            }
        },
        "core.layerexplorer": {
            "workflowSwitch": false,
            "type": "core.layerexplorer",
            "displayName": "分层拆解图",
            "hint": "拖动滑块观察四层结构，可替换透明部件图",
            "category": "marketing",
            "icon": "component",
            "defaultProps": {
                "alt": "四层结构示意",
                "closed": "合拢",
                "description": "滑动查看各层构成",
                "hint": "结构示意",
                "kicker": "SECTION　 /　 01–04",
                "label": "展开程度",
                "name1": "01 层",
                "name2": "02 层",
                "name3": "03 层",
                "name4": "04 层",
                "open": "分解",
                "spread": 68,
                "title": "层次结构"
            }
        },
        "core.list": {
            "motionParts": [
                "icon",
                "text"
            ],
            "workflowSwitch": false,
            "type": "core.list",
            "displayName": "列表",
            "hint": "图标/序号/圆点列表",
            "category": "basic",
            "defaultProps": {
                "items": [
                    {
                        "icon": "check",
                        "text": "列表项内容"
                    }
                ],
                "style": "icon"
            }
        },
        "core.marquee": {
            "workflowSwitch": false,
            "type": "core.marquee",
            "displayName": "跑马灯",
            "hint": "无缝滚动内容",
            "category": "basic",
            "defaultProps": {
                "direction": "left",
                "gap": "24px",
                "speed": 12
            }
        },
        "core.materialpreview": {
            "workflowSwitch": false,
            "type": "core.materialpreview",
            "displayName": "配色示意",
            "hint": "以三色样板或线稿演示材质搭配",
            "category": "marketing",
            "icon": "component",
            "defaultProps": {
                "accent": "#e8d3ad",
                "caption": "配色示意",
                "primary": "#d4a973",
                "secondary": "#bb8b59",
                "shape": "swatches"
            }
        },
        "core.matrixdigits": {
            "motionParts": [
                "caption"
            ],
            "workflowSwitch": false,
            "type": "core.matrixdigits",
            "displayName": "点阵数字屏",
            "hint": "5×7 LED 点阵读数切换",
            "category": "typography",
            "icon": "component",
            "keywords": [
                "点阵",
                "LED",
                "数字",
                "仪表",
                "matrix",
                "digits"
            ],
            "defaultProps": {
                "autoPlay": true,
                "caption": "实时边缘节点指标",
                "dotSize": "md",
                "intervalMs": 2800,
                "readings": "99.9%\n18MS\n60FPS"
            }
        },
        "core.miniCart": {
            "motionParts": [
                "icon",
                "title",
                "value"
            ],
            "workflowSwitch": false,
            "type": "core.miniCart",
            "displayName": "Mini-Cart 侧滑抽屉",
            "hint": "加购后自动滑出的迷你购物车，展示小计与去结算入口",
            "category": "commerce",
            "icon": "shopping-cart",
            "defaultProps": {
                "checkoutUrl": "/checkout",
                "drawerSide": "right",
                "icon": "shopping-cart",
                "label": "购物车",
                "showCount": true
            }
        },
        "core.motionart": {
            "motionParts": [
                "caption"
            ],
            "workflowSwitch": false,
            "type": "core.motionart",
            "displayName": "灵动几何摆件",
            "hint": "10 种纯 CSS 几何与加载动效艺术",
            "category": "media",
            "icon": "component",
            "keywords": [
                "动效",
                "几何",
                "摆件",
                "无限",
                "牛顿摆",
                "轨道",
                "立方体",
                "沙漏",
                "日食",
                "骨牌",
                "硬币",
                "motion",
                "art",
                "loader"
            ],
            "defaultProps": {
                "caption": "",
                "showCard": false,
                "size": "md",
                "speed": "normal",
                "variant": "infinity"
            }
        },
        "core.multicard": {
            "motionParts": [
                "text",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.multicard",
            "displayName": "多选卡片",
            "hint": "整卡多选",
            "category": "basic",
            "defaultProps": {
                "cards": [
                    {
                        "desc": "适合个人",
                        "label": "基础版"
                    },
                    {
                        "desc": "适合团队",
                        "label": "专业版"
                    },
                    {
                        "desc": "适合大型组织",
                        "label": "企业版"
                    }
                ],
                "columns": 3,
                "columnsMobile": 1,
                "columnsTablet": 2
            }
        },
        "core.nav": {
            "workflowSwitch": false,
            "type": "core.nav",
            "displayName": "导航菜单",
            "hint": "站点菜单（支持二级）",
            "category": "basic",
            "defaultProps": {
                "color": "var(--sky-c-text, #3B3C40)",
                "gap": "24px",
                "hoverColor": "var(--sky-c-primary, #D93425)",
                "itemPadding": "8px 0",
                "items": [
                    {
                        "label": "首页",
                        "url": "/"
                    },
                    {
                        "children": [
                            {
                                "label": "一次性",
                                "url": "/shop/disposable"
                            },
                            {
                                "label": "换弹",
                                "url": "/shop/pods"
                            }
                        ],
                        "label": "产品",
                        "url": "/shop"
                    },
                    {
                        "label": "关于我们",
                        "url": "/about"
                    }
                ],
                "mobileCollapse": true,
                "mobileMode": "floating",
                "orientation": "horizontal"
            }
        },
        "core.orderList": {
            "motionParts": [
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.orderList",
            "displayName": "订单与售后",
            "hint": "订单列表、详情、退货申请与进度，自动衔接完整流程",
            "category": "basic",
            "defaultProps": {
                "pageSize": 10,
                "showTitle": true
            }
        },
        "core.postNav": {
            "motionParts": [
                "image",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.postNav",
            "displayName": "上下篇导航",
            "hint": "文章末尾前一篇/后一篇双栏卡片导航，支持缩略图与空态自适应",
            "category": "basic",
            "defaultProps": {
                "dataMode": "static",
                "demoNextThumb": "/static/img/compare-after.svg",
                "demoNextTitle": "静态发布引擎与动态交互区域的边界实践",
                "demoNextUrl": "/articles/static-publishing",
                "demoPrevThumb": "/static/img/placeholder-card.svg",
                "demoPrevTitle": "设计令牌体系如何统一多终端视觉质感",
                "demoPrevUrl": "/articles/design-tokens",
                "nextLabel": "下一篇",
                "prevLabel": "上一篇",
                "showThumb": true
            }
        },
        "core.pricingtoggle": {
            "motionParts": [
                "badge",
                "price"
            ],
            "workflowSwitch": true,
            "type": "core.pricingtoggle",
            "displayName": "定价套餐表",
            "hint": "月付/年付多档联动",
            "category": "basic",
            "defaultProps": {
                "badge": "省 20%",
                "columns": 3,
                "defaultPeriod": "monthly",
                "monthlyLabel": "月付",
                "monthlyPeriodText": "/月",
                "plans": [
                    {
                        "ctaText": "免费试用",
                        "ctaUrl": "/signup",
                        "desc": "适合独立创作者与个人项目起步",
                        "features": "最多 3 个线上站点;基础可视化组件库;自动 SSL 证书与 CDN;社区工单支持",
                        "monthlyPrice": "29",
                        "name": "Starter 个人版",
                        "yearlyPrice": "24"
                    },
                    {
                        "badge": "最受欢迎",
                        "ctaText": "立即开始",
                        "ctaUrl": "/signup",
                        "desc": "适合高速成长的团队与品牌官网",
                        "featured": true,
                        "features": "无限站点与自定义域名;全量高级交互组件与动效;多语言内容翻译与静态发布;团队协作权限与版本回滚;7×24 优先技术支持",
                        "monthlyPrice": "99",
                        "name": "Pro 专业版",
                        "yearlyPrice": "79"
                    },
                    {
                        "ctaText": "联系销售",
                        "ctaUrl": "/contact",
                        "desc": "适合大型组织与多品牌矩阵治理",
                        "features": "包含专业版全部能力;SSO 单点登录与细粒度审计;独立边缘节点与 SLA 99.99%;专属解决方案架构师陪跑",
                        "monthlyPrice": "299",
                        "name": "Business 企业版",
                        "yearlyPrice": "239"
                    }
                ],
                "pricePrefix": "¥",
                "yearlyLabel": "年付",
                "yearlyPeriodText": "/月（按年计费）"
            }
        },
        "core.productBrands": {
            "motionParts": [
                "label",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.productBrands",
            "displayName": "品牌 Logo 墙",
            "hint": "网格或滚动带展示合作品牌 Logo，支持灰度悬停还原与同步商城真实品牌库",
            "category": "basic",
            "defaultProps": {
                "columns": 5,
                "dataMode": "static",
                "grayscale": true,
                "heading": "合作品牌矩阵",
                "items": [
                    {
                        "logo": "/static/img/placeholder-card.svg",
                        "name": "SONIC",
                        "slug": "sonic"
                    },
                    {
                        "logo": "/static/img/compare-before.svg",
                        "name": "AUREGON",
                        "slug": "auregon"
                    },
                    {
                        "logo": "/static/img/compare-after.svg",
                        "name": "VERTEX",
                        "slug": "vertex"
                    },
                    {
                        "logo": "/static/img/placeholder-card.svg",
                        "name": "LUMINA",
                        "slug": "lumina"
                    },
                    {
                        "logo": "/static/img/compare-before.svg",
                        "name": "KINETIC",
                        "slug": "kinetic"
                    }
                ],
                "layout": "grid",
                "limit": 10
            }
        },
        "core.productCategories": {
            "motionParts": [
                "label",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.productCategories",
            "displayName": "商品分类橱窗",
            "hint": "网格/圆图/胶囊/悬停子分类遮罩展示商品类目与数量角标",
            "category": "basic",
            "defaultProps": {
                "columns": 4,
                "dataMode": "static",
                "heading": "按品类选购",
                "items": [
                    {
                        "count": 18,
                        "description": "高解析主动降噪",
                        "image": "/static/img/placeholder-card.svg",
                        "name": "无线耳机",
                        "slug": "headphones",
                        "subcats": "头戴降噪:anc,真无线:tws"
                    },
                    {
                        "count": 12,
                        "description": "工作室参考级声场",
                        "image": "/static/img/compare-before.svg",
                        "name": "桌面音箱",
                        "slug": "speakers",
                        "subcats": "有源监听:monitor,低音炮:subwoofer"
                    },
                    {
                        "count": 9,
                        "description": "掌心随身高推力",
                        "image": "/static/img/compare-after.svg",
                        "name": "便携解码",
                        "slug": "dacs"
                    },
                    {
                        "count": 24,
                        "description": "平衡线材与收纳",
                        "image": "/static/img/placeholder-card.svg",
                        "name": "声学配件",
                        "slug": "accessories"
                    }
                ],
                "limit": 8,
                "showCount": true,
                "showDesc": true,
                "style": "grid"
            }
        },
        "core.productGallery": {
            "motionParts": [
                "badge"
            ],
            "workflowSwitch": false,
            "type": "core.productGallery",
            "displayName": "商品画廊",
            "hint": "主图切换、缩略图条、悬停放大与灯箱（支持绑定当前商品图库与规格切图）",
            "category": "basic",
            "defaultProps": {
                "badgeText": "新品",
                "dataMode": "static",
                "demoImages": [
                    {
                        "alt": "商品主视图",
                        "url": "/static/img/placeholder-card.svg"
                    },
                    {
                        "alt": "细节展示图",
                        "url": "/static/img/compare-before.svg"
                    },
                    {
                        "alt": "场景实拍图",
                        "url": "/static/img/compare-after.svg"
                    }
                ],
                "enableLightbox": true,
                "enableZoom": true,
                "mainRatio": "1:1",
                "thumbPos": "bottom"
            }
        },
        "core.productHotspot": {
            "motionParts": [
                "price",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.productHotspot",
            "displayName": "场景图热区导购",
            "hint": "在实景图中标记多件商品坐标点，点击锚点弹出便携商品导购卡",
            "category": "basic",
            "defaultProps": {
                "aspectRatio": "16:9",
                "currency": "¥",
                "openFirst": true,
                "sceneAlt": "工作室桌面搭配",
                "sceneImage": "/static/img/placeholder-card.svg",
                "spots": [
                    {
                        "badge": "热销",
                        "image": "/static/img/compare-before.svg",
                        "price": "1899.00",
                        "title": "主桌声学监听音箱",
                        "url": "/product/speakers",
                        "x": 32,
                        "y": 42
                    },
                    {
                        "badge": "新品",
                        "image": "/static/img/compare-after.svg",
                        "price": "1299.00",
                        "title": "无线主动降噪耳机",
                        "url": "/product/headphones",
                        "x": 68,
                        "y": 58
                    }
                ],
                "triggerType": "click"
            }
        },
        "core.productList": {
            "motionParts": [
                "badge",
                "image",
                "item",
                "price",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.productList",
            "displayName": "商品列表",
            "hint": "显示后台已发布商品，也可手填卡片",
            "category": "basic",
            "defaultProps": {
                "collectionLimit": 8,
                "collectionSource": "content:product",
                "columns": "auto",
                "comparePriceField": "item.comparePrice",
                "currency": "¥",
                "dataMode": "collection",
                "emptyText": "暂无商品",
                "filterStatus": "published",
                "imageField": "item.images",
                "layout": "grid",
                "linkField": "item.url",
                "linkPrefix": "",
                "priceField": "item.priceRange",
                "staticItems": [],
                "tagsField": "item.tags",
                "titleField": "item.name",
                "titleTag": "h3"
            }
        },
        "core.productNav": {
            "motionParts": [
                "image"
            ],
            "workflowSwitch": false,
            "type": "core.productNav",
            "displayName": "商品面包屑导航",
            "hint": "首页/分类/商品名路径面包屑与右对齐上下件缩略图快速切换",
            "category": "basic",
            "defaultProps": {
                "dataMode": "static",
                "demoCategory": "无线耳机",
                "demoNextThumb": "/static/img/compare-after.svg",
                "demoNextTitle": "Mini DAC 便携平衡耳放",
                "demoPrevThumb": "/static/img/compare-before.svg",
                "demoPrevTitle": "AirBuds 真无线降噪耳机",
                "demoTitle": "Studio Pro 无线主动降噪头戴耳机",
                "homeLabel": "首页",
                "homeUrl": "/",
                "showThumbs": true
            }
        },
        "core.productSelector": {
            "motionParts": [
                "label"
            ],
            "workflowSwitch": false,
            "type": "core.productSelector",
            "displayName": "规格选择器",
            "hint": "选规格切组合（可放详情页任意位置）",
            "category": "basic",
            "defaultProps": {
                "currency": "¥",
                "emptyText": "该商品暂无可选规格",
                "optionsField": "product.options",
                "variantsField": "product.variants"
            }
        },
        "core.productSpecs": {
            "motionParts": [
                "label",
                "title",
                "value"
            ],
            "workflowSwitch": false,
            "type": "core.productSpecs",
            "displayName": "商品规格参数表",
            "hint": "按分组或双栏表格展示规格参数与材质尺寸（支持绑定当前商品规格数据）",
            "category": "basic",
            "defaultProps": {
                "dataMode": "static",
                "emptyText": "暂无规格参数",
                "layout": "table",
                "specs": []
            }
        },
        "core.productTabs": {
            "motionParts": [
                "image",
                "price",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.productTabs",
            "displayName": "多页签商品陈列",
            "hint": "按热销、新品或分类分组切换展示商品网格",
            "category": "basic",
            "defaultProps": {
                "columns": 4,
                "currency": "¥",
                "dataMode": "static",
                "heading": "精选好物分类推荐",
                "perTab": 4,
                "tabs": [
                    {
                        "limit": 4,
                        "order": "newest",
                        "title": "热销推荐"
                    },
                    {
                        "limit": 4,
                        "order": "newest",
                        "title": "新品速递"
                    },
                    {
                        "limit": 4,
                        "order": "price_asc",
                        "title": "超值精选"
                    }
                ]
            }
        },
        "core.productplan": {
            "workflowSwitch": false,
            "type": "core.productplan",
            "displayName": "商品搭配清单",
            "hint": "挑选规格、组合收藏、跨页面复查",
            "category": "commerce",
            "icon": "component",
            "defaultProps": {
                "collectionSource": "content:product",
                "currency": "¥",
                "limit": 16,
                "mode": "list",
                "text": "搭配清单"
            }
        },
        "core.progress": {
            "motionParts": [
                "label"
            ],
            "workflowSwitch": false,
            "type": "core.progress",
            "displayName": "进度条",
            "hint": "数据进度",
            "category": "basic",
            "defaultProps": {
                "label": "完成度",
                "max": 100,
                "value": 60
            }
        },
        "core.quote": {
            "motionParts": [
                "text"
            ],
            "workflowSwitch": false,
            "type": "core.quote",
            "displayName": "引用",
            "hint": "引用块",
            "category": "basic",
            "defaultProps": {
                "align": "left",
                "author": "作者名",
                "text": "引用一段有力量的话。"
            }
        },
        "core.rating": {
            "motionParts": [
                "icon"
            ],
            "workflowSwitch": false,
            "type": "core.rating",
            "displayName": "评分",
            "hint": "星形评分",
            "category": "basic",
            "defaultProps": {
                "max": 5,
                "value": 4.5
            }
        },
        "core.reaction": {
            "motionParts": [
                "icon",
                "label",
                "value"
            ],
            "workflowSwitch": false,
            "type": "core.reaction",
            "displayName": "连击表情回应",
            "hint": "连击倍率与粒子表情胶囊",
            "category": "marketing",
            "icon": "component",
            "keywords": [
                "表情",
                "点赞",
                "连击",
                "鼓掌",
                "reaction",
                "emoji",
                "clap"
            ],
            "defaultProps": {
                "align": "center",
                "items": [
                    {
                        "count": 42,
                        "emoji": "👏",
                        "label": "赞赏"
                    },
                    {
                        "count": 28,
                        "emoji": "🔥",
                        "label": "惊艳"
                    },
                    {
                        "count": 19,
                        "emoji": "✨",
                        "label": "灵感"
                    },
                    {
                        "count": 35,
                        "emoji": "❤️",
                        "label": "喜欢"
                    }
                ],
                "maxCombo": 20,
                "showLabel": true,
                "showTotal": true
            }
        },
        "core.scramble": {
            "workflowSwitch": false,
            "type": "core.scramble",
            "displayName": "文字解码",
            "hint": "视口触发字符解码标题",
            "category": "typography",
            "icon": "component",
            "keywords": [
                "文字",
                "解码",
                "标题",
                "scramble",
                "decode",
                "typing"
            ],
            "defaultProps": {
                "align": "center",
                "intervalMs": 2800,
                "loop": true,
                "phrases": "灵动交互\n克制秩序\n即时响应",
                "showCursor": true,
                "speedMs": 700,
                "tag": "h2"
            }
        },
        "core.searchResults": {
            "motionParts": [
                "text",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.searchResults",
            "displayName": "站内搜索",
            "hint": "搜索框 + 结果列表（JSON数据）",
            "category": "basic",
            "defaultProps": {
                "limit": 8,
                "mode": "inline",
                "placeholder": "搜索站内内容"
            }
        },
        "core.shapedivider": {
            "workflowSwitch": false,
            "type": "core.shapedivider",
            "displayName": "形状分隔线",
            "hint": "区块过渡装饰（波浪/弧线/斜坡）",
            "category": "basic",
            "defaultProps": {
                "advanced": {
                    "height": {
                        "desktop": "120px",
                        "mobile": "64px",
                        "tablet": "90px"
                    }
                },
                "shape": "wave"
            }
        },
        "core.sidebarcollapse": {
            "motionParts": [
                "icon",
                "label",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.sidebarcollapse",
            "displayName": "侧栏收合",
            "hint": "收成图标窄条",
            "category": "basic",
            "defaultProps": {
                "items": [
                    {
                        "icon": "house",
                        "label": "首页",
                        "url": "/"
                    },
                    {
                        "icon": "package",
                        "label": "产品中心",
                        "url": "/products"
                    },
                    {
                        "icon": "info",
                        "label": "关于我们",
                        "url": "/about"
                    }
                ],
                "title": "站内导航"
            }
        },
        "core.slider": {
            "workflowSwitch": true,
            "type": "core.slider",
            "displayName": "轮播",
            "hint": "多屏滑动（可嵌套）",
            "category": "basic",
            "defaultProps": {
                "autoplay": 0,
                "perView": {
                    "desktop": 1
                },
                "showArrows": true,
                "showDots": true
            }
        },
        "core.slot": {
            "workflowSwitch": false,
            "type": "core.slot",
            "displayName": "插槽",
            "hint": "全局块子插槽占位",
            "category": "layout",
            "icon": "layout",
            "defaultProps": {
                "name": "default"
            }
        },
        "core.social_buttons": {
            "workflowSwitch": false,
            "type": "core.social_buttons",
            "displayName": "社交图标",
            "hint": "社交平台图标组",
            "category": "basic",
            "defaultProps": {
                "color": "brand",
                "items": [
                    {
                        "platform": "facebook",
                        "url": "https://facebook.com"
                    },
                    {
                        "platform": "x",
                        "url": "https://x.com"
                    },
                    {
                        "platform": "instagram",
                        "url": "https://instagram.com"
                    }
                ],
                "orientation": "horizontal",
                "shape": "circle",
                "size": "40px",
                "variant": "solid"
            }
        },
        "core.spacefit": {
            "workflowSwitch": false,
            "type": "core.spacefit",
            "displayName": "空间尺寸比较",
            "hint": "输入净空并对照多款圆形或矩形占地",
            "category": "marketing",
            "icon": "component",
            "defaultProps": {
                "depth": 80,
                "initial": 1,
                "items": [
                    {
                        "label": "Ø 60",
                        "width": "60"
                    },
                    {
                        "depth": "50",
                        "label": "90 × 50",
                        "width": "90"
                    }
                ],
                "title": "空间尺寸比较",
                "width": 120
            }
        },
        "core.spacer": {
            "workflowSwitch": false,
            "type": "core.spacer",
            "displayName": "间隔",
            "hint": "留白空间",
            "category": "basic",
            "defaultProps": {
                "advanced": {
                    "height": {
                        "desktop": "32px"
                    }
                }
            }
        },
        "core.statcard": {
            "motionParts": [
                "badge",
                "label",
                "value"
            ],
            "workflowSwitch": false,
            "type": "core.statcard",
            "displayName": "指标卡",
            "hint": "关键指标与迷你趋势线",
            "category": "basic",
            "defaultProps": {
                "delta": "+12.4%",
                "deltaTone": "up",
                "helpText": "较上月同期",
                "label": "月度活跃用户",
                "sparkline": "14,18,16,22,25,24,31",
                "value": "24,800",
                "variant": "card"
            }
        },
        "core.statusbadgefx": {
            "motionParts": [
                "icon",
                "label",
                "subtitle"
            ],
            "workflowSwitch": false,
            "type": "core.statusbadgefx",
            "displayName": "动态状态微件",
            "hint": "6 种齿轮/生物识别/充能状态动效",
            "category": "marketing",
            "icon": "component",
            "keywords": [
                "状态",
                "微件",
                "齿轮",
                "FaceID",
                "指纹",
                "电池",
                "信号",
                "连击",
                "status",
                "badge",
                "biometric"
            ],
            "defaultProps": {
                "active": true,
                "label": "蓝牙耳机已配对",
                "subLabel": "点击切换工作状态",
                "variant": "gears"
            }
        },
        "core.stepmeter": {
            "workflowSwitch": false,
            "type": "core.stepmeter",
            "displayName": "步骤演示器",
            "hint": "可点击步骤、累计刻度与进度演示",
            "category": "basic",
            "icon": "component",
            "defaultProps": {
                "steps": [
                    {
                        "label": "准备",
                        "value": 20
                    },
                    {
                        "label": "进行",
                        "value": 65
                    },
                    {
                        "label": "完成",
                        "value": 100
                    }
                ],
                "unit": "%"
            }
        },
        "core.stepper": {
            "motionParts": [
                "label"
            ],
            "workflowSwitch": true,
            "type": "core.stepper",
            "displayName": "步骤指示器",
            "hint": "多步骤流程进度",
            "category": "basic",
            "defaultProps": {
                "current": 2,
                "steps": [
                    {
                        "label": "填写资料"
                    },
                    {
                        "label": "确认信息"
                    },
                    {
                        "label": "支付"
                    },
                    {
                        "label": "完成"
                    }
                ]
            }
        },
        "core.tabdial": {
            "workflowSwitch": false,
            "type": "core.tabdial",
            "displayName": "档位旋钮",
            "hint": "拖动切换档位，可联动指定区块内的页签",
            "category": "marketing",
            "icon": "component",
            "defaultProps": {
                "hint": "拖动旋钮",
                "label": "选择档位",
                "options": "一档|低速\n二档|中速\n三档|高速",
                "prefix": "MODE"
            }
        },
        "core.table": {
            "workflowSwitch": false,
            "type": "core.table",
            "displayName": "表格",
            "hint": "数据表格",
            "category": "basic",
            "defaultProps": {
                "bordered": true,
                "caption": "数据表格",
                "headerPosition": "top",
                "headers": [
                    "列一",
                    "列二"
                ],
                "rows": [
                    [
                        "A",
                        "B"
                    ],
                    [
                        "C",
                        "D"
                    ]
                ],
                "striped": true
            }
        },
        "core.tabs": {
            "workflowSwitch": true,
            "type": "core.tabs",
            "displayName": "页签 / 分段切换",
            "hint": "多面板页签与胶囊分段器",
            "category": "basic",
            "defaultProps": {
                "tabs": [
                    {
                        "label": "产品概览"
                    },
                    {
                        "label": "核心优势"
                    },
                    {
                        "label": "技术规格"
                    }
                ]
            }
        },
        "core.text": {
            "workflowText": "plaintext",
            "workflowSwitch": false,
            "type": "core.text",
            "displayName": "文本",
            "hint": "正文段落",
            "category": "basic",
            "defaultProps": {
                "mode": "richtext",
                "plainTag": "p",
                "text": "在这里输入正文内容。"
            }
        },
        "core.timeline": {
            "motionParts": [
                "badge",
                "text",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.timeline",
            "displayName": "叙事时间线",
            "hint": "树状/环状/横向多形态故事线",
            "category": "basic",
            "defaultProps": {
                "items": [
                    {
                        "desc": "明确核心问题与产品愿景",
                        "tag": "01",
                        "title": "灵感萌芽"
                    },
                    {
                        "desc": "快速搭建并邀请真实用户试跑",
                        "tag": "02",
                        "title": "原型验证"
                    },
                    {
                        "desc": "完成性能压测与多端发布",
                        "tag": "03",
                        "title": "全面上线"
                    },
                    {
                        "desc": "基于反馈持续迭代新体验",
                        "tag": "04",
                        "title": "持续演进"
                    }
                ],
                "mode": "tree"
            }
        },
        "core.treemenu": {
            "motionParts": [
                "label"
            ],
            "workflowSwitch": false,
            "type": "core.treemenu",
            "displayName": "树状菜单",
            "hint": "可展开层级导航",
            "category": "basic",
            "defaultProps": {
                "items": [
                    {
                        "children": [
                            {
                                "label": "手机",
                                "url": "#"
                            },
                            {
                                "label": "配件",
                                "url": "#"
                            }
                        ],
                        "label": "产品"
                    },
                    {
                        "label": "关于我们",
                        "url": "#"
                    }
                ]
            }
        },
        "core.userForms": {
            "motionParts": [
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.userForms",
            "displayName": "账号中心",
            "hint": "登录注册、找回密码、资料偏好与设备管理，自动衔接完整流程",
            "category": "basic",
            "defaultProps": {
                "mode": "account",
                "next": "",
                "showTitle": true,
                "title": ""
            }
        },
        "core.video": {
            "motionParts": [
                "image"
            ],
            "workflowSwitch": false,
            "type": "core.video",
            "displayName": "视频",
            "hint": "外链嵌入/本地 MP4",
            "category": "basic",
            "defaultProps": {
                "controls": true,
                "url": "https://www.youtube.com/watch?v=dQw4w9WgXcQ"
            }
        },
        "core.voicepulse": {
            "motionParts": [
                "label",
                "title"
            ],
            "workflowSwitch": false,
            "type": "core.voicepulse",
            "displayName": "语音脉冲波",
            "hint": "扩散波纹与均衡器音量条",
            "category": "media",
            "icon": "component",
            "keywords": [
                "语音",
                "声波",
                "音频",
                "均衡器",
                "脉冲",
                "voice",
                "pulse",
                "equalizer"
            ],
            "defaultProps": {
                "activeText": "正在拾音 · 点击暂停",
                "autoActive": true,
                "pausedText": "已暂停 · 点击继续",
                "title": "AI 实时语音监听"
            }
        }
    }
};
