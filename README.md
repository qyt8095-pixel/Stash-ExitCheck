# Stash-ExitCheck

适用于 Stash 5.0 及以上版本。批量查询节点访问 IPPure 时的出口 IP、网络类型、ASN 和风险分，标记本轮使用相同出口的节点。

## 安装

[在 Stash 中安装覆写](https://link.stash.ws/install-override/raw.githubusercontent.com/qyt8095-pixel/Stash-ExitCheck/main/ExitCheck.stoverride)

也可以在 Stash 的「覆写」中选择从 URL 下载，粘贴下方地址并启用。此地址跟随 main 分支更新。

```text
https://raw.githubusercontent.com/qyt8095-pixel/Stash-ExitCheck/main/ExitCheck.stoverride
```

## 使用

1. 启用覆写并连接 Stash。在 Safari 地址栏输入 `http://192.0.2.123:8080/`，保留 http 和端口。备用入口为 `http://exitcheck.test/`。这两个入口都依赖 Stash 拦截，不是公网服务。
2. 点「检测全部」，保持页面在前台。可以停止检测或重试失败项。
3. 默认按风险分升序排列，未评分与失败项排在后面。可筛选住宅、机房、同出口，或搜索节点、IP、运营商。

## 数据与限制

- 1.1 版由 Stash 的 HTTP Mock 返回静态首页，脚本处理列表和检测。已安装旧版的用户请更新覆写、重连并核对首页版本号。无需安装证书。若页面无法打开，检查版本、覆写开关和 HTTP 改写是否生效。
- 脚本从本机读取代理及代理集，按名称去重，缓存最近一次节点名称列表。结果只保留在当前页面。每次同时最多查询两个节点，无需切换当前策略组。
- 检测使用 [IPPure 公共接口](https://ippure.com/MyIP-Info-API)，该服务可见各次请求的出口 IP。脚本不向 GitHub 上传检测结果或订阅。风险分越低表示该数据源记录的风险越低。住宅标签不能证明独享或真实家庭宽带。不同目标、时间或 IP 协议版本可能对应不同出口。
- 目前通过模拟测试，尚未完成 iOS 实机验证。建议先对照几个已知出口。若所有节点结果相同，请先检查指定代理是否生效。
