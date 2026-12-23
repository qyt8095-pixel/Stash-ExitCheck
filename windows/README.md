# ExitCheck for Windows 1.0

适用于 Windows 10/11 x64 和 Clash Verge Rev。使用本机已安装的 Mihomo，无需提供订阅 URL、控制端口或 API 密钥。

1. 打开 Clash Verge Rev，选好要检测的订阅，等待代理集更新。
2. 解压后双击 ExitCheck.exe，保留控制台。若浏览器未自动打开，复制控制台中含 # 的完整本地网址到新版 Edge 或 Chrome。请勿分享此网址。
3. 核对节点数量后点击「检测全部」。默认向 IPPure 查询。勾选加查后每个节点还会请求 ipapi.is，匿名服务可能限流。两个服务返回不同 IP 时不合并标签。
4. 可按风险排序、筛选同出口、查看住宅或机房结果。导出的 UTF-8 CSV 可用 Excel 打开，包含节点名称和 IP，不要公开。完成后关闭控制台退出。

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
