# 用 Cloudflare 免费版流畅访问 UPLUS

目标：手机 App 经过 Cloudflare 免费版访问自建 UPLUS API，登录、每秒轮询、上传实验报告都流畅可用。

服务端本身已经做了这些配合：

- **轮询省流量**：`GET /api/v1/account` 带 `ETag`，客户端每秒带 `If-None-Match` 轮询，状态没变时返回 `304`，没有正文。
- **gzip**：客户端 `Accept-Encoding: gzip` 时响应会压缩。
- **上传不超时**：实验报告上传改成后台任务（`202 + jobId` + 轮询状态），每个 HTTP 请求都在 1 秒内返回，不会触发 Cloudflare 免费版 **100 秒回源超时（524）**；平台的格式转换可能要等几分钟，在服务端后台继续。
- **连接复用**：Go 服务端 `IdleTimeout = 3 分钟`，比 Cloudflare 回源连接的空闲复用时间长；Android 共用同一个 OkHttpClient，iOS 共用同一个 URLSession，保持 HTTP/2 / HTTP/3 连接、复用 TLS 会话。
- **响应都很短**：除上传接口外都是小 JSON，状态码、`Content-Length` 明确。

下面是 Cloudflare 侧的建议设置（免费版都可用）。

## 1. DNS 与 HTTPS

1. 域名接入 Cloudflare，添加一条 `A` / `AAAA` 记录指向你的服务器，**橙色云（Proxied）** 打开。
2. `SSL/TLS → 概述`：加密模式选 **完全（严格）**（Full (strict)）。
   - 源站要有有效证书（Let's Encrypt 等），或者用 Cloudflare 的 Origin Certificate。
   - 不要用“灵活（Flexible）”：源站和 Cloudflare 之间是明文，且容易重定向死循环。
3. `SSL/TLS → 边缘证书`：打开 **始终使用 HTTPS（Always Use HTTPS）**，可打开 **自动 HTTPS 重写**；最低 TLS 版本选 1.2 或更高。
4. `网络`：确认 **HTTP/3（带 QUIC）** 开启（默认开启）。客户端（OkHttp 用 HTTP/2，iOS URLSession 可协商 HTTP/3）会自动受益。
5. `速度 → 优化`：打开 **Brotli**（如果没开）。gzip 已由源站支持。

## 2. 不要让 WAF / Bot 验证拦住 App（最常见的 403）

免费版的 Managed Challenge、Bot Fight Mode、Super Bot Fight Mode 可能把 API 请求当成机器人，返回 `403` 的 HTML 挑战页。原生 App 不会执行 JS，表现为：

