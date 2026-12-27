-- 工程级默认内容模板套装：由 schema.Apply 启动期按工程与 (entity_type, template_role) 幂等补齐。
-- 仅在目标工程尚无对应 (entity_type, template_role) 模板时插入；已有同类型同角色模板则跳过。
-- 所有 JSON 均经 internal/pipeline/defaults_sql_contract_test.go 执行 ParsePage + ValidatePage 验证。
DO $$
DECLARE
    p record;
    v_tpl uuid;
    v_ver uuid;
    v_doc jsonb;
BEGIN
    -- 单体模式开箱即用：尚无站点工程时自动创建唯一默认本站，
    -- 后续默认内容模板与各业务模块无需手工建工程即可直接使用；
    -- 未来扩展多站点时只需新增站点工程即可自动亮出切换入口。
    IF NOT EXISTS (SELECT 1 FROM public.projects) THEN
        INSERT INTO public.projects (id, name, settings, create_time, update_time)
        VALUES ('00000000-0000-0000-0000-000000000001'::uuid, '默认站点', '{}'::jsonb, now(), now())
        ON CONFLICT (id) DO NOTHING;
    END IF;

    FOR p IN SELECT id FROM public.projects LOOP
        -- 1. 商品详情模板（含单品附加区块槽位、当前商品关联推荐与评论）
        IF NOT EXISTS (SELECT 1 FROM public.content_templates
                       WHERE project_id = p.id AND entity_type = 'product' AND template_role = 'detail') THEN
            v_tpl := gen_random_uuid();
            v_ver := gen_random_uuid();
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pd-section","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"pd-crumb","type":"core.breadcrumb","props":{"homeLabel":"首页","jsonLd":true}},{"id":"pd-main-grid","type":"core.container","props":{"tag":"div","layout":{"engine":"grid","grid":{"columns":{"desktop":2,"tablet":2,"mobile":1},"columnGap":"2rem","rowGap":"2rem"}}},"children":[{"id":"pd-gallery","type":"core.productGallery","props":{"dataMode":"current","thumbPos":"bottom","mainRatio":"1:1","enableZoom":true,"enableLightbox":true}},{"id":"pd-buy-col","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.25rem"}}},"children":[{"id":"pd-title","type":"core.heading","props":{"text":"商品名称","tag":"h1"},"bindings":{"text":{"field":"product.name"}}},{"id":"pd-subtitle","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"product.subtitle","hideWhenEmpty":true}}},{"id":"pd-price-row","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"row","gap":"0.75rem","wrap":true,"align":"center"}}},"children":[{"id":"pd-price","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"¥0.00","advanced":{"fontSize":{"desktop":"1.5rem"}}},"bindings":{"text":{"field":"product.priceRange","before":"¥"}}},{"id":"pd-compare","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"product.comparePrice","before":"原价 ¥","hideWhenEmpty":true}}}]},{"id":"pd-meta-row","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"row","gap":"1rem","wrap":true,"align":"center"}}},"children":[{"id":"pd-sku","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"product.sku","before":"SKU ","hideWhenEmpty":true}}},{"id":"pd-brand","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"product.brandName","before":"品牌 ","hideWhenEmpty":true}}},{"id":"pd-category","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"product.categoryName","before":"分类 ","hideWhenEmpty":true}}},{"id":"pd-rating","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"product.rating","before":"评分 ","hideWhenEmpty":true}}}]},{"id":"pd-selector","type":"core.productSelector","props":{"productSource":"current","swatchStyle":"pill","optionsField":"product.options","variantsField":"product.variants","currency":"¥"}},{"id":"pd-atc","type":"core.addToCart","props":{"showQuantity":true,"showBuyNow":true}}]}]},{"id":"pd-detail-title","type":"core.heading","props":{"text":"商品详情","tag":"h2"}},{"id":"pd-description","type":"core.text","props":{"mode":"richtext","text":""},"bindings":{"text":{"field":"product.description","hideWhenEmpty":true}}},{"id":"pd-specs","type":"core.productSpecs","props":{"dataMode":"current","layout":"table","emptyText":"暂无参数"}},{"id":"pd-extra","type":"core.entityExtraSlot","props":{}},{"id":"pd-related-title","type":"core.heading","props":{"text":"相关推荐","tag":"h2"}},{"id":"pd-related","type":"core.collectionLoop","props":{"source":"content:product","columns":4,"limit":4,"emptyMode":"hide","emptyText":"暂无相关商品","filter":{"relatedTo":"current"},"pageSize":0},"children":[{"id":"pd-card","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"0.75rem"}}},"children":[{"id":"pd-card-img","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"商品图"},"bindings":{"src":{"field":"product.defaultImage","hideWhenEmpty":true}}},{"id":"pd-card-title","type":"core.heading","props":{"text":"商品名称","tag":"h3"},"bindings":{"text":{"field":"product.name"}}},{"id":"pd-card-price","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"¥0.00"},"bindings":{"text":{"field":"product.priceRange","before":"¥"}}}]}]},{"id":"pd-comments","type":"core.entityComments","props":{"dataMode":"current"}}]}]}'::jsonb;
            INSERT INTO public.content_templates
                (id, project_id, name, entity_type, draft_document, draft_version, current_version_id,
                 create_time, update_time, is_default, template_role)
            VALUES (v_tpl, p.id, '商品详情页', 'product', v_doc, 1, v_ver, now(), now(), false, 'detail');
            INSERT INTO public.content_template_versions
                (id, template_id, version, document, source_hash, created_by, create_time)
            VALUES (v_ver, v_tpl, 1, v_doc, encode(sha256(v_doc::text::bytea), 'hex'),
                    '00000000-0000-0000-0000-000000000000'::uuid, now());
        END IF;

        -- 2. 文章详情模板（含同分类延伸阅读推荐）
        IF NOT EXISTS (SELECT 1 FROM public.content_templates
                       WHERE project_id = p.id AND entity_type = 'article' AND template_role = 'detail') THEN
            v_tpl := gen_random_uuid();
            v_ver := gen_random_uuid();
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"art-section","type":"core.container","props":{"tag":"article","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"art-crumb","type":"core.breadcrumb","props":{"homeLabel":"首页","jsonLd":true}},{"id":"art-title","type":"core.heading","props":{"text":"文章标题","tag":"h1"},"bindings":{"text":{"field":"article.title"}}},{"id":"art-excerpt","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"","advanced":{"fontSize":{"desktop":"1.125rem"}}},"bindings":{"text":{"field":"article.excerpt","hideWhenEmpty":true}}},{"id":"art-meta-row","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"row","gap":"1rem","wrap":true,"align":"center"}}},"children":[{"id":"art-author","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"article.author","before":"作者 ","hideWhenEmpty":true}}},{"id":"art-date","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"article.publishedAt","hideWhenEmpty":true}}},{"id":"art-reading","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"article.readingMinutes","before":"阅读 ","after":" 分钟","hideWhenEmpty":true}}}]},{"id":"art-cover","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"封面图"},"bindings":{"src":{"field":"article.featuredImage","hideWhenEmpty":true}}},{"id":"art-body-grid","type":"core.container","props":{"tag":"div","layout":{"engine":"grid","grid":{"columns":{"desktop":2,"tablet":1,"mobile":1},"columnGap":"2rem","rowGap":"2rem"}}},"children":[{"id":"art-content","type":"core.articleContent","props":{"dataMode":"current","showReadingBar":true}},{"id":"art-toc","type":"core.articleToc","props":{"dataMode":"current","sticky":true,"maxDepth":3}}]},{"id":"art-tags","type":"core.articleTags","props":{"dataMode":"current"}},{"id":"art-postnav","type":"core.postNav","props":{"dataMode":"current","showThumb":true}},{"id":"art-author-divider","type":"core.divider","props":{"kind":"text","text":"关于作者"}},{"id":"art-author-box","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"0.5rem"}}},"children":[{"id":"art-author-avatar","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"作者头像"},"bindings":{"src":{"field":"article.authorAvatar","hideWhenEmpty":true}}},{"id":"art-author-name","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"","advanced":{"fontWeight":{"desktop":"600"}}},"bindings":{"text":{"field":"article.author","hideWhenEmpty":true}}},{"id":"art-author-bio","type":"core.text","props":{"mode":"richtext","text":""},"bindings":{"text":{"field":"article.authorBio","hideWhenEmpty":true}}}]},{"id":"art-related-title","type":"core.heading","props":{"text":"延伸阅读","tag":"h2"}},{"id":"art-related","type":"core.collectionLoop","props":{"source":"content:article","columns":3,"limit":3,"emptyMode":"hide","emptyText":"暂无相关文章","filter":{"category":"current"},"pageSize":0},"children":[{"id":"aa-card","type":"core.container","props":{"tag":"article","layout":{"engine":"flex","flex":{"direction":"column","gap":"0.75rem"}}},"children":[{"id":"aa-card-img","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"文章封面"},"bindings":{"src":{"field":"article.featuredImage","hideWhenEmpty":true}}},{"id":"aa-card-cat","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"分类"},"bindings":{"text":{"field":"article.category","hideWhenEmpty":true}}},{"id":"aa-card-title","type":"core.heading","props":{"text":"文章标题","tag":"h3"},"bindings":{"text":{"field":"article.title"}}},{"id":"aa-card-excerpt","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"摘要","lineClamp":3},"bindings":{"text":{"field":"article.excerpt","hideWhenEmpty":true}}}]}]},{"id":"art-comments","type":"core.entityComments","props":{"dataMode":"current"}}]}]}'::jsonb;
            INSERT INTO public.content_templates
                (id, project_id, name, entity_type, draft_document, draft_version, current_version_id,
                 create_time, update_time, is_default, template_role)
            VALUES (v_tpl, p.id, '文章详情页', 'article', v_doc, 1, v_ver, now(), now(), false, 'detail');
            INSERT INTO public.content_template_versions
                (id, template_id, version, document, source_hash, created_by, create_time)
            VALUES (v_ver, v_tpl, 1, v_doc, encode(sha256(v_doc::text::bytea), 'hex'),
                    '00000000-0000-0000-0000-000000000000'::uuid, now());
        END IF;

        -- 3. 默认页眉结构模板
        IF NOT EXISTS (SELECT 1 FROM public.content_templates
                       WHERE project_id = p.id AND entity_type = 'header' AND template_role = 'detail') THEN
            v_tpl := gen_random_uuid();
            v_ver := gen_random_uuid();
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"hdr-wrap","type":"core.container","props":{"tag":"header","layout":{"engine":"flex","flex":{"direction":"row","align":"center","justify":"between","gap":"1rem"}}},"children":[{"id":"hdr-brand","type":"core.heading","props":{"text":"品牌官网","tag":"h3"}},{"id":"hdr-nav","type":"core.nav","props":{"orientation":"horizontal","mobileCollapse":true,"collapseAt":"tablet","mobileMode":"drawer-left","advanced":{"order":{"tablet":"-1","mobile":"-1"}},"items":[{"label":"首页","url":"/"},{"label":"商品","url":"/shop"},{"label":"文章","url":"/articles"}]}},{"id":"hdr-cart","type":"core.cartIcon","props":{"mode":"drawer","showCount":true}}]}]}'::jsonb;
            INSERT INTO public.content_templates
                (id, project_id, name, entity_type, draft_document, draft_version, current_version_id,
                 create_time, update_time, is_default, template_role)
            VALUES (v_tpl, p.id, '默认页眉', 'header', v_doc, 1, v_ver, now(), now(), false, 'detail');
            INSERT INTO public.content_template_versions
                (id, template_id, version, document, source_hash, created_by, create_time)
            VALUES (v_ver, v_tpl, 1, v_doc, encode(sha256(v_doc::text::bytea), 'hex'),
                    '00000000-0000-0000-0000-000000000000'::uuid, now());
        END IF;

        -- 4. 默认页脚结构模板
        IF NOT EXISTS (SELECT 1 FROM public.content_templates
                       WHERE project_id = p.id AND entity_type = 'footer' AND template_role = 'detail') THEN
            v_tpl := gen_random_uuid();
            v_ver := gen_random_uuid();
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ftr-wrap","type":"core.container","props":{"tag":"footer","layout":{"engine":"flex","flex":{"direction":"column","gap":"1rem","align":"center"}}},"children":[{"id":"ftr-nav","type":"core.nav","props":{"orientation":"horizontal","items":[{"label":"关于我们","url":"/about"},{"label":"隐私政策","url":"/privacy"},{"label":"联系我们","url":"/contact"}]}},{"id":"ftr-div","type":"core.divider","props":{}},{"id":"ftr-copy","type":"core.text","props":{"text":"© 2026 版权所有"}}]}]}'::jsonb;
            INSERT INTO public.content_templates
                (id, project_id, name, entity_type, draft_document, draft_version, current_version_id,
                 create_time, update_time, is_default, template_role)
            VALUES (v_tpl, p.id, '默认页脚', 'footer', v_doc, 1, v_ver, now(), now(), false, 'detail');
            INSERT INTO public.content_template_versions
                (id, template_id, version, document, source_hash, created_by, create_time)
            VALUES (v_ver, v_tpl, 1, v_doc, encode(sha256(v_doc::text::bytea), 'hex'),
                    '00000000-0000-0000-0000-000000000000'::uuid, now());
        END IF;

        -- 5. 默认全站弹窗模板
        IF NOT EXISTS (SELECT 1 FROM public.content_templates
                       WHERE project_id = p.id AND entity_type = 'popup' AND template_role = 'detail') THEN
            v_tpl := gen_random_uuid();
            v_ver := gen_random_uuid();
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pop-dialog","type":"core.dialog","props":{"modalId":"sitePromoPopup","title":"新客专属礼遇","content":"订阅即享首单专属优惠与上新通知。","hideTrigger":true,"triggerMode":"delay","triggerDelaySec":5,"frequencyMode":"session","overlay":true,"closeText":"暂不需要"},"children":[{"id":"pop-cta","type":"core.button","props":{"text":"立即选购","action":"internal","value":"/shop"}}]}]}'::jsonb;
            INSERT INTO public.content_templates
                (id, project_id, name, entity_type, draft_document, draft_version, current_version_id,
                 create_time, update_time, is_default, template_role)
            VALUES (v_tpl, p.id, '首单营销弹窗', 'popup', v_doc, 1, v_ver, now(), now(), false, 'detail');
            INSERT INTO public.content_template_versions
                (id, template_id, version, document, source_hash, created_by, create_time)
            VALUES (v_ver, v_tpl, 1, v_doc, encode(sha256(v_doc::text::bytea), 'hex'),
                    '00000000-0000-0000-0000-000000000000'::uuid, now());
        END IF;

        -- 6. 商品目录归档模板
        IF NOT EXISTS (SELECT 1 FROM public.content_templates
                       WHERE project_id = p.id AND entity_type = 'product' AND template_role = 'archive') THEN
            v_tpl := gen_random_uuid();
            v_ver := gen_random_uuid();
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pa-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"pa-title","type":"core.heading","props":{"text":"商品列表","tag":"h1"}},{"id":"pa-intro","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"按分类浏览全部商品"}},{"id":"pa-loop","type":"core.collectionLoop","props":{"source":"content:product","columns":4,"limit":24,"pageSize":12,"emptyText":"暂无商品","emptyMode":"text","sortBy":"createdAt","sortDir":"desc"},"children":[{"id":"pd-card","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"0.75rem"}}},"children":[{"id":"pd-card-img","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"商品图"},"bindings":{"src":{"field":"product.defaultImage","hideWhenEmpty":true}}},{"id":"pd-card-title","type":"core.heading","props":{"text":"商品名称","tag":"h3"},"bindings":{"text":{"field":"product.name"}}},{"id":"pd-card-price","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"¥0.00"},"bindings":{"text":{"field":"product.priceRange","before":"¥"}}}]}]}]}]}'::jsonb;
            INSERT INTO public.content_templates
                (id, project_id, name, entity_type, draft_document, draft_version, current_version_id,
                 create_time, update_time, is_default, template_role)
            VALUES (v_tpl, p.id, '商品目录页', 'product', v_doc, 1, v_ver, now(), now(), false, 'archive');
            INSERT INTO public.content_template_versions
                (id, template_id, version, document, source_hash, created_by, create_time)
            VALUES (v_ver, v_tpl, 1, v_doc, encode(sha256(v_doc::text::bytea), 'hex'),
                    '00000000-0000-0000-0000-000000000000'::uuid, now());
        END IF;

        -- 7. 文章列表归档模板
        IF NOT EXISTS (SELECT 1 FROM public.content_templates
                       WHERE project_id = p.id AND entity_type = 'article' AND template_role = 'archive') THEN
            v_tpl := gen_random_uuid();
            v_ver := gen_random_uuid();
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"aa-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"aa-title","type":"core.heading","props":{"text":"文章列表","tag":"h1"}},{"id":"aa-intro","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"最新发布与深度长文"}},{"id":"aa-loop","type":"core.collectionLoop","props":{"source":"content:article","columns":3,"limit":18,"pageSize":9,"emptyText":"暂无文章","emptyMode":"text","sortBy":"publishedAt","sortDir":"desc"},"children":[{"id":"aa-card","type":"core.container","props":{"tag":"article","layout":{"engine":"flex","flex":{"direction":"column","gap":"0.75rem"}}},"children":[{"id":"aa-card-img","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"文章封面"},"bindings":{"src":{"field":"article.featuredImage","hideWhenEmpty":true}}},{"id":"aa-card-cat","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"分类"},"bindings":{"text":{"field":"article.category","hideWhenEmpty":true}}},{"id":"aa-card-title","type":"core.heading","props":{"text":"文章标题","tag":"h3"},"bindings":{"text":{"field":"article.title"}}},{"id":"aa-card-excerpt","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"摘要","lineClamp":3},"bindings":{"text":{"field":"article.excerpt","hideWhenEmpty":true}}}]}]},{"id":"aa-end","type":"core.divider","props":{"kind":"none"}}]}]}'::jsonb;
            INSERT INTO public.content_templates
                (id, project_id, name, entity_type, draft_document, draft_version, current_version_id,
                 create_time, update_time, is_default, template_role)
            VALUES (v_tpl, p.id, '文章列表页', 'article', v_doc, 1, v_ver, now(), now(), false, 'archive');
            INSERT INTO public.content_template_versions
                (id, template_id, version, document, source_hash, created_by, create_time)
            VALUES (v_ver, v_tpl, 1, v_doc, encode(sha256(v_doc::text::bytea), 'hex'),
                    '00000000-0000-0000-0000-000000000000'::uuid, now());
        END IF;

        -- 8. 购物车模板
        IF NOT EXISTS (SELECT 1 FROM public.content_templates
                       WHERE project_id = p.id AND entity_type = 'commerce' AND template_role = 'cart') THEN
            v_tpl := gen_random_uuid();
            v_ver := gen_random_uuid();
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"cart-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"cart-title","type":"core.heading","props":{"text":"购物车","tag":"h1"}},{"id":"cart-main","type":"core.cartIcon","props":{"mode":"inline","showLabel":true,"showCount":true}}]}]}'::jsonb;
            INSERT INTO public.content_templates
                (id, project_id, name, entity_type, draft_document, draft_version, current_version_id,
                 create_time, update_time, is_default, template_role)
            VALUES (v_tpl, p.id, '购物车页', 'commerce', v_doc, 1, v_ver, now(), now(), false, 'cart');
            INSERT INTO public.content_template_versions
                (id, template_id, version, document, source_hash, created_by, create_time)
            VALUES (v_ver, v_tpl, 1, v_doc, encode(sha256(v_doc::text::bytea), 'hex'),
                    '00000000-0000-0000-0000-000000000000'::uuid, now());
        END IF;

        -- 9. 结算页模板
        IF NOT EXISTS (SELECT 1 FROM public.content_templates
                       WHERE project_id = p.id AND entity_type = 'commerce' AND template_role = 'checkout') THEN
            v_tpl := gen_random_uuid();
            v_ver := gen_random_uuid();
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"chk-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"chk-title","type":"core.heading","props":{"text":"订单结算","tag":"h1"}},{"id":"chk-main","type":"core.checkoutForm","props":{"submitLabel":"提交订单"}}]}]}'::jsonb;
            INSERT INTO public.content_templates
                (id, project_id, name, entity_type, draft_document, draft_version, current_version_id,
                 create_time, update_time, is_default, template_role)
            VALUES (v_tpl, p.id, '订单结算页', 'commerce', v_doc, 1, v_ver, now(), now(), false, 'checkout');
            INSERT INTO public.content_template_versions
                (id, template_id, version, document, source_hash, created_by, create_time)
            VALUES (v_ver, v_tpl, 1, v_doc, encode(sha256(v_doc::text::bytea), 'hex'),
                    '00000000-0000-0000-0000-000000000000'::uuid, now());
        END IF;

        -- 10. 我的订单页模板
        IF NOT EXISTS (SELECT 1 FROM public.content_templates
                       WHERE project_id = p.id AND entity_type = 'commerce' AND template_role = 'orders') THEN
            v_tpl := gen_random_uuid();
            v_ver := gen_random_uuid();
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ord-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"ord-title","type":"core.heading","props":{"text":"我的订单","tag":"h1"}},{"id":"ord-main","type":"core.orderList","props":{}}]}]}'::jsonb;
            INSERT INTO public.content_templates
                (id, project_id, name, entity_type, draft_document, draft_version, current_version_id,
                 create_time, update_time, is_default, template_role)
            VALUES (v_tpl, p.id, '我的订单页', 'commerce', v_doc, 1, v_ver, now(), now(), false, 'orders');
            INSERT INTO public.content_template_versions
                (id, template_id, version, document, source_hash, created_by, create_time)
            VALUES (v_ver, v_tpl, 1, v_doc, encode(sha256(v_doc::text::bytea), 'hex'),
                    '00000000-0000-0000-0000-000000000000'::uuid, now());
        END IF;

        -- 10b. 会员中心页模板
        IF NOT EXISTS (SELECT 1 FROM public.content_templates
                       WHERE project_id = p.id AND entity_type = 'commerce' AND template_role = 'account') THEN
            v_tpl := gen_random_uuid();
            v_ver := gen_random_uuid();
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"acc-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"acc-title","type":"core.heading","props":{"text":"会员中心","tag":"h1"}},{"id":"acc-main","type":"core.userForms","props":{"mode":"account"}},{"id":"acc-orders","type":"core.orderList","props":{}}]}]}'::jsonb;
            INSERT INTO public.content_templates
                (id, project_id, name, entity_type, draft_document, draft_version, current_version_id,
                 create_time, update_time, is_default, template_role)
            VALUES (v_tpl, p.id, '会员中心页', 'commerce', v_doc, 1, v_ver, now(), now(), false, 'account');
            INSERT INTO public.content_template_versions
                (id, template_id, version, document, source_hash, created_by, create_time)
            VALUES (v_ver, v_tpl, 1, v_doc, encode(sha256(v_doc::text::bytea), 'hex'),
                    '00000000-0000-0000-0000-000000000000'::uuid, now());
        END IF;

        -- 11. 404 系统页模板
        IF NOT EXISTS (SELECT 1 FROM public.content_templates
                       WHERE project_id = p.id AND entity_type = 'system' AND template_role = '404') THEN
            v_tpl := gen_random_uuid();
            v_ver := gen_random_uuid();
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"nf-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1rem","align":"center"}}},"children":[{"id":"nf-title","type":"core.heading","props":{"text":"404 页面未找到","tag":"h1"}},{"id":"nf-desc","type":"core.text","props":{"text":"抱歉，您访问的页面可能已移动或不存在。"}},{"id":"nf-btn","type":"core.button","props":{"text":"返回首页","action":"internal","value":"/"}}]}]}'::jsonb;
            INSERT INTO public.content_templates
                (id, project_id, name, entity_type, draft_document, draft_version, current_version_id,
                 create_time, update_time, is_default, template_role)
            VALUES (v_tpl, p.id, '404 页面', 'system', v_doc, 1, v_ver, now(), now(), false, '404');
            INSERT INTO public.content_template_versions
                (id, template_id, version, document, source_hash, created_by, create_time)
            VALUES (v_ver, v_tpl, 1, v_doc, encode(sha256(v_doc::text::bytea), 'hex'),
                    '00000000-0000-0000-0000-000000000000'::uuid, now());
        END IF;

        -- 12. 站内搜索系统页模板
        IF NOT EXISTS (SELECT 1 FROM public.content_templates
                       WHERE project_id = p.id AND entity_type = 'system' AND template_role = 'search') THEN
            v_tpl := gen_random_uuid();
            v_ver := gen_random_uuid();
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"sch-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"sch-title","type":"core.heading","props":{"text":"站内搜索","tag":"h1"}},{"id":"sch-main","type":"core.searchResults","props":{"mode":"inline","placeholder":"输入关键词搜索商品与文章…","limit":10}}]}]}'::jsonb;
            INSERT INTO public.content_templates
                (id, project_id, name, entity_type, draft_document, draft_version, current_version_id,
                 create_time, update_time, is_default, template_role)
            VALUES (v_tpl, p.id, '全站搜索页', 'system', v_doc, 1, v_ver, now(), now(), false, 'search');
            INSERT INTO public.content_template_versions
                (id, template_id, version, document, source_hash, created_by, create_time)
            VALUES (v_ver, v_tpl, 1, v_doc, encode(sha256(v_doc::text::bytea), 'hex'),
                    '00000000-0000-0000-0000-000000000000'::uuid, now());
        END IF;
    END LOOP;
END $$;
