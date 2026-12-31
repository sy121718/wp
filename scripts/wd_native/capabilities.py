"""转换、来源预检共用的声明。mapped 仅代表有对应结构，不代替实际媒体、绑定和渲染验收。"""

import re
from copy import deepcopy


def rule(target="", limit="", *, blocked="", fields=()):
    reason = blocked or limit
    return {
        "native": ["core." + name for name in target.split()],
        "status": "blocked" if blocked else ("partial" if limit else "mapped"),
        "limits": [reason] if reason else [],
        "blockingFields": list(fields),
    }


LAYOUT_TYPES = {
    "container": rule("container", fields=["container_type", "background_background"]),
    "section": rule(
        "container",
        "旧式分区按原列宽和响应式顺序处理，需核对列间距。",
        fields=["background_background"],
    ),
    "column": rule(
        "container",
        "旧式列按源百分比宽度转换，需核对继承。",
        fields=["background_background"],
    ),
}

HEADER_TYPES = {
    "root": rule("container", "结构依 WHB 行列生成，不移植厂商吸顶副本。"),
    "row": rule("container", "按可见设备拆分桌面及移动行。"),
    "column": rule("container"),
    "logo": rule("image", "沿用来源宽度，以本站品牌替换厂商标志。"),
    "burger": rule("nav", "抽屉保留菜单，分类页签和异步检索需另验。"),
    "menu": rule("nav", "需核验菜单层级、图标与关联内容区块。"),
    "mainmenu": rule("nav container image", "需核验菜单层级、图标与关联内容区块。"),
    "space": rule("container"),
    "divider": rule("container"),
    "infobox": rule("container image text"),
    "search": rule("searchResults", "站内索引检索，不执行 WP AJAX。"),
    "mobilesearch": rule("searchResults", "站内索引检索，不执行 WP AJAX。"),
    "button": rule("button"),
    "cart": rule("cartIcon"),
    "account": rule("icon text", "使用本站账户入口。"),
    "compare": rule("icon text", "对比列表需另验。"),
    "wishlist": rule("productplan", "本站清单不迁移来源访客数据。"),
    "text": rule("text", "仅保留安全文本，不执行短代码。"),
    "social": rule("social_buttons", "社交平台及外部账户需另验。"),
    "HTMLBlock": rule("container", fields=["block_id"]),
    "categories": rule("nav", "按菜单层级展开，悬浮面板及更多项需另验。"),
    "stickynavigation": rule("nav", "保留来源触发器与原生下拉，贴边位置、图标及滚动行为待验。"),
}