> 服务器被 Cloudflare 拦下（HTTP 403）。请在 Cloudflare 为 …/api/* 跳过 Managed Challenge，或改用不经 Cloudflare 的地址。

处理方式（二选一）：

### 方案 A（推荐）：放行 API 路径的自定义规则

`安全性 → WAF → 自定义规则` 新建规则：

- 条件：`主机名 equals 你的域名` **并且** `URI 路径 starts with /api/`（可以再加一条 `/healthz`）
- 操作：**跳过（Skip）**
  - 跳过 Managed Challenge
  - 如果开启了 Bot Fight Mode / Super Bot Fight Mode，也在跳过项里勾选对应项（界面名称随 Cloudflare 版本略有差异）
  - 如果 Security Level 设成了 High，也一并跳过

这样浏览器访问可能仍会挑战，但 `/api/*` 的 App 请求直接进源站。

### 方案 B：Cloudflare Access + Service Token（更安全）

`Zero Trust → Access → Applications` 给这个域名建应用，策略选 **Service Auth**，只允许一个 Service Token；然后创建 Token 并把 `CF-Access-Client-Id` / `CF-Access-Client-Secret` 填进客户端配置：

- Android：`apps/android/app/src/main/java/top/lipcoder/uplus/data/ServerConfig.kt` 的 `CF_ACCESS_CLIENT_ID` / `CF_ACCESS_CLIENT_SECRET`
- iOS：`apps/ios/Uplus/Networking/UplusAPI.swift` 的 `ServerConfig.cfAccessClientId` / `cfAccessClientSecret`

客户端会在每个请求里自动带这两个头。注意这两个值会打进 App 包里，属于“共享密钥”，不要把仓库公开或把 App 发给不可信的人；也可以改成你自己的构建期注入。

## 3. 缓存：不要缓存 API

Cloudflare 默认不会缓存 `.json` / 动态响应；但如果你开了 “Cache Everything” 或页面规则把它缓存了，登录 token 隔离的数据会串。

- `缓存 → 缓存规则`：新增一条规则，`URI 路径 starts with /api/`（或整个 API 域名）→ **绕过缓存（Bypass cache）**。
- 服务端已经给所有 JSON 响应加了 `Cache-Control: no-store`，Cloudflare 不会缓存它们。
- 不需要为 `ETag` 打开 Cloudflare 缓存：ETag 是客户端和源站之间的条件请求，经过 Cloudflare 也会原样转发 `If-None-Match` / `304`。
- 如果只放 API：更推荐单独用一个子域名（如 `api.example.com`）指向 UPLUS，网站静态资源走另一个域名。

## 4. 超时、上传大小、请求方法

| 项目 | Cloudflare 免费版 | UPLUS 的对应设计 |
| --- | --- | --- |
| 回源响应超时 | 约 **100 秒**（超时返回 524） | 所有接口都很快；上传改为 `202 + jobId` 后台任务，客户端轮询任务状态，不会有一个请求等平台转换几分钟 |
| 请求体大小 | 免费版约 **100MB** | 实验报告限制 20MB，远低于上限 |
| 方法 | 支持 GET / POST / PATCH / DELETE 等 | API 用到 GET / POST / PATCH（退出登录是 POST） |
| WebSocket | 免费支持 | 不需要 |
| 请求 Header | Authorization、If-None-Match、Accept-Encoding 透传 | 已依赖这些头 |
| 重定向 | 跟随 | API 不产生重定向 |

如果偶尔看到 `524`：先看任务轮询是不是正常（上传任务已经是短请求）；真正的长请求不应该存在。若是 `502 / 503`，看源站是否在运行、端口是否被防火墙挡住。

## 5. 回源方式：开放端口或 Cloudflare Tunnel

### A. 直接回源（最常见）

1. 源站 Go 服务监听 `0.0.0.0:8097`（`UPLUS_ADDR`）。
2. 服务器防火墙（以及云厂商安全组）只允许 Cloudflare 的 IP 段访问 8097，不要对全网开放。
   Cloudflare 官方公布的 IP 列表：<https://www.cloudflare.com/ips/>
3. 用 `curl https://你的域名/healthz` 验证代理链路。

> `UPLUS_ADDR` 也可以设成 `127.0.0.1:8097` 只监听本机，用 Nginx/Caddy 反代也可以，但在免费版上直接让 Cloudflare 回源到 8097（HTTPS，完全严格）已经足够。

### B. Cloudflare Tunnel（免费，不用开端口）

```bash
cloudflared tunnel login
cloudflared tunnel create uplus
cloudflared tunnel route dns uplus api.example.com
cloudflared tunnel run --url http://127.0.0.1:8097 uplus
```

Tunnel 免费版就够用；源站只监听 `127.0.0.1:8097`，服务器不开任何入站端口。以上只是思路，具体参数以 `cloudflared` 当前文档为准。

## 6. 服务端部署推荐

```bash
# 生成并保存固定的 token 密钥（不要每次重启都重新生成）
openssl rand -hex 32 > /etc/uplus-token-secret
chmod 600 /etc/uplus-token-secret

cd /opt/uplus
UPLUS_TOKEN_SECRET="$(cat /etc/uplus-token-secret)" \
UPLUS_AI_TOKEN='...' \
UPLUS_ADDR=0.0.0.0:8097 \
UPLUS_DB=/var/lib/uplus/accounts.db \
./uplus
```

用 systemd 之类的进程管理保持运行；升级二进制时 `UPLUS_TOKEN_SECRET` 保持不变，客户端就不用重新登录。

## 7. 客户端侧已做的连接优化

| 优化 | Android | iOS |
| --- | --- | --- |
| 共用连接池 | 两个 ViewModel 共用一个 `OkHttpClient`（单例 `sharedHttpClient`） | 所有请求共用一个静态 `URLSession` |
| 并行连接上限 | OkHttp 默认（每主机 5 个并发） | `httpMaximumConnectionsPerHost = 4` |
| 轮询条件请求 | 保存 `ETag`，带 `If-None-Match`，304 时沿用本地数据 | 同左 |
| gzip | OkHttp 自动协商 / 解压 | URLSession 自动协商 / 解压 |
| 失败重试 | OkHttp `retryOnConnectionFailure(true)` | URLSession 默认重连行为 |
| 超时 | 请求 30s / 调用 45s；上传请求单独 2 分钟 | 请求 30s / 资源 300s；上传请求 `timeoutInterval = 300` |
| 前后台 | 仅前台轮询（`repeatOnLifecycle(RESUMED)`） | 仅前台轮询（`scenePhase == .active`） |
| 上传 | `202 + jobId`，每秒轮询任务，最多等 6 分钟 | 同左 |
| 401 | 清本地 token，回登录页 | 清 Keychain token，回登录页 |

如果 App 显示“被 Cloudflare 拦下（HTTP 403）”：90% 是第 2 节的 WAF / Bot 规则拦的，按第 2 节放行 `/api/*` 即可。App 对 HTML 响应有单独识别，不会把它当 JSON 解析错误而显示乱码。
