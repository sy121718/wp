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
    FOR p IN SELECT id FROM public.projects LOOP
        -- 1. 商品详情模板（含单品附加区块槽位、当前商品关联推荐与评论）
        IF NOT EXISTS (SELECT 1 FROM public.content_templates
                       WHERE project_id = p.id AND entity_type = 'product' AND template_role = 'detail') THEN
            v_tpl := gen_random_uuid();
            v_ver := gen_random_uuid();
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pd-section","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"pd-main-grid","type":"core.container","props":{"tag":"div","layout":{"engine":"grid","grid":{"columns":{"desktop":2,"tablet":2,"mobile":1},"columnGap":"2rem","rowGap":"2rem"}}},"children":[{"id":"pd-gallery","type":"core.productGallery","props":{"dataMode":"current","thumbPos":"bottom","mainRatio":"1:1","enableZoom":true,"enableLightbox":true}},{"id":"pd-buy-col","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.25rem"}}},"children":[{"id":"pd-summary","type":"core.productSummary","props":{"dataMode":"current","titleTag":"h1","currency":"¥","showCategory":true,"showBrand":true,"showRating":true,"showSku":true,"showExcerpt":true,"showShare":true,"showGuarantees":true,"guarantees":[{"icon":"truck","label":"顺丰包邮 48 小时发货"},{"icon":"shield","label":"7 天无理由退换"}]}},{"id":"pd-selector","type":"core.productSelector","props":{"swatchStyle":"pill","optionsField":"product.options","variantsField":"product.variants","currency":"¥"}},{"id":"pd-atc","type":"core.addToCart","props":{"showQuantity":true,"showBuyNow":true}}]}]},{"id":"pd-tabs","type":"core.productTabsSection","props":{"dataMode":"current","navStyle":"underline","tabs":[{"title":"商品详情","source":"description"},{"title":"规格参数","source":"specs"},{"title":"售后保障","source":"custom","content":"<p>品牌官方正品直供，支持 7 天无理由退换货。</p>"}]}},{"id":"pd-extra-slot","type":"core.entityExtraSlot","props":{}},{"id":"pd-related-heading","type":"core.heading","props":{"text":"相关推荐","tag":"h2"}},{"id":"pd-related","type":"core.productList","props":{"dataMode":"collection","collectionSource":"content:product","relatedTo":"current","collectionLimit":4,"columns":"4","titleField":"item.name","imageField":"item.images","priceField":"item.priceRange","linkField":"item.slug"}},{"id":"pd-comments","type":"core.entityComments","props":{"dataMode":"current"}}]}]}'::jsonb;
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
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"art-section","type":"core.container","props":{"tag":"article","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"art-header","type":"core.articleHeader","props":{"dataMode":"current","layout":"stacked","titleTag":"h1","showCategory":true,"showExcerpt":true,"showAuthor":true,"showDate":true,"showReadTime":true,"showImage":true,"showShare":true}},{"id":"art-body-grid","type":"core.container","props":{"tag":"div","layout":{"engine":"grid","grid":{"columns":{"desktop":2,"tablet":1,"mobile":1},"preset":{"desktop":"2-1"},"columnGap":"2rem","rowGap":"2rem"}}},"children":[{"id":"art-content","type":"core.articleContent","props":{"dataMode":"current","showReadingBar":true}},{"id":"art-toc","type":"core.articleToc","props":{"dataMode":"current","sticky":true,"maxDepth":3}}]},{"id":"art-author","type":"core.authorBox","props":{"dataMode":"current"}},{"id":"art-postnav","type":"core.postNav","props":{"dataMode":"current","showThumb":true}},{"id":"art-related-heading","type":"core.heading","props":{"text":"延伸阅读","tag":"h2"}},{"id":"art-related","type":"core.articleList","props":{"dataMode":"collection","collectionSource":"content:article","category":"current","collectionLimit":3,"columns":"3","display":"grid"}},{"id":"art-comments","type":"core.entityComments","props":{"dataMode":"current"}}]}]}'::jsonb;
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
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"hdr-wrap","type":"core.container","props":{"tag":"header","layout":{"engine":"flex","flex":{"direction":"row","align":"center","justify":"between","gap":"1rem"}}},"children":[{"id":"hdr-brand","type":"core.heading","props":{"text":"品牌官网","tag":"h3"}},{"id":"hdr-nav","type":"core.nav","props":{"orientation":"horizontal","items":[{"label":"首页","url":"/"},{"label":"商品","url":"/shop"},{"label":"文章","url":"/articles"}]}},{"id":"hdr-cart","type":"core.cartIcon","props":{"mode":"drawer","showCount":true}}]}]}'::jsonb;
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
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pa-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"pa-title","type":"core.heading","props":{"text":"全部商品","tag":"h1"}},{"id":"pa-explorer","type":"core.catalogExplorer","props":{"dataMode":"collection","heading":"精选商品目录","filterPos":"sidebar","defaultCols":"3","currency":"¥","showPriceFilter":true,"showSaleOnly":true}}]}]}'::jsonb;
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
            v_doc := '{"settings":{"layout":{"mode":"full"}},"root":[{"id":"aa-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"aa-title","type":"core.heading","props":{"text":"资讯专栏","tag":"h1"}},{"id":"aa-list","type":"core.articleList","props":{"dataMode":"collection","collectionSource":"content:article","display":"paged","pageSize":9,"columns":"3","showCategoryFilter":true}}]}]}'::jsonb;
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
