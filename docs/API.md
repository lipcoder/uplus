# UPLUS API v1

服务端只提供 HTTP JSON 接口，没有任何 HTML 页面。服务端仍然管理多个 U+ 账号（原来的 `persons` 表），但每个客户端登录后只会拿到**自己账号**的会话 token，所有接口都只返回 / 只修改 token 对应的那一个账号。

- 基础地址：`https://<你的服务端>`（本地调试默认 `http://127.0.0.1:8097`）
- 请求体：`application/json; charset=utf-8`（上传接口除外）
- 所有响应都是 JSON（包括错误），错误统一为 `{"error":"中文提示"}`
- 时间字段（`lastTime`、`expiresAt`）是 RFC3339 字符串
- 账号里的手机号只返回脱敏后的 `maskedPhone`

## 鉴权

除 `GET /healthz` 和 `/api/v1/auth/*` 的登录 / 验证码接口外，所有 `/api/v1/*` 都要带请求头：

```
Authorization: Bearer <token>
```


- token 在 `POST /api/v1/auth/login/password` 或 `POST /api/v1/auth/login/captcha` 成功后返回；是服务端用 `UPLUS_TOKEN_SECRET` 做 HMAC-SHA256 的无状态签名，载荷里只有账号 ID 与过期时间（默认 30 天）。
- 没有账号列表、按 id 访问其它账号的接口；token 对应的账号就是“我的账号”。
- `401` 表示没有 token、token 无效或过期。客户端应删除本地 token 并回到登录页。
- 退出登录：客户端调用 `POST /api/v1/auth/logout`（服务端只是确认）后删除本机 token。服务端不删除账号，不影响其它设备。
- 服务端更换 `UPLUS_TOKEN_SECRET` 后，所有旧 token 都会失效。

## 通用约定

### gzip

请求带 `Accept-Encoding: gzip` 时，响应会带 `Content-Encoding: gzip`。OkHttp 和 URLSession 默认就会协商并解压，客户端不用额外处理。

### ETag / 304（推荐用于每秒轮询）

所有 `GET` 成功响应都带 `ETag`。下一次请求带：

```
If-None-Match: "<上次的 ETag>"
```

内容没变时服务端返回 `304 Not Modified` 且没有正文。`GET /api/v1/account` 每秒轮询时建议保存并使用 `ETag`，可以大幅减少流量。

### 常见状态码

| 状态码 | 含义 |
| --- | --- |
| 200 | 成功 |
| 202 | 已接收，后台处理中（开始上传实验报告） |
| 304 | ETag 没变，无正文 |
| 400 | 请求数据 / 业务校验失败，看 `error` |
| 401 | 缺少或无效的会话 token |
| 404 | 接口不存在 / 账号不存在 / 上传任务不存在或已过期 |
| 409 / 413 | 上传内容过大等（上传接口会返回 413 或 400） |
| 415 | 请求不是 `application/json` |
| 429 | 验证码发送太频繁 |
| 502 | 服务端调用 U+ 平台失败（如验证码发送失败） |

## 数据类型

### Account

```json
{
  "maskedPhone": "138**0000",
  "signInEnabled": true,
  "homeworkEnabled": false,
  "time": 10,
  "lastTime": "2026-12-19T11:30:00+08:00",
  "signIn": {
    "status": "等待课程签到",
    "remainingSeconds": null,
    "courseSignInId": "",
    "signInCode": "482913"
  },
  "homework": {
    "status": "已关闭",
    "pending": 0,
    "courses": [
      {
        "name": "高等数学",
        "hasHomework": true,
        "pending": 2,
        "pendingSubmit": 0,
        "submitted": 1,
        "skipped": 0,
        "expired": 0,
        "label": "2 题待答"
      }
    ]
  }
}
```

