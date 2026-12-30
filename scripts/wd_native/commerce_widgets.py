"""活动内容模板以原生当前实体/集合绑定渲染，禁止用样例 SKU 或静态文案代替。"""

from layout import style
from source_layout import number, responsive


class CommerceWidgets:
    def current_text(self, p, field, *, tag="", prefix="", suffix="", size="16px", weight=400):
        if self.context != "template:single_product":
            raise ValueError("当前商品字段缺少商品详情上下文 " + field)
        node = self.l.text("", 16, tag, self.ink, weight=weight)
        style(node, fontSize=responsive(p, "typography_font_size", default=size))
        if field == "description":
            node["props"] = {
                "mode": "richtext",
                "text": "",
                "advanced": node["props"]["advanced"],
            }
        binding = {"field": "product." + field}
        if prefix:
            binding["before"] = prefix
        if suffix:
            binding["after"] = suffix
        if field != "name":
            binding["hideWhenEmpty"] = True
        node["bindings"] = {"text": binding}
        return node

    def map_wd_single_product_title(self, item, p):
        return self.current_text(p, "name", tag="h1", size="32px", weight=700)

    def map_wd_single_product_price(self, item, p):
        return self.current_text(p, "priceRange", prefix="$", size="23px", weight=600)

    def map_wd_single_product_content(self, item, p):
        return self.current_text(p, "description")

    def map_wd_single_product_short_description(self, item, p):
        return self.current_text(p, "subtitle")

    def map_wd_single_product_rating(self, item, p):
        return self.l.group(
            [
                self.current_text(p, "rating", suffix=" / 5"),
                self.current_text(p, "ratingCount", prefix="(", suffix=")"),
            ],
            gap=6,
            row=True,
        )

    def map_wd_single_product_meta(self, item, p):
        nodes = []
        for key, field, prefix, default in (
            ("show_sku", "sku", "SKU: ", "yes"),
            ("show_categories", "categoryName", "Category: ", "yes"),
            ("show_brand", "brandName", "Brand: ", ""),
        ):
            if p.get(key, default) == "yes":
                nodes.append(self.current_text(p, field, prefix=prefix))
        if not nodes:
            raise ValueError("元信息无可绑定字段")
        return self.l.group(nodes, gap=6, row=p.get("layout") == "inline")

    def map_wd_single_product_gallery(self, item, p):
        position = p.get("thumbnails_position") or self.options.get("thumbnails_position") or "bottom"
        return self.l.node(
            "productGallery",
            {
                "dataMode": "current",
                "thumbPos": position,
                "mainRatio": "auto",
                "enableZoom": True,
                "enableLightbox": True,
                "radius": self.l.radius,
            },
        )

    def map_wd_single_product_add_to_cart(self, item, p):
        selector = self.l.node(
            "productSelector",
            {
                "currency": "$",
                "optionsField": "product.options",
                "productSource": "current",
                "swatchStyle": "pill",
                "variantsField": "product.variants",
            },
        )
        add = self.l.node(
            "addToCart",
            {
                "showQuantity": True,
                "showBuyNow": p.get("show_buy_now") == "yes",
                "buyNowUrl": self.l.url("checkout"),
            },
        )
        return self.l.group([selector, add], gap=14)

    def map_wd_single_product_additional_info_table(self, item, p):
        return self.l.node("productSpecs", {"dataMode": "current", "layout": "table"})

    def map_wd_single_product_reviews(self, item, p):
        return self.l.node(
            "entityComments",
            {
                "dataMode": "current",
                "entityType": "product",
                "showRatingSummary": True,
                "loginUrl": self.l.url("login"),
            },
        )

    def map_wd_single_product_nav(self, item, p):
        return self.l.node(
            "productNav",
            {
                "dataMode": "current",
                "homeLabel": "Home",
                "homeUrl": self.l.url("home"),
                "showThumbs": True,
            },
        )

    def map_wd_single_product_tabs(self, item, p):
        tabs = []
        children = []
        for key, label, handler in (
            ("description", "Description", self.map_wd_single_product_content),
            (
                "additional_info",
                "Additional information",
                self.map_wd_single_product_additional_info_table,
            ),
            ("reviews", "Reviews", self.map_wd_single_product_reviews),
        ):
            if p.get("enable_" + key, "yes") == "yes":
                tabs.append({"id": key, "label": label})
                children.append(handler(item, p))
        if not tabs:
            raise ValueError("商品详情页签没有可用的内容")
        if p.get("layout") == "accordion":
            return self.l.node(
                "accordion",
                {"items": [{"id": t["id"], "title": t["label"]} for t in tabs]},
                children,
            )
        return self.l.node(
            "tabs",
            {"tabs": tabs, "navStyle": "underline", "activeColor": self.primary},
            children,
        )

    def map_wd_archive_products(self, item, p):
        if self.context != "template:shop_archive":
            raise ValueError("商品归档缺少动态商品列表上下文")
        result = self.l.listing()
        for key in (
            "toolbar",
            "filters",
            "filterPosition",
            "filterCollapse",
            "priceBounds",
        ):
            result["props"].pop(key, None)
        return result

    def map_wd_cart_totals(self, item, p):
        return self.l.node("cartIcon", {"mode": "summary"})

    def map_wd_my_account_login(self, item, p):
        return self.l.node("userForms", {"mode": "login", "next": self.l.url("account")})

    def map_wd_my_account_register(self, item, p):
        return self.l.node("userForms", {"mode": "register", "next": self.l.url("account")})

    def map_wd_my_account_lost_password(self, item, p):
        return self.l.node("userForms", {"mode": "forgot"})

    def map_wd_my_account_content(self, item, p):
        return self.l.node("userForms", {"mode": "account"})

    def map_wd_products_widget(self, item, p):
        query = p.get("show") or ""
        if query not in ("", "product_ids"):
            raise ValueError("无法绑定商品侧列条件 " + query)
        params = {
            "items_per_page": int(number(p.get("number"), 3)),
            "columns": 1,
            "columns_mobile": 1,
            "columns_tablet": 1,
        }
        if query == "product_ids":
            params.update(post_type="ids", include=p.get("include_products"))
        listing = self.map_wd_products(item, params)
        desc = str(p.get("order", "asc")).lower() == "desc"
        order = {
            "date": "newest" if desc else "oldest",
            "price": "priceDesc" if desc else "priceAsc",
        }
        key = p.get("orderby") or "date"
        if key == "rand" and self.scope == "structure":
            self.report["issues"].append(
                {
                    "source": item["id"],
                    "field": "orderby",
                    "severity": "error",
                    "reason": "来源随机排序没有动态等价实现，结构候选仅保留默认顺序。",
                }
            )
            listing["props"].pop("orderBy", None)
        elif key in order:
            listing["props"]["orderBy"] = order[key]
        else:
            raise ValueError(f"原生商品列表不支持来源排序 {key}")
        listing["props"].update(layout="list", cardSkin="compact")
        if p.get("title"):
            return self.l.group([self.label(p["title"], 18, tag="h3"), listing], gap=12)
        return listing
