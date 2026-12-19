# UPLUS Android 客户端（apps/android/）

纯 Kotlin + Jetpack Compose 的原生 Android App，调用 UPLUS 的单用户视角 API（`/api/v1`）。
服务端仍然管理多个账号，但 App 登录后只保存并使用**自己的会话 token**，所以界面里只有自己的账号，没有账号列表。

> 原来的 `phone/` 目录改名为 `apps/android/`。原多账号网页与多账号列表界面已删除。

## 功能

- **登录**：手机号 + 密码，或手机号 + 短信验证码（60 秒倒计时）。
- **账号页**：脱敏手机号；签到状态 / 剩余秒数 / 签到码；作业状态；课程作业列表（每门课是否有作业、待答 / 已截止等）；自动签到、自动作业开关；签到时间（秒）；最近签到时间；退出登录。
- **实验报告页**：选择课程 / 教学班 → 同学列表（点名字填入 UID）+ 实验列表（已提交 / 未提交）→ 上传并提交实验报告（docx / pdf，最大 20MB，需确认）→ 输入同学 UID 换取临时下载链接并用浏览器打开。
- **连接体验**：前台每秒轮询自己的账号（`ETag` + `If-None-Match`，没变化时服务端返回 304）；退到后台停止轮询；共用 OkHttp 连接池 / HTTP/2；自动 gzip；401 时清 token 回登录页。
- **后台上传任务**：上传报告时服务端先返回 `202 + jobId`，App 每秒轮询任务状态，最长等待 6 分钟。
- **登录态**：token 存在应用私有的 SharedPreferences（`uplus_session`）；退出登录只删本机 token，不删除服务端账号。

## 目录结构

```
apps/android/
├── app/src/main/java/top/lipcoder/uplus/
│   ├── MainActivity.kt                 入口：edge-to-edge + 主题
│   ├── data/
│   │   ├── Models.kt                   Account / SignInStatus / HomeworkStatus / CourseHomework / LoginResponse / UploadJob ...
│   │   ├── UplusApi.kt                 OkHttp + kotlinx.serialization 的 /api/v1 客户端（Bearer token、ETag、gzip）
│   │   ├── Session.kt                  UplusSession（进程内 token）+ SharedPreferences TokenStore
│   │   └── ServerConfig.kt             服务端地址（构建配置）/ 可选 Cloudflare Access token
│   └── ui/
│       ├── UplusViewModel.kt           登录、轮询（ETag）、开关 / 时间修改、退出登录
│       ├── LoginScreen.kt              登录页（密码 / 验证码）
│       ├── AccountCard.kt              账号卡片 + 课程作业列表
│       ├── UplusApp.kt                 根界面：登录态切换、顶部状态栏、Tab（账号 / 实验报告）
│       ├── ExperimentsViewModel.kt     课程 / 同学 / 实验 / 上传任务 / 下载链接
│       ├── ExperimentsScreen.kt        实验报告页面
│       └── theme/Theme.kt              浅色薄荷绿主题
├── app/src/main/res/...                图标、颜色、主题
├── app/src/debug/AndroidManifest.xml   仅 debug 包允许明文 HTTP（连本机服务端用）
└── gradle/libs.versions.toml           依赖版本
```

## 构建

环境：JDK 17+、Android SDK（Android Studio 或命令行 SDK；compileSdk 37 / minSdk 26 / targetSdk 37）。

```bash
cd apps/android
./gradlew :app:assembleDebug        # 产物：app/build/outputs/apk/debug/app-debug.apk
./gradlew :app:assembleRelease      # 产物：app/build/outputs/apk/release/app-release.apk
```

只用 Android Studio 打开 `apps/android/` 也可以。

### 不想本地装环境？用 GitHub Actions 手动构建 APK

仓库的 `Build & Release` 工作流支持 **Actions → Run workflow** 手动触发，会构建 Android debug APK：

- `tag` 留空：在本次 Run 页面的 Artifacts 下载 `uplus-android-debug`（zip 里的 `app-debug.apk`）；
- `tag` 填一个名字（如 `v1.0.0-test`）：会创建 prerelease，在 Releases 页面直接下载 `uplus_<version>_android-debug.apk`；
- `api_base_url` 可以填你的服务端地址（例如 `http://192.168.1.10:8097`），留空用默认地址。