| 字段 | 说明 |
| --- | --- |
| `maskedPhone` | 脱敏手机号（前 3 位 + `**` + 后 4 位） |
| `signInEnabled` / `homeworkEnabled` | 自动签到 / 自动作业开关 |
| `time` | 签到时间：本次签到剩余多少秒时自动签到（1–86400） |
| `lastTime` | 最近一次签到成功时间，可能为 `null` |
| `signIn.status` | 签到状态的文字说明（如“等待课程签到”“已关闭”） |
| `signIn.remainingSeconds` | 当前签到剩余秒数；没有进行中的签到时为 `null` |
| `signIn.courseSignInId` | 当前签到 ID |
| `signIn.signInCode` | 签到码，服务端只在有值时返回（`omitempty`） |
| `homework.status` | 作业状态文字 |
| `homework.pending` | 待作答题目数 |
| `homework.courses` | 每门课程的作业快照；没有内容时该字段可能不出现（`omitempty`） |
| `course.name` / `hasHomework` | 课程名 / 是否有作业 |
| `course.pending` / `pendingSubmit` / `submitted` / `expired` / `skipped` | 各状态的作业数（`skipped` 省略为 0） |
| `course.label` | 服务端拼好的展示文案，如“2 题待答” |
| `course.error` / `warning` | 读取失败的原因 / 部分失败提示（有才出现） |

### 其它

```text
ExperimentCourse   { "courseId","courseName","teachClassId","teachClassName"? }
ExperimentClassmate{ "userId","name","code"? }
Experiment         { "testcaseId","name","submitted" }
UploadJob          { "jobId","status","message"?,"error"? }   status: pending | succeeded | failed
MessageResponse    { "message" }
```

---

## 接口

### GET /healthz

不需要 token。`200 {"status":"ok"}`。

### POST /api/v1/auth/captcha

给手机号发送 U+ 登录短信验证码（同一手机号 60 秒冷却、每小时 5 次；全局也有频率限制）。

请求：

```json
{ "phone": "13800000000" }
```

成功 `200 {"message":"验证码已发送"}`。错误：`400` 手机号格式不正确 / 为空，`429` 验证码发送太频繁，`502` 平台发送失败。

### POST /api/v1/auth/login/password

用手机号 + 密码登录（首次使用会创建账号记录），成功后返回会话 token 与自己的账号。

```json
{ "phone": "13800000000", "password": "your-password" }
```

成功 `200`：

```json
{
  "token": "eyJzdWIiOjEsImV4cCI6MTc5...Base64Url签名",
  "expiresAt": "2027-01-18T12:00:00+08:00",
  "account": { "maskedPhone": "138**0000", "...": "见 Account" }
}
```

错误：`400` 手机号或密码为空 / “认证失败，请检查手机号和密码后重试”，`415` 非 JSON。

### POST /api/v1/auth/login/captcha

用手机号 + 短信验证码登录（首次使用会创建账号记录）。

```json
{ "phone": "13800000000", "captcha": "123456" }
```

成功与密码登录相同（`token` / `expiresAt` / `account`）。错误：`400` “验证码错误或已过期，请重新获取”等。

> 密码登录会把 U+ 密码保存在服务端（用于 token 失效后自动重新认证）；验证码登录不保存密码。这是原有逻辑。

### POST /api/v1/auth/logout

需要 token。`200 {"message":"已退出登录"}`。由于 token 无状态，服务端不保存会话；客户端应删除本地 token。

### GET /api/v1/account

需要 token。返回自己的账号：

```json
{ "account": { "maskedPhone": "138**0000", "...": "见 Account" } }
```

支持 `ETag` / `If-None-Match`（`304`）。错误：`401`，`404` 账号不存在（极少见：数据库里账号被删了但 token 还没过期）。

### PATCH /api/v1/account

需要 token。只传要修改的字段，至少一个：

```json
{ "signInEnabled": true, "homeworkEnabled": false, "time": 30 }
```

成功 `200 {"account": { ...修改后的完整账号... }}`。错误：`400` “请提供要修改的设置” / “签到时间必须是 1 到 86400 之间的整数秒”，`401`，`404`。未知字段会被拒绝（`400`）。

### GET /api/v1/experiment-courses

需要 token。返回该账号在 U+ 上的课程 / 教学班组合：

```json
{ "courses": [
  { "courseId": "c1", "courseName": "高等数学", "teachClassId": "tc1", "teachClassName": "一班" }
] }
```

### GET /api/v1/experiment-classmates?courseId=...&teachClassId=...

需要 token。返回教学班里的同学：

```json
{ "classmates": [ { "userId": "u-1", "name": "同学甲", "code": "001" } ] }
```

缺少参数 `400` “请先选择课程”。

### GET /api/v1/experiments?teachClassId=...

需要 token。返回该教学班的实验列表，`submitted` 表示自己是否已提交：

```json
{ "experiments": [ { "testcaseId": "tc-1", "name": "实验一", "submitted": false } ] }
```

### POST /api/v1/experiment-reports

需要 token，`multipart/form-data`：

