# 离线国家库测试夹具

`GeoIP2-Country-Test.mmdb` 是 MaxMind 的合成测试数据，只供测试，不作为生产定位数据库。

- 上游：[maxmind/MaxMind-DB](https://github.com/maxmind/MaxMind-DB)
- 固定提交：`45a91564fdae1158c50be0570e85338c52a7a9e2`
- 文件：[test-data/GeoIP2-Country-Test.mmdb](https://github.com/maxmind/MaxMind-DB/blob/45a91564fdae1158c50be0570e85338c52a7a9e2/test-data/GeoIP2-Country-Test.mmdb)
- SHA-256：`fc12d6470b35b70bd3e4534dd433d3e262a6c73f7682f85c344e832d4190f02b`
- Copyright (c) 2013–2026 MaxMind, Inc. 上游允许选择 Apache-2.0 或 MIT；本夹具采用 MIT，完整许可见 [LICENSE-MIT](LICENSE-MIT)。

测试只读取本文件，不向网络发送被查询的 IP，不下载真实访客数据库。
