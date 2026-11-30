// 由 go run ./cmd/workbench-contracts 生成，请修改组件 Go 声明。
// 此文件随源码提交；检查：go run ./cmd/workbench-contracts -check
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
    "core.avatarsel": {
        "type": "core.avatarsel",
        "alignKey": "people",
        "field": "label",
        "noun": "成员",
        "label": "姓名",
        "addText": "+ 添加成员",
        "extra": [
            {
                "key": "avatar",
                "label": "头像",
                "kind": "media"
            },
            {
                "key": "value",
                "label": "提交值",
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
    "core.dragsort": {
        "type": "core.dragsort",
        "alignKey": "items",
        "field": "label",
        "noun": "项",
        "label": "名称",
        "addText": "+ 添加项",
        "extra": [
            {
                "key": "value",
                "label": "提交值",
                "kind": "text"
            },
            {
                "key": "link",
                "label": "链接（可选）",
                "kind": "url"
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
    "core.magneticoptions": {
        "type": "core.magneticoptions",
        "alignKey": "items",
        "field": "label",
        "noun": "选项",
        "label": "名称",
        "addText": "+ 添加选项",
        "extra": [
            {
                "key": "icon",
                "label": "图标",
                "kind": "icon"
            },
            {
                "key": "value",
                "label": "提交值",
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
                "key": "checked",
                "label": "默认选中"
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
                "key": "imageAlt",
                "label": "主图说明",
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
    "core.pullrefresh": {
        "type": "core.pullrefresh",
        "alignKey": "items",
        "field": "label",
        "noun": "条目",
        "label": "内容",
        "addText": "+ 添加条目",
        "plain": true
    },
    "core.segmented": {
        "type": "core.segmented",
        "alignKey": "items",
        "field": "label",
        "noun": "分段",
        "label": "名称",
        "addText": "+ 添加分段",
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
    "core.stepper": {
        "type": "core.stepper",
        "alignKey": "steps",
        "field": "label",
        "noun": "步骤",
        "label": "步骤名",
        "addText": "+ 添加步骤",
        "plain": true
    },
    "core.swipedelete": {
        "type": "core.swipedelete",
        "alignKey": "items",
        "field": "label",
        "noun": "行",
        "label": "文字",
        "addText": "+ 添加一行",
        "extra": [
            {
                "key": "value",
                "label": "提交值",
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
        "plain": false
    },
    "core.taginput": {
        "type": "core.taginput",
        "alignKey": "tags",
        "field": "label",
        "noun": "标签",
        "label": "文字",
        "addText": "+ 添加标签",
        "plain": true
    },
    "core.waterdropradio": {
        "type": "core.waterdropradio",
        "alignKey": "options",
        "field": "label",
        "noun": "选项",
        "label": "名称",
        "addText": "+ 添加选项",
        "extra": [
            {
                "key": "value",
                "label": "提交值",
                "kind": "text"
            }
        ],
        "plain": true
    }
};

export const paletteSpec = {
    "items": {
        "core.accordion": {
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
        "core.addToCart": {
            "type": "core.addToCart",
            "displayName": "加购按钮",
            "hint": "加入购物车（价格与库存由服务校验）",
            "category": "basic",
            "defaultProps": {
                "label": "加入购物车",
                "showQuantity": false
            }
        },
        "core.announcementbar": {
            "type": "core.announcementbar",
            "displayName": "公告条",
            "hint": "顶部促销/通知条",
            "category": "basic",
            "defaultProps": {
                "bgColor": "#0d1738",
                "height": 36,
                "marquee": false,
                "text": "限时优惠，全场包邮"
            }
        },
        "core.arcgallery": {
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
        "core.articleList": {
            "type": "core.articleList",
            "displayName": "文章列表",
            "hint": "静态录入或按集合源铺开文章卡片",
            "category": "basic",
            "defaultProps": {
                "arrowPosition": "inside",
                "arrowStyle": "solid",
                "collectionLimit": 6,
                "collectionSource": "content:article",
                "columns": "3",
                "dataMode": "static",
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
        "core.aspectswitch": {
            "type": "core.aspectswitch",
            "displayName": "等面积画幅",
            "hint": "切换画幅不变形",
            "category": "basic",
            "defaultProps": {
                "alt": "示例图片",
                "area": 120000,
                "label": "画幅",
                "ratio": "4:3",
                "src": "/static/img/aspect-sample.svg"
            }
        },
        "core.avatarsel": {
            "type": "core.avatarsel",
            "displayName": "头像选择",
            "hint": "选人叠进胶囊",
            "category": "basic",
            "defaultProps": {
                "label": "选择成员",
                "people": [
                    {
                        "avatar": "",
                        "label": "张三"
                    },
                    {
                        "avatar": "",
                        "label": "李四"
                    },
                    {
                        "avatar": "",
                        "label": "王五"
                    }
                ]
            }
        },
        "core.badge": {
            "type": "core.badge",
            "displayName": "徽章",
            "hint": "文本徽章",
            "category": "basic",
            "defaultProps": {
                "text": "新品",
                "variant": "solid"
            }
        },
        "core.bottomsheet": {
            "type": "core.bottomsheet",
            "displayName": "底部弹出",
            "hint": "底部上滑面板",
            "category": "basic",
            "defaultProps": {
                "content": "这里放面板内容：筛选条件、选项列表或操作按钮。",
                "title": "面板标题",
                "trigger": "打开面板"
            }
        },
        "core.brandlogo": {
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
            "type": "core.breadcrumb",
            "displayName": "面包屑",
            "hint": "当前页层级（自动按路径派生）",
            "category": "basic"
        },
        "core.button": {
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
            "type": "core.card",
            "displayName": "卡片",
            "hint": "标题+正文+按钮",
            "category": "basic",
            "defaultProps": {
                "buttonLink": "/",
                "label": "了解更多",
                "text": "卡片正文内容。",
                "title": "卡片标题"
            }
        },
        "core.cardstack": {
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
        "core.checkoutForm": {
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
        "core.checktick": {
            "type": "core.checktick",
            "displayName": "勾选框",
            "hint": "打勾动画",
            "category": "basic",
            "defaultProps": {
                "checked": true,
                "label": "同意条款"
            }
        },
        "core.compareimage": {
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
        "core.currencyswap": {
            "type": "core.currencyswap",
            "displayName": "币种兑换",
            "hint": "上下互换翻转",
            "category": "basic",
            "defaultProps": {
                "fromAmount": "1000",
                "fromCurrency": "CNY",
                "fromLabel": "付出",
                "toAmount": "138.5",
                "toCurrency": "USD",
                "toLabel": "得到"
            }
        },
        "core.dialog": {
            "type": "core.dialog",
            "displayName": "对话框",
            "hint": "标题+正文+遮罩+关闭",
            "category": "basic",
            "defaultProps": {
                "closeText": "关闭",
                "content": "这里放对话框正文。",
                "overlay": true,
                "role": "dialog",
                "title": "对话框标题",
                "trigger": "打开",
                "visible": false
            }
        },
        "core.divider": {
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
        "core.dragsort": {
            "type": "core.dragsort",
            "displayName": "拖拽排序",
            "hint": "拖动重排列表",
            "category": "basic",
            "defaultProps": {
                "gap": 8,
                "handle": true,
                "items": [
                    {
                        "label": "第一项"
                    },
                    {
                        "label": "第二项"
                    },
                    {
                        "label": "第三项"
                    }
                ]
            }
        },
        "core.emptystate": {
            "type": "core.emptystate",
            "displayName": "空状态",
            "hint": "无内容时的引导",
            "category": "basic",
            "defaultProps": {
                "icon": "inbox",
                "title": "暂无内容"
            }
        },
        "core.errorfield": {
            "type": "core.errorfield",
            "displayName": "错误提示输入",
            "hint": "错误时震动",
            "category": "basic",
            "defaultProps": {
                "error": "请输入有效的邮箱地址",
                "inputType": "email",
                "label": "邮箱",
                "showError": true
            }
        },
        "core.fabmenu": {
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
        "core.floatlabel": {
            "type": "core.floatlabel",
            "displayName": "浮动标签输入",
            "hint": "标签上浮的输入框",
            "category": "basic",
            "defaultProps": {
                "inputType": "email",
                "label": "邮箱"
            }
        },
        "core.flowmenu": {
            "type": "core.flowmenu",
            "displayName": "流动菜单",
            "hint": "大字导航行，色带滑入",
            "category": "basic",
            "defaultProps": {
                "accentColor": "var(--sky-c-primary, #2563eb)",
                "fontSize": "clamp(2.5rem, 7vw, 5rem)",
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
        "core.hamburger": {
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
                "gap": "16px",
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
        "core.infobox": {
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
                        "image": "https://placehold.co/96x96/png?text=icon",
                        "subtitle": "交付节奏",
                        "title": "快速交付",
                        "visualType": "icon"
                    },
                    {
                        "buttonText": "开始搭建",
                        "content": "画布上直接改文字，改完即发布，不必等开发排期。",
                        "image": "https://placehold.co/800x600/png?text=cover",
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
        "core.languages": {
            "type": "core.languages",
            "displayName": "语言切换",
            "hint": "多语言站点切换链接",
            "category": "basic",
            "defaultProps": {
                "gap": "16px",
                "orientation": "horizontal"
            }
        },
        "core.liquidslider": {
            "type": "core.liquidslider",
            "displayName": "液体滑块",
            "hint": "带惯性的滑块",
            "category": "basic",
            "defaultProps": {
                "label": "音量",
                "max": 100,
                "min": 0,
                "step": 1,
                "value": 40
            }
        },
        "core.list": {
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
        "core.loader": {
            "type": "core.loader",
            "displayName": "加载指示",
            "hint": "纯 CSS 加载动画（九种形态）",
            "category": "basic",
            "defaultProps": {
                "size": "32px",
                "variant": "spinner"
            }
        },
        "core.magneticoptions": {
            "type": "core.magneticoptions",
            "displayName": "磁力选项",
            "hint": "选中放大并推开邻居",
            "category": "basic",
            "defaultProps": {
                "activeIndex": 1,
                "items": [
                    {
                        "label": "基础"
                    },
                    {
                        "label": "进阶"
                    },
                    {
                        "label": "专业"
                    }
                ]
            }
        },
        "core.marquee": {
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
        "core.multicard": {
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
                "columns": 3
            }
        },
        "core.nav": {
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
                "orientation": "horizontal"
            }
        },
        "core.numbadge": {
            "type": "core.numbadge",
            "displayName": "数字角标",
            "hint": "数量提示",
            "category": "basic",
            "defaultProps": {
                "count": 8,
                "max": 99
            }
        },
        "core.numberstepper": {
            "type": "core.numberstepper",
            "displayName": "数字步进器",
            "hint": "加减调整数值",
            "category": "basic",
            "defaultProps": {
                "max": 99,
                "min": 0,
                "step": 1,
                "value": 1
            }
        },
        "core.orderList": {
            "type": "core.orderList",
            "displayName": "订单与售后",
            "hint": "订单列表、详情、退货申请与进度，自动衔接完整流程",
            "category": "basic",
            "defaultProps": {
                "pageSize": 10,
                "showTitle": true,
                "title": "我的订单"
            }
        },
        "core.pager": {
            "type": "core.pager",
            "displayName": "分页器",
            "hint": "页码翻页 / 轮播箭头 / 轮播圆点",
            "category": "basic",
            "defaultProps": {
                "current": 1,
                "total": 8,
                "variant": "numbers"
            }
        },
        "core.pricingtoggle": {
            "type": "core.pricingtoggle",
            "displayName": "价格切换",
            "hint": "月付/年付切换",
            "category": "basic",
            "defaultProps": {
                "badge": "省 17%",
                "defaultPeriod": "monthly",
                "monthlyLabel": "月付",
                "monthlyPrice": "99",
                "yearlyLabel": "年付",
                "yearlyPrice": "990"
            }
        },
        "core.product": {
            "type": "core.product",
            "displayName": "商品详情",
            "hint": "吃商品数据的详情组件",
            "category": "basic",
            "defaultProps": {
                "currency": "¥",
                "descriptionField": "product.description",
                "galleryField": "product.images",
                "mediaField": "product.defaultImage",
                "priceField": "product.priceRange",
                "source": "product",
                "subtitleField": "product.subtitle",
                "titleField": "product.name",
                "titleTag": "h2"
            },
            "requiredEntityTypes": [
                "product"
            ]
        },
        "core.productCard": {
            "type": "core.productCard",
            "displayName": "商品卡",
            "hint": "吃商品数据或静态录入的最小展示单元",
            "category": "basic",
            "defaultProps": {
                "comparePriceField": "item.comparePrice",
                "currency": "¥",
                "dataMode": "collection",
                "imageField": "item.images",
                "linkField": "item.url",
                "linkPrefix": "",
                "priceField": "item.priceRange",
                "staticItem": {},
                "tagsField": "item.tags",
                "titleField": "item.name",
                "titleTag": "h3"
            },
            "requiredEntityTypes": [
                "product"
            ]
        },
        "core.productList": {
            "type": "core.productList",
            "displayName": "商品列表",
            "hint": "网格 / 轮播 / 分页铺开一批商品（静态录入或数据源）",
            "category": "basic",
            "defaultProps": {
                "collectionLimit": 8,
                "columns": "auto",
                "comparePriceField": "item.comparePrice",
                "currency": "¥",
                "dataMode": "static",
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
        "core.productSelector": {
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
        "core.progress": {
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
        "core.pullrefresh": {
            "type": "core.pullrefresh",
            "displayName": "下拉刷新",
            "hint": "下拉触发刷新",
            "category": "basic",
            "defaultProps": {
                "items": [
                    {
                        "label": "最新动态一"
                    },
                    {
                        "label": "最新动态二"
                    },
                    {
                        "label": "最新动态三"
                    }
                ]
            }
        },
        "core.quote": {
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
        "core.rangeslider": {
            "type": "core.rangeslider",
            "displayName": "区间滑块",
            "hint": "价格上下限选择",
            "category": "basic",
            "defaultProps": {
                "high": 800,
                "low": 200,
                "max": 1000,
                "min": 0,
                "prefix": "¥",
                "step": 10
            }
        },
        "core.rating": {
            "type": "core.rating",
            "displayName": "评分",
            "hint": "星形评分",
            "category": "basic",
            "defaultProps": {
                "max": 5,
                "value": 4.5
            }
        },
        "core.searchResults": {
            "type": "core.searchResults",
            "displayName": "站内搜索",
            "hint": "搜索框 + 结果列表（JSON数据）",
            "category": "basic",
            "defaultProps": {
                "limit": 8,
                "placeholder": "搜索站内内容"
            }
        },
        "core.segmented": {
            "type": "core.segmented",
            "displayName": "分段控制器",
            "hint": "视图切换按钮组",
            "category": "basic",
            "defaultProps": {
                "activeIndex": 0,
                "items": [
                    {
                        "label": "日"
                    },
                    {
                        "label": "周"
                    },
                    {
                        "label": "月"
                    }
                ]
            }
        },
        "core.shapedivider": {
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
        "core.skeleton": {
            "type": "core.skeleton",
            "displayName": "骨架屏",
            "hint": "加载占位",
            "category": "basic",
            "defaultProps": {
                "avatar": true,
                "lines": 3
            }
        },
        "core.slider": {
            "type": "core.slider",
            "displayName": "轮播",
            "hint": "多屏滑动（可嵌套）",
            "category": "basic",
            "defaultProps": {
                "autoplay": 0,
                "gap": "16px",
                "perView": {
                    "desktop": 1
                },
                "showArrows": true,
                "showDots": true
            }
        },
        "core.social_buttons": {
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
                "shape": "circle",
                "size": "40px"
            }
        },
        "core.spacer": {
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
        "core.stepper": {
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
        "core.swipedelete": {
            "type": "core.swipedelete",
            "displayName": "滑动删除",
            "hint": "左滑露出删除",
            "category": "basic",
            "defaultProps": {
                "items": [
                    {
                        "label": "消息一"
                    },
                    {
                        "label": "消息二"
                    },
                    {
                        "label": "消息三"
                    }
                ]
            }
        },
        "core.table": {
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
            "type": "core.tabs",
            "displayName": "页签",
            "hint": "多面板切换",
            "category": "basic",
            "defaultProps": {
                "tabs": [
                    {
                        "label": "页签一"
                    }
                ]
            }
        },
        "core.taginput": {
            "type": "core.taginput",
            "displayName": "标签输入",
            "hint": "回车成标签",
            "category": "basic",
            "defaultProps": {
                "placeholder": "输入后回车",
                "tags": [
                    {
                        "label": "设计"
                    },
                    {
                        "label": "开发"
                    }
                ]
            }
        },
        "core.text": {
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
        "core.toggleswitch": {
            "type": "core.toggleswitch",
            "displayName": "开关",
            "hint": "开 / 关切换",
            "category": "basic",
            "defaultProps": {
                "label": "开启通知",
                "on": true
            }
        },
        "core.treemenu": {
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
            "type": "core.video",
            "displayName": "视频",
            "hint": "外链嵌入/本地 MP4",
            "category": "basic",
            "defaultProps": {
                "controls": true,
                "url": "https://www.youtube.com/watch?v=dQw4w9WgXcQ"
            }
        },
        "core.waterdropradio": {
            "type": "core.waterdropradio",
            "displayName": "水滴单选",
            "hint": "选中点拉长移动",
            "category": "basic",
            "defaultProps": {
                "activeIndex": 0,
                "options": [
                    {
                        "label": "每月"
                    },
                    {
                        "label": "每季"
                    },
                    {
                        "label": "每年"
                    }
                ]
            }
        }
    }
};
