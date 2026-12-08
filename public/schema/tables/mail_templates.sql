-- table: mail_templates（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase pre
CREATE SEQUENCE public.mail_templates_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.mail_templates (
    id bigint NOT NULL,
    template_key character varying(64) NOT NULL,
    locale character varying(16) DEFAULT ''::character varying NOT NULL,
    name character varying(100) NOT NULL,
    subject character varying(255) NOT NULL,
    body_html text DEFAULT ''::text NOT NULL,
    body_text text DEFAULT ''::text NOT NULL,
    variables text[] DEFAULT '{}'::text[] NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    create_time timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    update_time timestamp with time zone,
    body_json jsonb,
    body_compiled_html text DEFAULT ''::text NOT NULL,
    body_compiled_text text DEFAULT ''::text NOT NULL,
    version bigint DEFAULT 1 NOT NULL,
    is_system boolean DEFAULT false NOT NULL
);

ALTER SEQUENCE public.mail_templates_id_seq OWNED BY public.mail_templates.id;

ALTER TABLE ONLY public.mail_templates ALTER COLUMN id SET DEFAULT nextval('public.mail_templates_id_seq'::regclass);

CREATE UNIQUE INDEX idx_mail_templates_key_locale ON public.mail_templates USING btree (template_key, locale);

-- @phase constr
ALTER TABLE ONLY public.mail_templates
    ADD CONSTRAINT mail_templates_pkey PRIMARY KEY (id);

-- @phase comment
COMMENT ON COLUMN public.mail_templates.create_time IS '审计 DB-018：由 timestamp 统一为 timestamptz；历史值按会话时区解释';

COMMENT ON COLUMN public.mail_templates.update_time IS '审计 DB-018：由 timestamp 统一为 timestamptz；历史值按会话时区解释';