详见根目录 [README.md](../../README.md#手动构建--下载试用github-actions) 和 [docs/CLOUDFLARE.md](../../docs/CLOUDFLARE.md)。

### 服务端地址

地址通过 Gradle 属性 `uplus.baseUrl` 设置（`app/build.gradle.kts` 的默认值是 `https://uplus.lipcoder.top`）：

```bash
./gradlew :app:assembleDebug -Puplus.baseUrl=http://10.0.2.2:8097   # 模拟器访问宿主机
```

- 正式包只允许 HTTPS；只有 debug 包通过 `src/debug/AndroidManifest.xml` 放开了明文 HTTP。
- 不用改源码即可临时连别的地址；要改默认值就改 `app/build.gradle.kts` 里的 `providers.gradleProperty("uplus.baseUrl").getOrElse(...)`。
- Cloudflare Access 的 Service Token 在 `data/ServerConfig.kt` 的 `CF_ACCESS_CLIENT_ID` / `CF_ACCESS_CLIENT_SECRET` 填（留空则不带）。

### release 签名

签名信息从 `keystore.properties` 读取（已 gitignore，不要提交）：

```properties
storeFile=keystore/uplus-release.jks
storePassword=...
keyAlias=uplus
keyPassword=...
```

- 没有 `keystore.properties` 时构建会自动退回 debug 签名，`assembleRelease` 仍能产出可安装的包。
- 仓库对应的 release 密钥在 `keystore/uplus-release.jks`（同样被 gitignore，请自行备份）。丢了只是“新包不能覆盖安装旧包”，先卸载再装即可。
- 想换自己的密钥：删掉 `keystore/` 与 `keystore.properties`，用 `keytool -genkeypair` 重新生成，并改写 `keystore.properties`。

> wrapper 是 macOS / Linux 的 `gradlew`（sh 脚本），没有 `gradlew.bat`。在 Windows 构建需要自己跑一次 `gradle wrapper`。

释放包开了 R8 + 资源压缩。R8 保留规则来自 AAR 的 consumer rules，额外规则在 `app/proguard-rules.pro`。

## 使用的接口（`/api/v1`）

完整说明见仓库根的 [docs/API.md](../../docs/API.md)。

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| POST | `/api/v1/auth/captcha` | 发送登录验证码 |
| POST | `/api/v1/auth/login/password` | 密码登录 → token |
| POST | `/api/v1/auth/login/captcha` | 验证码登录 → token |
| POST | `/api/v1/auth/logout` | 退出登录（客户端删本地 token） |
| GET | `/api/v1/account` | 自己的账号 + 签到 / 作业状态（ETag / 304） |
| PATCH | `/api/v1/account` | 修改 `signInEnabled` / `homeworkEnabled` / `time` |
| GET | `/api/v1/experiment-courses` | 课程 / 教学班 |
| GET | `/api/v1/experiment-classmates` | 同学列表 |
| GET | `/api/v1/experiments` | 实验列表 |
| POST | `/api/v1/experiment-reports` | 开始上传报告 → 202 + jobId |
| GET | `/api/v1/experiment-reports/jobs/{jobId}` | 上传任务状态（pending / succeeded / failed） |
| GET | `/api/v1/experiment-reports/download-url` | 同学报告临时下载地址 |

请求头带 `Content-Type: application/json`、`Accept: application/json` 与 `Authorization: Bearer <token>`；服务端返回非 2xx 且 body 为 `{"error": "..."}` 时，直接把中文错误显示给用户。

## Cloudflare

经过 Cloudflare 免费版的部署要点（WAF 放行 `/api/*`、绕过缓存、Tunnel、超时等）以及客户端做的连接优化，见 [docs/CLOUDFLARE.md](../../docs/CLOUDFLARE.md)。

如果 App 顶部显示“服务器被 Cloudflare 拦下（HTTP 403）”，那是 Cloudflare 的 Managed Challenge / Bot 规则返回了 HTML，需要按文档给 `/api/*` 加跳过规则，或改用 Cloudflare Access Service Token。
