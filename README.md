# UPLUS

用于自动辅助 **U+ 平台** 学习的工具：自动签到、自动作业、实验报告上传 / 下载。

当前项目面向原生 App：**只提供 HTTP JSON API**（已删除网页 HTML），客户端是原生 Android（Kotlin / Jetpack Compose）与原生 iOS（Swift / SwiftUI）。

- **服务端仍然是多账号的**：原来的 `persons` 表、`server` 业务包（账号管理、每个账号的后台任务）都保持不变，数据库不需要改。
- **每个客户端登录后只看到自己**：登录拿到自己的会话 token，之后的请求只返回、只修改 token 对应的那个账号；没有账号列表接口，也不用传账号 id。

## 仓库结构

| 路径 | 说明 |
| --- | --- |
| `cmd/server/` | 服务入口（原 `cmd/web`） |
| `api/` | 纯 HTTP JSON 接口层：路由、Bearer token 鉴权、gzip + ETag、后台上传任务；**没有任何 HTML** |
| `server/` | 业务层（多账号）：账号管理、自动签到、自动作业、实验报告；不涉及 HTTP |
| `internal/` | U+ 平台接口客户端、SQLite 存储（原来的 `persons` 表） |
| `apps/android/` | 原生 Android 客户端（Kotlin + Jetpack Compose），原 `phone/` 改名而来 |
| `apps/ios/` | 原生 iOS 客户端（SwiftUI） |
| `docs/API.md` | API 参考（请求、响应、错误码、上传任务） |
| `docs/CLOUDFLARE.md` | Cloudflare 免费版部署与连接优化说明 |

旧的 `web/`（HTML + web 专属 handler）已删除；`web` 包的接口职责搬到了新的 `api/` 包。

## 服务端

要求 Go 1.26+（见 `go.mod`）。

```bash
go build -o uplus ./cmd/server

UPLUS_TOKEN_SECRET="$(openssl rand -hex 32)" \
UPLUS_AI_TOKEN="你的 AI token" \
./uplus
```

启动后：`curl http://127.0.0.1:8097/healthz` 应返回 `{"status":"ok"}`。未登录访问 `GET /api/v1/account` 会得到 `401`。

### 环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `UPLUS_ADDR` | `0.0.0.0:8097` | 监听地址 |
| `UPLUS_DB` | `./data/accounts.db` | SQLite 数据库（仍是原来的多人 `persons` 表，不需要改库） |
| `UPLUS_TOKEN_SECRET` | 随机 | 客户端会话 token 的 HMAC 密钥。**不设置时每次启动随机生成，重启后所有客户端都要重新登录**；生产环境请固定设置一个足够长的随机值 |
| `UPLUS_AI_TOKEN` | 空 | 自动作业调用 AI 的 token；不设置则不会自动作答 |
| `UPLUS_COURSE_BASE_URL` | `https://www.eduplus.net` | 课程 / 签到接口地址 |
| `UPLUS_AUTH_BASE_URL` | `https://uc.eduplus.net` | 认证接口地址 |

### 鉴权模型（多账号服务端，单账号视角客户端）

1. App 用手机号 + 密码或短信验证码调用 `/api/v1/auth/login/*`；服务端照旧在 `persons` 表里为这个手机号新建或更新账号。
2. 登录成功返回会话 `token`。它是无状态 HMAC 签名，里面只有账号 ID 和过期时间（默认 30 天），**不落库、不需要新表**。
3. 之后所有请求带 `Authorization: Bearer <token>`；API 只返回 / 只修改 token 对应的那个账号。没有账号列表接口，也不需要传账号 id。
4. 退出登录只是 App 删掉本机保存的 token；服务端不删除账号，也不影响该账号在其它设备上的登录。
5. 修改 `UPLUS_TOKEN_SECRET`（或换随机密钥后重启）会让所有旧 token 失效，客户端会回到登录页重新登录。

## 客户端

### Android（Kotlin / Jetpack Compose）

位置 `apps/android/`。功能：登录（密码 / 验证码）、自己的账号状态与开关、签到时间、签到码、课程作业、实验报告浏览 / 上传 / 下载、退出登录。

```bash
cd apps/android
./gradlew :app:assembleDebug -Puplus.baseUrl=http://10.0.2.2:8097   # 模拟器访问宿主机
./gradlew :app:assembleRelease
```

需要 JDK 17+ 与 Android SDK（Android Studio 或命令行）。服务端地址通过构建参数 `-Puplus.baseUrl` 或 `app/build.gradle.kts` 的默认值配置。详见 [apps/android/README.md](apps/android/README.md)。