WIDGET_TYPES = {
    "wd_sidebar": rule(
        "container",
        "逐项检查来源侧栏，嵌套业务组件须独立映射。",
        fields=["sidebar_name"],
    ),
    "sidebar": rule("container", "逐项检查来源侧栏，嵌套业务组件须独立映射。", fields=["sidebar"]),
    "sidebar:woodmart-html-block": rule("container"),
    "sidebar:nav_menu": rule("nav", "须核对菜单层级与面板。"),
    "sidebar:woodmart-recent-posts": rule("container image text", "只支持按日期的文章列表快照。"),
    "sidebar:text": rule("text", "仅保留可编辑内容。"),
    "sidebar:custom_html": rule("text", "只提取安全文字，不执行外部内容。"),
    "sidebar:woodmart-author-information": rule("container image text", "来源作者资料快照，外链需另验。"),
    "sidebar:categories": rule("container text", "仅结构候选保留文章分类及数量，归档链接待接入。"),
    "sidebar:tag_cloud": rule("container text", "仅结构候选保留来源标签，归档链接待接入。"),
    "sidebar:woodmart-instagram": rule("container image", "仅本地来源图库，不生成社交统计。"),
    "wd_products_widget": rule(
        "productList heading",
        "商品侧列保留动态数据及来源排序。指定商品跨工程引用待核对。",
    ),
    "wd_3d_view": rule("slider image", "多角度源图按帧轮播，原版连续旋转拖动未映射。"),
    "wd_pricing_tables": rule("container text button", "保留价格、特性与来源入口，关联商品需额外核实。"),
    "wd_timeline": rule("timeline", "时间线保留顺序及图文，独立两侧内容需另验。"),
    "wd_compare_img": rule("compareimage"),
    "wd_open_street_map": rule(
        "container image text", "仅结构候选保留真实坐标及来源内容，地图底图、缩放和定位未接入。"
    ),
    "wd_google_map": rule("container image text", "仅结构候选保留真实坐标及来源内容，不加载外站地图。"),
    "wd_product_filters": rule(
        "accordion text", "仅结构候选保留来源筛选项及本地可核对值，跨页筛选提交尚未绑定。"
    ),
    "wd_popup": rule("dialog", "手动弹层保留来源内容区块，不执行外部插件。", fields=["content"]),
    "wd_countdown_timer": rule("countdown", "沿用原日期，复核站点时区及过期文案。"),
    "wd_instagram": rule(
        "image slider container",
        "仅来源本地图库，动态社交数据不生成。",
        fields=["images"],
    ),
    "wd_portfolio": rule("container image heading", "作品集保留来源快照，实时查询未绑定。"),
    "wd_single_product_title": rule("heading"),
    "wd_single_product_price": rule("text", "显示当前商品价格区间，不渲染 WP 价格插件。"),
    "wd_single_product_content": rule("text"),
    "wd_single_product_short_description": rule("text", "当前商品摘要使用 product.subtitle。"),
    "wd_single_product_rating": rule("text", "当前商品评分和评价数，不迁移来源评论。"),
    "wd_single_product_reviews": rule("entityComments", "显示本站商品评论，不迁移访客数据。"),
    "wd_single_product_meta": rule("text", "绑定货号、当前分类及品牌。", fields=["show_tags"]),
    "wd_single_product_gallery": rule("productGallery", "核对缩略图布局和放大效果。"),
    "wd_single_product_add_to_cart": rule("productSelector addToCart", "本站规格和加购，需实际交易验证。"),
    "wd_single_product_additional_info_table": rule("productSpecs", "须核对商品规格数据是否导入。"),
    "wd_single_product_tabs": rule(
        "tabs accordion text productSpecs entityComments",
        "保留已启用的描述、参数与评论区域。",
    ),
    "wd_single_product_nav": rule("productNav", "本站商品导航包含面包屑。"),
    "wd_archive_products": rule("productList", "需要核对归档范围、分页及控件。"),
    "wd_cart_totals": rule("cartIcon", "读取本站购物车摘要。"),
    "wd_cart_table": rule(blocked="本站购物车 inline 包含合计，来源分开的商品表尚无独立模式。"),
    "wd_my_account_login": rule("userForms"),
    "wd_my_account_register": rule("userForms"),
    "wd_my_account_lost_password": rule("userForms"),
    "wd_my_account_content": rule("userForms", "本站账户内容，不迁移来源用户。"),
    "wd_my_account_navigation": rule(blocked="账户分区导航不能用静态链接替代。"),
    "image": rule("image", fields=["image"]),
    "text-editor": rule("text", "仅移植安全富文本，嵌入的脚本与短代码不执行。"),
    "heading": rule("heading"),
    "icon": rule("icon image", fields=["selected_icon"]),
    "spacer": rule("spacer"),
    "divider": rule("divider", "线型及嵌入内容需核对。"),
    "progress": rule("progress"),
    "menu-anchor": rule("container"),
    "woodmart_menu_anchor": rule("container"),
    "wd_slider": rule("slider", "按来源幻灯片继承图片与布局，滚动视差需另验。"),
    "wd_title": rule("heading text", "核对内嵌强调样式。"),
    "wd_text_block": rule("text heading", "安全文本、内嵌图，短代码须独立映射。"),
    "wd_button": rule("button", fields=["style", "color"]),
    "wd_image_or_svg": rule("image", fields=["image"]),
    "wd_banner": rule("container image heading button", "核对悬浮及背景图裁切。"),
    "wd_infobox": rule("container image heading text", "核对图形及链接。"),
    "wd_list": rule("container text", "图标及内联样式需另验。"),
    "wd_video": rule("image", "仅使用本地封面，不加载外站播放器。"),
    "wd_product_categories": rule("container image text", "分类图与数量按来源目录，需核对分类归属。"),
    "wd_products": rule(
        "productList",
        "指定商品、筛选和动态排序必须逐项核对。",
        fields=["taxonomies", "include"],
    ),
    "wd_products_tabs": rule("tabs productList", "各页签需分别核对动态筛选。"),
    "wd_image_hotspot": rule("productHotspot", "便携包不允许写 productId，热点绑定待核验。"),
    "wd_nested_carousel": rule("slider", "通用轮播每屏项数只支持整数。"),
    "wd_infobox_carousel": rule("slider container", "通用轮播每屏项数只支持整数。"),
    "wd_banner_carousel": rule("slider container", "通用轮播每屏项数只支持整数。"),
    "wd_accordion": rule("accordion"),
    "wd_toggle": rule("accordion container", "响应式开合按对应设备渲染。"),
    "wd_team_member": rule("container image text", "社交账号需另验。"),
    "wd_extra_menu_list": rule("nav", "链接需核对。"),
    "wd_social_buttons": rule("social_buttons", "外部账号和分享需另验。"),
    "wd_blog": rule("container", "仅保留导入文章清单，未绑定 WP 动态查询。"),
    "wd_images_gallery": rule("container image", "灯箱交互需另验。"),
    "wd_wishlist": rule("productplan", "本站清单不迁移访客历史。"),
    "wd_compare": rule("cartIcon", "对比功能需另验。"),
    "wd_marquee": rule("marquee"),
    "wd_contact_form_7": rule("form", "字段转原生表单，邮件投递未接入。"),
    "wd_mailchimp": rule("form", "保留订阅字段，营销账号未接入。"),
    "wd_counter": rule("counter"),
    "wd_testimonials": rule("container slider", "保留证言、身份及头像，核对版式。"),
    "wd_menu_price": rule("container text"),
    "wd_table": rule("table", "保留表格结构，核对单元格样式。"),
    "wd_tabs": rule("tabs"),
    "wd_products_brands": rule(
        "container image slider", "保留来源品牌目录及商标，不假定品牌与商品已经关联。"
    ),
    "wd_mega_menu": rule("nav", "菜单块和悬浮面板需另验。"),
    "wd_search": rule("searchResults", "按静态站内索引检索。"),
    "wd_wc_hook": rule(blocked="WooCommerce 钩子不在原生编译期执行。", fields=["hook"]),
    "html": rule(blocked="禁止移植未经解析的外站 HTML 或脚本。", fields=["html"]),
    "shortcode": rule(blocked="未识别的 WP 短代码不可执行。", fields=["shortcode"]),
}
for _kind in (
    "billing_details_form",
    "shipping_details_from",
    "order_review",
    "payment_methods",
    "coupon_form",
    "login_form",
):
    WIDGET_TYPES["wd_checkout_" + _kind] = rule(
        blocked="来源为独立结算分区，本站 checkoutForm 是整表，不能重复生成或覆盖原布局。"
    )