| 字段 | 说明 |
| --- | --- |
| `courseId` | 课程 ID |
| `teachClassId` | 教学班 ID |
| `testcaseId` | 实验 ID |
| `file` | 实验报告文件（仅 `.docx` / `.pdf`，≤ 20MB） |

服务端不会等平台格式转换完成：它先保存文件、立即返回 `202`，上传与提交在**后台任务**里继续（最长 5 分钟）。

成功 `202`：

```json
{ "jobId": "0f8c...", "status": "pending" }
```

错误：`400` 缺少字段 / 文件为空 / 文件类型不支持，`401`，`413` 超过 20MB。

### GET /api/v1/experiment-reports/jobs/{jobId}

需要 token。轮询上传任务状态（建议每秒一次）：

```json
{ "jobId": "0f8c...", "status": "succeeded", "message": "实验报告已上传并提交" }
```

- `pending`：还在上传 / 等平台转换
- `succeeded`：完成（带 `message`）
- `failed`：失败（带 `error`，例如“实验报告格式转换失败”）

任务只保存在服务端内存里，按账号隔离，别人拿到 jobId 也查不到；完成后最多保留 15 分钟，服务重启会丢失未完成任务。`404` “上传任务不存在或已过期”。

### GET /api/v1/experiment-reports/download-url?testcaseId=...&teachClassId=...&userId=...

需要 token。换取某位同学在某次实验里提交的报告临时下载地址：

```json
{ "url": "https://obs.example/report.docx?Expires=...&Signature=..." }
```

`userId` 从同学列表（或同学 UID 输入框）获得。错误：`400` “请选择实验并填写同学 UID”等。

---

## 示例：一次完整流程（curl）

```bash
BASE=http://127.0.0.1:8097

# 1) 发验证码
curl -s -X POST "$BASE/api/v1/auth/captcha" \
  -H 'Content-Type: application/json' -d '{"phone":"13800000000"}'

# 2) 验证码登录 → 拿到 token
TOKEN=$(curl -s -X POST "$BASE/api/v1/auth/login/captcha" \
  -H 'Content-Type: application/json' \
  -d '{"phone":"13800000000","captcha":"123456"}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["token"])')

# 3) 看自己的账号（带 token）
curl -s "$BASE/api/v1/account" -H "Authorization: Bearer $TOKEN"

# 4) 打开自动签到
curl -s -X PATCH "$BASE/api/v1/account" -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"signInEnabled":true}'

# 5) ETag 轮询：保存响应头 ETag，下一次带 If-None-Match
curl -si "$BASE/api/v1/account" -H "Authorization: Bearer $TOKEN" | grep -i '^etag:'

# 6) 上传实验报告（202 + jobId），再轮询任务状态
curl -s -X POST "$BASE/api/v1/experiment-reports" -H "Authorization: Bearer $TOKEN" \
  -F courseId=c1 -F teachClassId=tc1 -F testcaseId=tc-1 -F 'file=@report.docx'
curl -s "$BASE/api/v1/experiment-reports/jobs/<jobId>" -H "Authorization: Bearer $TOKEN"

# 7) 退出登录（之后客户端删掉本地 token）
curl -s -X POST "$BASE/api/v1/auth/logout" -H "Authorization: Bearer $TOKEN"
```

## 旧接口的对应关系

| 旧接口（多账号列表，已删除） | 新接口（登录后只读自己） |
| --- | --- |
| `GET /api/accounts` | `GET /api/v1/account` |
| `POST /api/accounts` | `POST /api/v1/auth/login/password` 或 `/captcha` |
| `POST /api/accounts/captcha` | `POST /api/v1/auth/captcha` |
| `PATCH /api/accounts/{id}` | `PATCH /api/v1/account` |
| `DELETE /api/accounts/{id}` | `POST /api/v1/auth/logout`（只删本地 token，不删服务端账号） |
| `GET /api/accounts/{id}/experiment-courses` | `GET /api/v1/experiment-courses` |
| `GET /api/accounts/{id}/experiment-classmates` | `GET /api/v1/experiment-classmates` |
| `GET /api/accounts/{id}/experiments` | `GET /api/v1/experiments` |
| `POST /api/accounts/{id}/experiment-reports` | `POST /api/v1/experiment-reports`（现在返回 202 + jobId） |
| `GET /api/accounts/{id}/experiment-reports/download-url` | `GET /api/v1/experiment-reports/download-url` |
