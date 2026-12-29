# ExitCheck for Windows 1.3

适用于 Windows 10/11 x64 和 Clash Verge Rev。使用本机已安装的 Mihomo，无需提供订阅 URL、控制端口或 API 密钥。

1. 打开 Clash Verge Rev，选好要检测的订阅，等待代理集更新。
2. 解压后双击 ExitCheck.exe，保留控制台。若浏览器未自动打开，复制控制台中含 # 的完整本地网址到新版 Edge 或 Chrome。请勿分享此网址。
3. 先用「选择单个节点」和「单独检测」排查某个节点，或用「复测失败及未评分」重测异常项。核对节点数量后点击「检测全部」。默认向 IPPure 查询。勾选加查后每个节点还会请求 ipapi.is，匿名服务可能限流。两个服务返回不同 IP 时不合并标签。
4. 可按风险排序、筛选同出口、查看住宅或机房结果。导出的 UTF-8 CSV 可用 Excel 打开，包含节点名称和 IP，不要公开。完成后关闭控制台退出。

## 1.3 版代理链核对

点击「对照当前 Clash」时，工具尝试经本机 Verge 命名管道只读查询 /connections，以本次回环源端口和 my.ippure.com 匹配实际连接。只返回匹配项的代理链，其他连接不会写入日志、导出或发送。未匹配到时显示「未核实」，不能将对照 IP 归给下拉框中的节点。切换下拉框不改变 Clash 策略。

独立检测默认沿用运行配置的 Hosts、IPv6、全局客户端指纹和部分 DNS 参数，包括 nameserver、default-nameserver 和 proxy-server-nameserver。保留独立的临时监听端口，不复制 TUN、外部控制器、DNS 监听或完整分流规则。依赖特定策略组或解析策略时仍可能失败。取消「沿用 Clash DNS / Hosts」可比较原有方式。

在 Linux 使用真实 Mihomo 内核及本机模拟代理验证按端口筛选代理链。Windows 命名管道只完成交叉编译和静态检查，未在 Windows 真机测试。

## 对照检测步骤

1. 在列表选择一个节点，重试设为 0，勾选连通性和 ipapi.is，点击「单独检测」。独立内核若输出可识别的 TCP 拨号错误，状态列会显示该节点最近一类错误。原始日志不展示、不写文件。没有记录不能推断连接正常。
2. 在 Clash Verge Rev 手动选中同一节点，点击「对照当前 Clash」。程序读取运行配置中的 mixed-port 或 HTTP port，通过本机回环代理查询一次，不改变策略或运行模式。请在 Clash 连接记录里确认目标域名实际经由该节点，否则结果不能直接比较。此按钮不影响原表格。
3. 对照成功而独立检测连续失败时，检查两边的 DNS、代理集覆盖、链式路由和 TUN。HTTP 403 只表示该请求被拒绝，不代表节点失效或 IP 风险高。
4. ipapi.is 匿名查询可补充出口、地区及 ASN 等信息，通常不返回机房、VPN、滥用标志。备用结果不替代 IPPure 评分。

## 其他诊断选项

- 默认过滤官网、剩余流量、到期和防失联等提示项。「包含疑似公告」可以恢复这些项，切换时重新加载列表并清空结果。
- 单次 HTTP 超时默认 15 秒，可选 10、15、30 或 60 秒。该设置不能延长内核内部或远端自己的超时。主查询默认重试 1 次，可设 0–3 次。HTTP 4xx 不自动重试。
- 「失败时测 gstatic 连通性」默认开启。主查询失败时通过同一节点请求 https://www.gstatic.com/generate_204，服务会看到出口。收到 204 表示该节点能访问这个测试地址。它与用户设置的延迟测试目标可能不同。
- 勾选 ipapi.is 可在主查询失败后独立查询出口。非机房不保证住宅，备用结果不补造风险分。状态列区分可观察的 TLS、DNS、超时、连接断开和 HTTP 错误，内核隐藏的原因无法从外部还原。耗时包含重试和复核。
- 此版本开启独立内核的 tcp-concurrent。仍不完整复制 Verge 的 DNS 和路由，结果可能不同。

## 未识别配置

程序默认读取 %APPDATA% 下 io.github.clash-verge-rev.clash-verge-rev 目录中的 clash-verge.yaml。自动识别正在运行的 verge-mihomo 或默认安装目录。便携版可将自己信任的内核和运行配置同时拖到 ExitCheck.exe 上，也可手动指定路径。

```powershell
.\ExitCheck.exe "C:\Program Files\Clash Verge\verge-mihomo.exe" "$env:APPDATA\io.github.clash-verge-rev.clash-verge-rev\clash-verge.yaml"
```

## 范围与隐私

- 只读当前配置和本地 YAML 代理集缓存，未缓存、加密或仅有远程链接的代理集可能无法读取。不会自动遍历未启用的订阅。代理集重命名、过滤和覆盖参数不应用，原始条数可能与客户端不同。
- 通过标准输入将节点交给独立 Mihomo 进程，每批最多 24 个本机回环监听端口，3 个并发请求。不切换现有策略组，不修改系统代理。跳过内置及 dialer-proxy 链式配置。依赖自定义 DNS、证书文件或特殊路由的节点可能失败。TUN 可能影响路径，请用已知节点核对结果。
- IPPure 可见检测出口，ipapi.is 复核可选。住宅、机房、原生、广播和风险分来自数据库，仅供参考。查询耗时包含网络和接口响应，不能等同于 ping。无评分不当作零分。
- 结果只在页面内存和手动导出的文件中保留。本地仅监听 127.0.0.1，检测期间其他本机进程可能接触临时代理端口，请在可信电脑上使用。

## 从源代码构建

Go 1.24.4 或兼容版本，在此目录运行以下 PowerShell 命令。构建无需管理员权限。自动化路由测试需要在 TEST_CORE 环境变量中指定已安装的 Mihomo 路径，测试目标为本机模拟代理。

```powershell
go test -v .
go build -buildvcs=false -trimpath -ldflags="-s -w" -o ExitCheck.exe .
```

已在 Linux 使用 Mihomo v1.19.35 验证独立出口路由，并交叉编译 Windows x64。尚未在 Windows 真机上验证。分发包未做代码签名。
