# AI Token Report · 2026 年度总结

<img src="cmd/collector/ui/host.png" alt="星海来信" width="72" height="72" align="right">

**AI Token Report 2.2** 在本机整理多个 AI 工具的用量，汇成一封年度来信。看看今年最常用的模型、用量最高的一天，以及哪次凌晨调用留到了最后。

**[下载 Windows x64 和 macOS 通用版](https://github.com/gaochiyifeng/AI-Token-Report-2026/releases/latest)**　·　[备用下载与校验](https://ccapis.xyz/annual-2026/download.html)

本仓库包含桌面客户端、本机扫描与去重、CSV 导入、配对上传客户端，以及《星海来信》本机播放器和导出代码。网站后端、数据库、用户数据和在线音画素材不随源码分发。

## 三步看年报

1. 打开助手，勾选本机软件或拖入多份 CSV。希望同时合并本机日志时，取消勾选「只统计所选 CSV」。
2. 核对去重、型号和活跃天数。可以按来源或日期筛选，也可以排除不属于自己的记录。
3. 点击「观看年度报告」。默认等待动画版，进度条显示已校验的素材数。加载失败时可以重试，已校验的素材会保留到本次退出。点「先看星空版」可离线查看模型双圆盘、年度高光和横竖年卡。动画准备好后可以手动切换，逐页保存带配音和字幕的视频。在片尾点「保存年卡」，可从站娘和 12 位 AI 伙伴中挑选卡面，在横竖版之间切换。换角色不会改变统计。两种本机导出均附带「✦ 星海来信 · ccapis.xyz」水印。

本机使用无需账号、付费额度或模型调用。网站配对上传是可选功能。登录网站可下载无水印年卡和分页视频。发行包暂未签名或公证，macOS 版已验证两种架构，尚未完成真机测试。请核对发布页中的 SHA-256 校验值。

Windows 优先用 WebView2 打开独立窗口，不可用时尝试 Edge 或 Chrome。浏览器后备模式沿用你的浏览器隐私设置。macOS 优先用 Chrome。启动时，助手会根据鼠标所在屏幕的可用空间和显示缩放调整窗口大小，尽量居中并避开任务栏或程序坞。无法打开独立窗口时，会用默认浏览器打开本机页面。

> 反馈问题时，请只提供复现步骤与虚构样本。不要上传原始用量表、密钥、配对码或本机访问网址。

## 使用和隐私

1. 运行助手，使用自动打开的本机网页。地址中有本次会话的随机密钥，请勿分享。扫描和去重在自己的电脑完成。可用范围取决于客户端是否保留用量、文件格式及本机权限。
2. 预览时请检查跳过项、疑似重复项和自定义模型名。跨来源匹配会核对时间、用量分项及可用标识。即使 Token 数相同，也可能是多次真实调用。证据不足的调用可能重复计入。按北京时间统计 2026 年，推理 Token 已计入输出时不会再加一次。
3. 播放器脚本和样式内置于助手。查看本机年报时，助手联网从 `https://ccapis.xyz` 获取公开插画、视频和声音，按内置清单校验 SHA-256，素材缓存在进程内存中。网站可以看到普通资源请求的网络信息。加载素材无需配对，也不会随资源请求发送用量。素材不可用时可以先看星空文字版。退出助手会结束内存缓存，WebView2 或浏览器可能留下配置和系统临时文件。
4. 如果需要合并网站记录，请先登录网站，在个人年报里获取配对码。助手不接收网站密码。核对接收账号、选择范围并确认上传后，才会提交用量。每台电脑同时只能保留一份有效上传，修改前请先在原账号删除对应批次，再重新配对。多人共享一台电脑时请先确认归属。
5. 本机扫描需要读取日志及数据库中的相关记录。上传格式见 `internal/annualimport/types.go`，包括时间、应用、模型、用量、请求与会话等标识的摘要，以及本年度设备摘要。上传前才读取 Windows MachineGuid 或 macOS IOPlatformUUID 生成设备摘要。不会上传原始系统 ID、原始 CSV、聊天正文或本机文件路径。请勿在自定义模型名内填写个人信息。
6. 用完请点「退出助手」。只关闭标签页可能使本机进程继续运行，进程最长运行 45 分钟。

## 日志与 CSV

助手提供 17 个扫描选项，包括 Codex、Claude Code、Gemini CLI、Antigravity、Antigravity Tools、Magpie、Cockpit、CC Switch、WorkBuddy、CodeBuddy、OpenCode、Pi、DeepSeek Harness、ZCode CLI、Kimi CLI / Kimi Code、Cline 和 Grok Build。Grok 的多次调用汇总和仅有日期的归档保留原请求数，不参与逐次核对。

可以拖入或多选最多 32 份 UTF-8 逐次请求 CSV，总大小上限为 1 GiB。不同文件可以使用不同表头。时间可用带时区的 RFC 3339 时间或 Unix 秒、毫秒。支持普通输入与输出、OpenAI 风格的 prompt_tokens 与 completion_tokens、Gemini、Ollama、DeepSeek 及 Sub2API 用量表等列名。

助手先核对不同 CSV 中的同一响应，缺少标识时结合时间、模型、应用和用量分项匹配，再与勾选的本机来源核对。CSV 最后按天汇总。请勿将本站导出的 CSV 回传到本站，助手无法核对服务器上的逐次请求。

```csv
time,agent,platform,model,input_tokens,output_tokens,cache_read_tokens,cache_write_tokens
2026-07-31T22:10:00+08:00,workbuddy,deepseek,deepseek-v4.1-flash,120,60,800,0
```

## 从源码构建

使用 `go.mod` 声明的 Go 版本或更高版本。首次构建需下载依赖，已有模块缓存时可离线构建。`cmd/collector/player` 已含纯本机播放器的构建产物，可直接用 Go 构建助手。下列命令从源码根目录运行。

```sh
go test -count=1 ./...
go vet ./...
go run ./cmd/collector -no-browser
```

`-no-browser` 会在终端打印本机访问地址。不要把该地址贴进日志或问题反馈。省略参数即可自动打开浏览器。下面的 Windows 图形版不显示终端，如需排查启动问题，可移除 `-H=windowsgui` 再编译。

### 重新构建内置播放器

修改播放器时，使用 Node.js 22 和 npm 10。独立 Vue 工程只读取本机助手传入的统计。`npm run sync` 将刚构建的 `player.js` 与 `style.css` 复制到 Go 嵌入目录，之后请重新编译助手。PowerShell 如限制脚本运行，可将 `npm` 写成 `npm.cmd`。

```sh
cd viewer
npm ci --ignore-scripts --no-audit --no-fund
npm run build
npm run sync
cd ..
go test -count=1 ./...
```

### Windows x64 · PowerShell

源码已包含 10 种尺寸的应用图标与 2.2.0 版本资源。`go build` 自动链接 `cmd/collector/rsrc_windows_amd64.syso`。如需换用自己的图标，替换 `branding/starletter.ico` 后运行 `go run ./tools/winres` 重新生成资源。

```powershell
go run ./tools/winres -check
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
go build -mod=readonly -trimpath -buildvcs=false -ldflags '-s -w -H=windowsgui' -o dist/AI-Token-Report.exe ./cmd/collector
go run ./tools/winres -check -exe dist/AI-Token-Report.exe
Get-FileHash -Algorithm SHA256 -LiteralPath dist/AI-Token-Report.exe
```

### macOS · 终端

```sh
CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -ldflags '-s -w' -o dist/AI-Token-Report ./cmd/collector
./dist/AI-Token-Report
```

同时打包 Intel 与 Apple 芯片的通用 `.app` 需要 Python 3。该命令也可在 Windows 上运行，按本机 Python 命令名调整。

```sh
python3 package_mac.py --go go
```

产物为 `dist/AI-Token-Report-macOS.zip`。打包脚本会将 `branding/starletter.icns` 放入应用的 `Contents/Resources` 目录。本地构建不包含发行者签名或公证。复现构建时，使用一致的 Go 版本、目标架构和构建参数。

## 目录和使用范围

- `cmd/collector` 包含本机界面、扫描入口、预览、素材校验和可选的上传客户端。
- `viewer` 包含独立播放器源码和依赖锁文件。配图和音视频由网站提供，年卡和分页视频在本机生成。视频优先保存为 MP4，部分浏览器使用 WebM。编码支持取决于本机系统和浏览器。
- `internal/scan` 包含扫描器、CSV 导入、本机去重及使用虚构数据的测试。
- `internal/annualimport` 包含通信数据结构和模型、来源校验规则。
- `tools/winres` 用 Go 标准库生成并校验 Windows 图标和版本资源。
- `THIRD_PARTY_NOTICES.txt` 收录第三方依赖许可及声明，分发二进制时请一并提供。

## 许可

本仓库自主开发的客户端代码采用 [MIT 许可](LICENSE)。第三方组件沿用各自许可，详见 [第三方声明](THIRD_PARTY_NOTICES.txt)。

应用图标、头像和品牌标识不属于 MIT 许可范围，包括 `branding/` 下的图标、`cmd/collector/ui/host.png` 和嵌入 `.syso` 的图标。网站及服务器代码、在线服务、名称、插画、视频、语音与音乐等也不在本许可范围内。

如果觉得 AI Token Report 好用，欢迎在 [GitHub 上点一颗星 ⭐](https://github.com/gaochiyifeng/AI-Token-Report-2026)。谢谢你的支持！