INTEGRATION_TYPES = {
    "native-inline-nav-panel": rule(
        "nav",
        "本地键与原生子树绑定，支持两级菜单、自动/通栏/像素宽度。侧栏定位、滚动高度和移动页签仍需核对。",
        fields=[
            "_menu_item_block",
            "_menu_item_html_block",
            "_menu_item_html_block_id",
        ],
    ),
    "source-template-portability": rule(
        blocked="来源条件模板/弹窗的规则与业务引用尚无已验收的可移植原生映射。",
        fields=["conditions", "conditionSource"],
    ),
}


def capability_manifest():
    return deepcopy(
        {
            "widgets": WIDGET_TYPES,
            "headers": HEADER_TYPES,
            "layouts": LAYOUT_TYPES,
            "integrations": INTEGRATION_TYPES,
        }
    )


def assess_component(domain, kind, settings=None):
    registry = {
        "widget": WIDGET_TYPES,
        "header": HEADER_TYPES,
        "layout": LAYOUT_TYPES,
        "integration": INTEGRATION_TYPES,
    }[domain]
    result = deepcopy(registry.get(kind) or rule(blocked=f"未适配的组件 {domain}/{kind}"))
    p = settings or {}

    def reject(field, reason):
        result["status"] = "blocked"
        result["limits"].append(reason)
        if field not in result["blockingFields"]:
            result["blockingFields"].append(field)

    if p.get("__dynamic__"):
        reject("__dynamic__", "Elementor 动态标签需要按内容字段逐个绑定。")
    if domain == "layout":
        if p.get("container_type") not in (None, "", "flex", "flexbox"):
            reject(
                "container_type",
                "不支持的 Elementor 容器布局 " + str(p["container_type"]),
            )
        if p.get("background_background") in ("video", "slideshow"):
            result["status"] = "partial"
            result["limits"].append("仅结构候选保留来源静态背景或纯色及正文；视频/背景轮播待接入。")
    elif domain == "header" and kind == "HTMLBlock" and not p.get("block_id"):
        reject("block_id", "未指定来源内容区块。")
    elif domain == "widget":
        if kind in ("wd_sidebar", "sidebar") and not (p.get("sidebar_name") or p.get("sidebar")):
            reject(
                "sidebar_name" if kind == "wd_sidebar" else "sidebar",
                "没有指定来源侧栏。",
            )
        if kind == "wd_products" and p.get("post_type") not in (
            None,
            "",
            "ids",
            "products",
            "featured",
            "recently_viewed",
        ):
            reject("post_type", "未映射的商品查询 " + str(p["post_type"]))
        if kind == "wd_instagram" and not p.get("images"):
            reject("images", "社交数据没有本地图库来源。")
        if kind == "wd_popup" and not str(p.get("content") or "").isdigit():
            reject("content", "未指定本地弹窗内容区块。")
        if kind == "wd_single_product_meta" and p.get("show_tags", "yes") == "yes":
            reject("show_tags", "缺少可用的当前商品标签列表字段。")
        if kind == "wd_products" and len(p.get("taxonomies") or []) > 1:
            reject("taxonomies", "组合分类不等价于单一分类。")
        if kind == "image" and not (p.get("image") or {}).get("id"):
            reject("image", "缺少本地媒体 ID。")
        if kind == "wd_counter" and not re.fullmatch(
            r"[+-]?\d+(\.\d+)?", str(p.get("value", "")).replace(",", "")
        ):
            reject("value", "计数器缺少可解析的数值。")
    return {
        **result,
        "domain": domain,
        "type": kind,
        "reason": " ".join(result["limits"]),
    }
