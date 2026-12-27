# WAF 国家分布地图数据

地图底图离线分发，运行时不访问地图服务。国家着色只使用已持久化观察事件的国家代码与数量，不生成攻击线或访问者坐标。

- 数据源：Natural Earth 1:50m `ne_50m_admin_0_countries.geojson`。
- 固定提交：`ca96624a56bd078437bca8184e78163e5039ad19`。
- [固定原始文件](https://github.com/nvkelso/natural-earth-vector/blob/ca96624a56bd078437bca8184e78163e5039ad19/geojson/ne_50m_admin_0_countries.geojson)。
- 原始文件 SHA-256：`3e458fc036ad0a66411f2c1e6cac49c5d7bfb81cb1123bc513b22511a2b7fdeb`。
- 生成 SVG SHA-256：`eca8323f44928de6822b33e16dd8da0f2d28f0a8f9bf0be0470b89b6bdca7511`。
- [官方许可声明](https://www.naturalearthdata.com/about/terms-of-use/)将该数据的所有版本声明为 public domain；无需授权即可使用和修改。Made with Natural Earth。

`internal/templates/static/data/security-world.svg` 由 `scripts/security-map/generate.py` 从上述快照生成。脚本验证来源摘要，按等距圆柱投影映射到 `0 0 1000 500`，使用 0.045 度阈值简化坐标并保留小数点后两位。几何采用 Natural Earth 原始边界，并不表达本产品对边界的独立判断。

国家键优先使用 `ISO_A2_EH`，保留法国 `FR`、挪威 `NO` 及科索沃 `XK` 等原数据键，避免旧 `ISO_A2=-99` 导致整片缺失。未分配代码的几何不自造国家代码。太小的地区会把 Natural Earth 的 `LABEL_X/Y` 转成同一国家路径中的小圆点，香港和新加坡等地区因此仍可点亮；这是显示几何，不是访问者位置。

并非所有 GeoIP 地区代码都有此比例尺的地图几何。没有几何的代码仍应保留在真实数量排行中；无法定位的事件单独计数，不推测国家或随机放点。

重新生成（先人工取得固定原文件，不由脚本联网下载）：

```bash
python3 scripts/security-map/generate.py /path/to/ne_50m_admin_0_countries.geojson internal/templates/static/data/security-world.svg
```

GeoIP 国家库独立于底图。默认不配置国家库；部署者可自行提供符合许可的 GeoLite/GeoIP2/DB-IP MMDB 文件，设置 `geoip.database_path` 或 `GOWP_GEOIP_DATABASE_PATH` 后重启。数据库仅在本机读取，未配置或未命中的 IP 保持未知；不向第三方发送 IP，也不自动下载数据库。后台只显示已启用、就绪、类型、构建时间和查询错误数，不回显文件路径。

更新数据库时替换文件并重启进程，不原地改写正在使用的 MMDB。