-- @phase data
INSERT INTO public.mail_templates VALUES
	(1, 'register_verify', '', '注册邮箱验证', '验证你的邮箱', '<div style="font-family:system-ui,-apple-system,Segoe UI,sans-serif;line-height:1.7;max-width:560px"><h2>验证你的邮箱</h2><p>{{.name}}，你好：</p><p>你的验证码是：</p><p style="font-size:28px;font-weight:700;letter-spacing:4px;margin:16px 0">{{.code}}</p><p>验证码 {{.expire_minutes}} 分钟内有效。如果这不是你本人的操作，忽略本邮件即可。</p><p style="color:#888;font-size:13px">本邮件由系统自动发送，请勿直接回复。</p></div>', '{{.name}}，你好：\n\n你的验证码是：{{.code}}\n\n验证码 {{.expire_minutes}} 分钟内有效。如果这不是你本人的操作，忽略本邮件即可。\n\n本邮件由系统自动发送，请勿直接回复。', '{name,code,expire_minutes}', 1, '2026-11-15 20:36:55.246825+08', NULL, NULL, '', ''),
	(2, 'welcome', '', '注册欢迎', '欢迎加入 {{.site_name}}', '<div style="font-family:system-ui,-apple-system,Segoe UI,sans-serif;line-height:1.7;max-width:560px"><h2>欢迎加入 {{.site_name}}</h2><p>{{.name}}，你好：</p><p>你的账号已经创建好了。之后可以用注册邮箱或用户名登录。</p><p style="color:#888;font-size:13px">本邮件由系统自动发送，请勿直接回复。</p></div>', '{{.name}}，你好：\n\n欢迎加入 {{.site_name}}。\n你的账号已经创建好了，之后可以用注册邮箱或用户名登录。\n\n本邮件由系统自动发送，请勿直接回复。', '{name,site_name}', 1, '2026-11-15 20:36:55.246825+08', NULL, NULL, '', ''),
	(3, 'password_reset', '', '密码重置', '重置你的密码', '<div style="font-family:system-ui,-apple-system,Segoe UI,sans-serif;line-height:1.7;max-width:560px"><h2>重置密码</h2><p>{{.name}}，你好：</p><p>你的密码重置验证码是：</p><p style="font-size:28px;font-weight:700;letter-spacing:4px;margin:16px 0">{{.code}}</p><p>验证码 {{.expire_minutes}} 分钟内有效。如果不是你本人申请，请忽略本邮件 —— 你的密码不会被改动。</p><p style="color:#888;font-size:13px">本邮件由系统自动发送，请勿直接回复。</p></div>', '{{.name}}，你好：\n\n你的密码重置验证码是：{{.code}}\n\n验证码 {{.expire_minutes}} 分钟内有效。如果不是你本人申请，请忽略本邮件 —— 你的密码不会被改动。\n\n本邮件由系统自动发送，请勿直接回复。', '{name,code,expire_minutes}', 1, '2026-11-15 20:36:55.246825+08', NULL, NULL, '', ''),
	(4, 'guest_account', '', '访客下单初始密码', '你的账号已创建', '<div style="font-family:system-ui,-apple-system,Segoe UI,sans-serif;line-height:1.7;max-width:560px"><h2>你的账号已创建</h2><p>{{.name}}，你好：</p><p>你在 {{.site_name}} 下单时，我们为你自动创建了账号，之后可以登录查看订单。</p><p>用户名：<b>{{.username}}</b></p><p>初始密码：<b style="font-size:18px;letter-spacing:2px">{{.password}}</b></p><p>为了账号安全，请登录后尽快修改密码。这个密码只发给你本人，我们不会以任何方式另行索取。</p><p style="color:#888;font-size:13px">本邮件由系统自动发送，请勿直接回复。</p></div>', '{{.name}}，你好：

你在 {{.site_name}} 下单时，我们为你自动创建了账号，之后可以登录查看订单。

用户名：{{.username}}
初始密码：{{.password}}

为了账号安全，请登录后尽快修改密码。这个密码只发给你本人，我们不会以任何方式另行索取。

本邮件由系统自动发送，请勿直接回复。', '{name,username,password,site_name}', 1, '2026-11-15 20:36:55.262406+08', NULL, NULL, '', ''),
	(5, 'order_confirmed', '', '订单确认通知', '您的订单 {{.order_no}} 已确认', '<div style="font-family:system-ui,-apple-system,Segoe UI,sans-serif;line-height:1.7;max-width:560px"><h2>感谢下单，您的订单已确认</h2><p>{{.name}}，您好：</p><p>您在 {{.site_name}} 提交的订单 <b>{{.order_no}}</b> 已确认，订单总额 <b>{{.total_amount}}</b>。</p><p>商品清单：{{.item_summary}}</p><p><a href="{{.order_url}}" style="display:inline-block;padding:10px 20px;background:#111827;color:#ffffff;text-decoration:none;border-radius:6px">查看订单详情</a></p><p style="color:#6b7280;font-size:13px">本邮件由系统自动发送，请勿直接回复。</p></div>', '{{.name}}，您好：

您在 {{.site_name}} 提交的订单 {{.order_no}} 已确认。
订单总额：{{.total_amount}}
商品清单：{{.item_summary}}

查看订单详情：{{.order_url}}', '{name,site_name,order_no,total_amount,item_summary,order_url}', 1, '2026-12-02 00:00:00+00', NULL, '{"schema":1,"root":{"key":"b_oc","type":"body","attrs":{"background-color":"#f4f5f6"},"children":[{"key":"s_oc","type":"section","attrs":{"background-color":"#ffffff","padding":"24px"},"children":[{"key":"c_oc","type":"column","children":[{"key":"t_oc_h","type":"text","attrs":{"font-size":"20px","font-weight":"700","color":"#111827","padding-bottom":"12px"},"text":"<h2>感谢下单，您的订单已确认</h2>"},{"key":"t_oc_p1","type":"text","attrs":{"font-size":"14px","color":"#374151","line-height":"1.7"},"text":"<p>{{.name}}，您好：</p><p>您在 {{.site_name}} 提交的订单 <strong>{{.order_no}}</strong> 已确认，实付总额 <strong>{{.total_amount}}</strong>。</p><p>商品清单：{{.item_summary}}</p>"},{"key":"d_oc","type":"divider","attrs":{"padding":"16px 0"}},{"key":"btn_oc","type":"button","attrs":{"href":"{{.order_url}}","background-color":"#111827","color":"#ffffff","border-radius":"6px","padding":"12px 24px"},"text":"查看订单详情"},{"key":"sp_oc","type":"spacer","attrs":{"height":"16"}},{"key":"t_oc_f","type":"text","attrs":{"font-size":"12px","color":"#6b7280"},"text":"本邮件由 {{.site_name}} 系统自动发送，请勿直接回复。"}]}]}]}}'::jsonb, '', ''),
	(6, 'order_shipped', '', '订单发货通知', '您的订单 {{.order_no}} 已发出', '<div style="font-family:system-ui,-apple-system,Segoe UI,sans-serif;line-height:1.7;max-width:560px"><h2>您的包裹已发出</h2><p>{{.name}}，您好：</p><p>您在 {{.site_name}} 的订单 <b>{{.order_no}}</b> 已交付承运商发运。</p><p>承运商：<b>{{.carrier}}</b><br/>运单号：<b>{{.tracking_no}}</b></p><p><a href="{{.tracking_url}}" style="display:inline-block;padding:10px 20px;background:#2563eb;color:#ffffff;text-decoration:none;border-radius:6px">追踪物流进度</a></p><p style="color:#6b7280;font-size:13px">本邮件由系统自动发送，请勿直接回复。</p></div>', '{{.name}}，您好：

您在 {{.site_name}} 的订单 {{.order_no}} 已发出。
承运商：{{.carrier}}
运单号：{{.tracking_no}}

追踪物流进度：{{.tracking_url}}', '{name,site_name,order_no,carrier,tracking_no,tracking_url}', 1, '2026-12-02 00:00:00+00', NULL, '{"schema":1,"root":{"key":"b_os","type":"body","attrs":{"background-color":"#f4f5f6"},"children":[{"key":"s_os","type":"section","attrs":{"background-color":"#ffffff","padding":"24px"},"children":[{"key":"c_os","type":"column","children":[{"key":"t_os_h","type":"text","attrs":{"font-size":"20px","font-weight":"700","color":"#111827","padding-bottom":"12px"},"text":"<h2>您的包裹已在途中</h2>"},{"key":"t_os_p1","type":"text","attrs":{"font-size":"14px","color":"#374151","line-height":"1.7"},"text":"<p>{{.name}}，您好：</p><p>订单 <strong>{{.order_no}}</strong> 已交付物流发运。</p><p>承运商：{{.carrier}}<br/>运单号：<strong>{{.tracking_no}}</strong></p>"},{"key":"d_os","type":"divider","attrs":{"padding":"16px 0"}},{"key":"btn_os","type":"button","attrs":{"href":"{{.tracking_url}}","background-color":"#2563eb","color":"#ffffff","border-radius":"6px","padding":"12px 24px"},"text":"实时追踪物流"},{"key":"sp_os","type":"spacer","attrs":{"height":"16"}},{"key":"t_os_f","type":"text","attrs":{"font-size":"12px","color":"#6b7280"},"text":"本邮件由 {{.site_name}} 系统自动发送，请勿直接回复。"}]}]}]}}'::jsonb, '', ''),
	(7, 'order_refunded', '', '订单退款完成通知', '订单 {{.order_no}} 退款已完成', '<div style="font-family:system-ui,-apple-system,Segoe UI,sans-serif;line-height:1.7;max-width:560px"><h2>退款已原路退回</h2><p>{{.name}}，您好：</p><p>您在 {{.site_name}} 的订单 <b>{{.order_no}}</b> 退款已处理完成，退款金额 <b>{{.refund_amount}}</b>。</p><p>退款原因：{{.refund_reason}}</p><p><a href="{{.order_url}}" style="display:inline-block;padding:10px 20px;background:#111827;color:#ffffff;text-decoration:none;border-radius:6px">查看订单与退款明细</a></p><p style="color:#6b7280;font-size:13px">实际到账时间取决于发卡行处理速度，请留意账单变动。</p></div>', '{{.name}}，您好：

您在 {{.site_name}} 的订单 {{.order_no}} 退款已完成。
退款金额：{{.refund_amount}}
退款原因：{{.refund_reason}}

查看订单与退款明细：{{.order_url}}', '{name,site_name,order_no,refund_amount,refund_reason,order_url}', 1, '2026-12-02 00:00:00+00', NULL, '{"schema":1,"root":{"key":"b_or","type":"body","attrs":{"background-color":"#f4f5f6"},"children":[{"key":"s_or","type":"section","attrs":{"background-color":"#ffffff","padding":"24px"},"children":[{"key":"c_or","type":"column","children":[{"key":"t_or_h","type":"text","attrs":{"font-size":"20px","font-weight":"700","color":"#111827","padding-bottom":"12px"},"text":"<h2>您的退款已原路退回</h2>"},{"key":"t_or_p1","type":"text","attrs":{"font-size":"14px","color":"#374151","line-height":"1.7"},"text":"<p>{{.name}}，您好：</p><p>订单 <strong>{{.order_no}}</strong> 退款已处理完成，退款金额 <strong>{{.refund_amount}}</strong>。</p><p>退款原因：{{.refund_reason}}</p>"},{"key":"d_or","type":"divider","attrs":{"padding":"16px 0"}},{"key":"btn_or","type":"button","attrs":{"href":"{{.order_url}}","background-color":"#111827","color":"#ffffff","border-radius":"6px","padding":"12px 24px"},"text":"查看退款详情"},{"key":"sp_or","type":"spacer","attrs":{"height":"16"}},{"key":"t_or_f","type":"text","attrs":{"font-size":"12px","color":"#6b7280"},"text":"{{.site_name}} · 实际到账以支付渠道结算为准。"}]}]}]}}'::jsonb, '', ''),
	(8, 'cart_abandoned', '', '购物车未结提醒', '您在 {{.site_name}} 挑选的商品仍在等候结算', '<div style="font-family:system-ui,-apple-system,Segoe UI,sans-serif;line-height:1.7;max-width:560px"><h2>心仪好物仍在购物车等您</h2><p>{{.name}}，您好：</p><p>您在 {{.site_name}} 加入购物车的商品尚未完成下单：{{.item_summary}}</p><p>专属礼遇码：<b>{{.coupon_code}}</b></p><p><a href="{{.cart_url}}" style="display:inline-block;padding:10px 20px;background:#2563eb;color:#ffffff;text-decoration:none;border-radius:6px">回到购物车完成结算</a></p><p style="color:#6b7280;font-size:13px">热门库存有限，随时可能售罄。</p></div>', '{{.name}}，您好：

您在 {{.site_name}} 加入购物车的商品尚未完成下单：{{.item_summary}}
专属优惠码：{{.coupon_code}}

回到购物车完成结算：{{.cart_url}}', '{name,site_name,item_summary,cart_url,coupon_code}', 1, '2026-12-02 00:00:00+00', NULL, '{"schema":1,"root":{"key":"b_ca","type":"body","attrs":{"background-color":"#f4f5f6"},"children":[{"key":"s_ca","type":"section","attrs":{"background-color":"#ffffff","padding":"24px"},"children":[{"key":"c_ca","type":"column","children":[{"key":"t_ca_h","type":"text","attrs":{"font-size":"20px","font-weight":"700","color":"#111827","padding-bottom":"12px"},"text":"<h2>您的精选好物仍在购物车</h2>"},{"key":"t_ca_p1","type":"text","attrs":{"font-size":"14px","color":"#374151","line-height":"1.7"},"text":"<p>{{.name}}，您好：</p><p>您在 {{.site_name}} 选购的商品尚未结算：{{.item_summary}}</p><p>使用专属优惠码 <strong>{{.coupon_code}}</strong> 立享礼遇。</p>"},{"key":"d_ca","type":"divider","attrs":{"padding":"16px 0"}},{"key":"btn_ca","type":"button","attrs":{"href":"{{.cart_url}}","background-color":"#2563eb","color":"#ffffff","border-radius":"6px","padding":"12px 24px"},"text":"立即返回结算"},{"key":"sp_ca","type":"spacer","attrs":{"height":"16"}},{"key":"t_ca_f","type":"text","attrs":{"font-size":"12px","color":"#6b7280"},"text":"来自 {{.site_name}} 的温馨提醒。"}]}]}]}}'::jsonb, '', ''),
	(10, 'optin_confirm', '', '订阅确认', '请确认订阅 {{.listName}}', '<div style="font-family:system-ui,-apple-system,Segoe UI,sans-serif;line-height:1.7;max-width:560px"><h2>请确认订阅</h2><p>您好：</p><p>您请求订阅列表 <b>{{.listName}}</b>。点击下面的按钮完成确认，链接 24 小时内有效。</p><p><a href="{{.confirmUrl}}" style="display:inline-block;padding:10px 20px;background:#2563eb;color:#ffffff;text-decoration:none;border-radius:6px">确认订阅</a></p><p style="color:#6b7280;font-size:13px">如果这不是您本人的操作，忽略本邮件即可。</p></div>', '您好：您请求订阅列表 {{.listName}}，请打开以下链接完成确认（24 小时内有效）：{{.confirmUrl}} 如果这不是您本人的操作，忽略本邮件即可。', '{listName,confirmUrl}', 1, '2026-12-02 00:00:00+00', NULL, '{"schema":1,"root":{"key":"b_oc","type":"body","attrs":{},"children":[{"key":"s_oc","type":"section","attrs":{},"children":[{"key":"c_oc","type":"column","children":[{"key":"t_oc_h","type":"text","attrs":{},"text":"<h2>请确认订阅</h2>"},{"key":"btn_oc","type":"button","attrs":{"href":"{{.confirmUrl}}"},"text":"确认订阅"}]}]}]}}'::jsonb, '', '') ON CONFLICT DO NOTHING;

-- 预置模板是系统内置：删掉它们会让注册验证 / 找回密码 / 订单通知直接断链，
-- 因此由本段统一标记（运营可以改内容，但不能删）。
UPDATE public.mail_templates SET is_system = true
 WHERE template_key IN ('register_verify', 'welcome', 'password_reset', 'guest_account',
                        'order_confirmed', 'order_shipped', 'order_refunded', 'cart_abandoned',
                        'optin_confirm');

SELECT pg_catalog.setval('public.mail_templates_id_seq', 10, true);