### iOS（SwiftUI）

位置 `apps/ios/`，Xcode 工程为 `apps/ios/Uplus.xcodeproj`，最低 iOS 17，无第三方依赖（只用 SwiftUI、Foundation、Security、UniformTypeIdentifiers）。

用 Xcode 打开工程、选择签名 Team 后运行。服务端地址在 `apps/ios/Uplus/Networking/UplusAPI.swift` 的 `ServerConfig.baseURL`。详见 [apps/ios/README.md](apps/ios/README.md)。

## 手动构建 / 下载试用（GitHub Actions）

`Build & Release` 工作流（`.github/workflows/release.yml`）除了打 `v*` tag 自动发布，还支持在 GitHub 上**手动触发**，并额外构建 Android 调试 APK：

1. 把代码 push 到 GitHub。
2. 打开仓库 **Actions → Build & Release → Run workflow**：
   - `tag`（可选）：例如 `v1.0.0-test`。填写后会创建对应 tag 的 **prerelease**，可以直接在 Releases 页面下载 APK / 服务端压缩包；留空则只把产物上传到这次运行的 Actions artifacts。
   - `api_base_url`（可选）：Android 调试包使用的服务端地址（例如 `http://192.168.1.10:8097`）；留空用默认的 `https://uplus.lipcoder.top`。
3. 运行结束后：
   - **Releases 页面**（填写了 tag）：`uplus_<version>_android-debug.apk`、5 个平台的服务器压缩包、`uplus_<version>_checksums.txt`。
   - **这次 Run 页面底部 Artifacts**：`uplus-android-debug`（zip，里面是 `app-debug.apk`）、`release-<os>-<arch>`。
4. 打 `v*` tag 仍然会自动构建并发布正式 Release。

> 手动构建的 Android 包是 **debug 包**（允许明文 HTTP、体积约十几 MB、未使用 release 签名），方便直接安装试用。iOS 没有放进 Actions：需要 Xcode 和开发者签名，按 [apps/ios/README.md](apps/ios/README.md) 在本地运行。

## 连接优化（Cloudflare 免费版也能流畅使用）

- 客户端共用连接池：Android 两个 ViewModel 共用一个 `OkHttpClient`，iOS 共用同一个 `URLSession`，保持 HTTP/2(3) keep-alive、复用 TLS 会话。
- `GET /api/v1/account` 返回 `ETag`；客户端每秒轮询时带 `If-None-Match`，状态没变时服务端返回 `304`（无正文）。
- 响应支持 gzip（OkHttp 与 URLSession 自动协商并解压）。
- 实验报告上传改为**后台上传任务**：`POST /api/v1/experiment-reports` 立即返回 `202 + jobId`，客户端轮询任务状态。每个 HTTP 请求都很短，不会被 Cloudflare 免费版的 **100 秒回源超时（524）** 打断（平台格式转换可能要等几分钟，在服务端后台继续）。
- 服务端 HTTP `IdleTimeout = 3 分钟`，大于 Cloudflare 回源连接的空闲复用时间，避免 Cloudflare 复用刚被服务端关掉的连接。
- 完整的 Cloudflare 设置（WAF 跳过、缓存绕过、Tunnel、Access）见 [docs/CLOUDFLARE.md](docs/CLOUDFLARE.md)。

## 安全提示

- API 只靠会话 token 鉴权，请放在 HTTPS 之后，不要把 `8097` 直接裸露到公网。推荐 Cloudflare 代理（HTTPS）+ WAF 规则，或 Cloudflare Access / VPN。
- 客户端已内置可选的 Cloudflare Access Service Token 请求头（`CF-Access-Client-Id` / `CF-Access-Client-Secret`，在客户端配置里填）。
- `data/accounts.db` 内含 U+ 账号的密码 / token（未加密，文件权限 0600），请妥善保管，不要提交到 git。

## 从旧版本升级

- `web/` 已删除，`cmd/web` 改成 `cmd/server`；旧的 `/api/accounts` 接口由 `/api/v1` 取代。
- **数据库不用动**：还是 `./data/accounts.db` 的 `persons` 表，已有账号直接登录新版 App 即可继续使用。
- 旧版 App（多账号列表）会失效，请安装新版 Android / iOS 客户端。

## License

本项目采用 [GNU Affero General Public License v3.0（AGPL-3.0-only）](LICENSE) 授权。
