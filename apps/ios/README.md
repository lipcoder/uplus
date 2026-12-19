# UPLUS iOS 客户端（apps/ios/）

原生 **Swift / SwiftUI** 的 iOS App，调用 UPLUS 的单用户视角 API（`/api/v1`）。
服务端仍然管理多个账号，但 App 只使用 Keychain 里的会话 token，登录后只显示、只修改自己的那个账号。

- 无第三方依赖：只用 SwiftUI、Foundation、Security（Keychain）、UniformTypeIdentifiers。
- 最低 iOS 17，Xcode 16 及以上（工程使用 Xcode 16 的 synchronized folder 格式）。
- 工程文件：`apps/ios/Uplus.xcodeproj`，Scheme `Uplus`，Bundle ID `top.lipcoder.uplus`。

## 功能

- **登录**：手机号 + 密码，或手机号 + 短信验证码（60 秒倒计时）；登录成功把会话 token 存入 Keychain。
- **账号 Tab**：脱敏手机号；签到状态 / 剩余秒数 / 签到码；作业状态；课程作业列表；自动签到 / 自动作业开关；签到时间（秒）；最近签到时间；退出登录（确认弹窗）。
- **实验报告 Tab**：课程 / 教学班菜单 → 同学（点名字填 UID）+ 实验列表（已提交 / 未提交）→ 选择本地 docx / pdf 文件并确认上传 → 轮询后台上传任务状态 → 输入 UID 获取同学的报告临时链接并用浏览器打开。
- **连接体验**：前台每秒轮询一次自己的账号（带 `ETag` / `If-None-Match`，304 时沿用本地数据）；退到后台停止；所有请求共用一个 URLSession；gzip 自动处理；401 自动清 token 回登录页。
- **后台上传任务**：`POST /api/v1/experiment-reports` 立即返回 `202 + jobId`，App 每秒轮询任务状态，最多等待 6 分钟。
- **退出登录**：通知服务端后清除 Keychain token；不会删除服务端保存的账号，也不影响其它设备。

## 目录结构

```
apps/ios/
├── Uplus.xcodeproj/                 Xcode 工程（project.pbxproj + 共享 Scheme）
├── Config/Info.plist                应用 Info.plist（允许本地网络 HTTP 调试）
└── Uplus/
    ├── UplusApp.swift               @main，注入 UplusStore
    ├── Models/Models.swift          Account / SignInStatus / HomeworkStatus / CourseHomework / LoginResponse / UploadJob ...
    ├── Networking/UplusAPI.swift    URLSession 客户端 + ServerConfig（baseURL、CF Access）
    ├── Stores/
    │   ├── UplusStore.swift         登录、ETag 轮询、开关 / 时间修改、退出登录
    │   └── ExperimentsStore.swift   课程 / 同学 / 实验 / 上传任务 / 下载链接
    ├── Support/
    │   ├── TokenStore.swift         Keychain 读写会话 token
    │   ├── Theme.swift              配色 + RFC3339 时间格式化
    │   └── Components.swift         卡片、状态条、错误文案、Toast 等小组件
    ├── Views/
    │   ├── RootView.swift           登录态切换、Toast、前后台轮询
    │   ├── LoginView.swift          登录页
    │   ├── AccountTabView.swift     账号 Tab
    │   └── ExperimentsView.swift    实验报告 Tab（文件选择、上传确认、下载链接）
    └── Assets.xcassets/             AppIcon（自动生成的 1024 图标）、AccentColor
```

## 运行

用 Xcode 打开 `apps/ios/Uplus.xcodeproj`：

1. 选中 `Uplus` target → Signing & Capabilities → 选择你的 Team（或填 `DEVELOPMENT_TEAM`）。
2. 需要真机的话把 Bundle Identifier 改成你自己的（`top.lipcoder.uplus` 可能已被占用）。
3. 选择模拟器或真机，Run。

命令行构建（模拟器，不需要签名）：

```bash
cd apps/ios
xcodebuild -project Uplus.xcodeproj -scheme Uplus -configuration Debug \
  -sdk iphonesimulator -destination 'generic/platform=iOS Simulator' \
  CODE_SIGNING_ALLOWED=NO build
```

### 服务端地址

在 `Uplus/Networking/UplusAPI.swift` 顶部的 `ServerConfig` 里改：

```swift
static let baseURL = URL(string: "https://uplus.lipcoder.top")!   // 改成你自己的地址，末尾不要带斜杠
static let cfAccessClientId = ""        // 可选：Cloudflare Access Service Token
static let cfAccessClientSecret = ""
```

- 服务端地址与 Android 一样是构建期常量。
- 本地调试用 `http://127.0.0.1:8097` 或 `http://你的局域网 IP:8097`：`Config/Info.plist` 已设置 `NSAllowsLocalNetworking`，允许本地网络明文 HTTP；公网地址仍要求 HTTPS。
- 填了 Cloudflare Access 的 Service Token 后，每个请求都会带 `CF-Access-Client-Id` / `CF-Access-Client-Secret` 头。这两个值会打包进 App，注意别公开仓库。

### 添加源文件

工程使用 Xcode 16 的 `PBXFileSystemSynchronizedRootGroup`：`Uplus/` 目录下的 `.swift` 文件、资源会自动加入 target，不需要手动改 `project.pbxproj`。

## 使用的接口（`/api/v1`）

完整说明见仓库根的 [docs/API.md](../../docs/API.md)。

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| POST | `/api/v1/auth/captcha` | 发送登录验证码 |
| POST | `/api/v1/auth/login/password` | 密码登录 → token |
| POST | `/api/v1/auth/login/captcha` | 验证码登录 → token |
| POST | `/api/v1/auth/logout` | 退出登录（客户端删 Keychain token） |
| GET | `/api/v1/account` | 自己的账号 + 状态（ETag / 304） |
| PATCH | `/api/v1/account` | 修改 `signInEnabled` / `homeworkEnabled` / `time` |
| GET | `/api/v1/experiment-courses` | 课程 / 教学班 |
| GET | `/api/v1/experiment-classmates` | 同学列表 |
| GET | `/api/v1/experiments` | 实验列表 |
| POST | `/api/v1/experiment-reports` | 开始上传报告 → 202 + jobId |
| GET | `/api/v1/experiment-reports/jobs/{jobId}` | 上传任务状态（pending / succeeded / failed） |
| GET | `/api/v1/experiment-reports/download-url` | 同学报告临时下载地址 |

服务器返回非 2xx 时，错误 body 是 `{"error":"中文提示"}`，App 直接把该提示显示给用户；如果 Cloudflare 返回 HTML 挑战页，也会给出可读的提示。

## Cloudflare

部署到 Cloudflare 免费版后面的设置（WAF 放行 `/api/*`、绕过缓存、Tunnel 等）与客户端连接优化见 [docs/CLOUDFLARE.md](../../docs/CLOUDFLARE.md)。
