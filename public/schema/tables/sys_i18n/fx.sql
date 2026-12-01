-- table: sys_i18n（模块：fx；由 cmd/schema-split 生成）

-- @phase data
INSERT INTO public.sys_i18n VALUES
	(15865, 'ErrFxRateNone', 'zh-CN', '该币种对还没有可用的汇率，请先在「币种与汇率」里录入', 422, 1, '2026-12-01 00:00:00+00', '2026-12-01 00:00:00+00', 'fx', 'internal/module/fx/enums'),
	(15866, 'ErrFxRateNone', 'en-US', 'No exchange rate is available for this currency pair yet; add one under Currencies & Rates', 422, 1, '2026-12-01 00:00:00+00', '2026-12-01 00:00:00+00', 'fx', 'internal/module/fx/enums'),
	(15867, 'ErrFxRateStale', 'zh-CN', '汇率已过期，按设置已阻断使用', 422, 1, '2026-12-01 00:00:00+00', '2026-12-01 00:00:00+00', 'fx', 'internal/module/fx/enums'),
	(15868, 'ErrFxRateStale', 'en-US', 'The exchange rate is stale and blocked by settings', 422, 1, '2026-12-01 00:00:00+00', '2026-12-01 00:00:00+00', 'fx', 'internal/module/fx/enums'),
	(15869, 'ErrFxCodeBad', 'zh-CN', '币种代码不合法', 400, 1, '2026-12-01 00:00:00+00', '2026-12-01 00:00:00+00', 'fx', 'internal/module/fx/enums'),
	(15870, 'ErrFxCodeBad', 'en-US', 'Invalid currency code', 400, 1, '2026-12-01 00:00:00+00', '2026-12-01 00:00:00+00', 'fx', 'internal/module/fx/enums'),
	(15871, 'ErrFxRateBad', 'zh-CN', '汇率必须是正数', 400, 1, '2026-12-01 00:00:00+00', '2026-12-01 00:00:00+00', 'fx', 'internal/module/fx/enums'),
	(15872, 'ErrFxRateBad', 'en-US', 'The exchange rate must be a positive number', 400, 1, '2026-12-01 00:00:00+00', '2026-12-01 00:00:00+00', 'fx', 'internal/module/fx/enums'),
	(15873, 'ErrFxProvFail', 'zh-CN', '汇率提供方暂不可用', 502, 1, '2026-12-01 00:00:00+00', '2026-12-01 00:00:00+00', 'fx', 'internal/module/fx/enums'),
	(15874, 'ErrFxProvFail', 'en-US', 'The exchange rate provider is unavailable', 502, 1, '2026-12-01 00:00:00+00', '2026-12-01 00:00:00+00', 'fx', 'internal/module/fx/enums'),
	(15875, 'ErrFxSyncFail', 'zh-CN', '汇率同步失败', 500, 1, '2026-12-01 00:00:00+00', '2026-12-01 00:00:00+00', 'fx', 'internal/module/fx/enums'),
	(15876, 'ErrFxSyncFail', 'en-US', 'Exchange rate sync failed', 500, 1, '2026-12-01 00:00:00+00', '2026-12-01 00:00:00+00', 'fx', 'internal/module/fx/enums')
ON CONFLICT DO NOTHING;
