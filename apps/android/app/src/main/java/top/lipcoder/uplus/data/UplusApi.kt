package top.lipcoder.uplus.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import okhttp3.Headers
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import top.lipcoder.uplus.BuildConfig
import java.io.IOException
import java.net.ConnectException
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import java.time.Duration
import javax.net.ssl.SSLException

/** 调用服务端失败时抛出；message 直接展示给用户。 */
class ApiException(
    message: String,
    val kind: Kind = Kind.OTHER,
    /** HTTP 状态码；离线、解析失败等拿不到响应时为 null。 */
    val statusCode: Int? = null,
) : Exception(message) {

    enum class Kind {
        /** 网络不通、超时、DNS 失败等。 */
        OFFLINE,

        /** 被 Cloudflare 之类的网关用 HTML 挑战页拦下。 */
        BLOCKED,

        /** 服务端返回了错误信息。 */
        SERVER,

        /** 其它异常，例如响应格式不对。 */
        OTHER,
    }
}

/**
 * 单用户视角的 UPLUS API（/api/v1）客户端。服务端管理多个账号，但每个客户端只操作
 * 自己登录后拿到的 token 对应的账号，所以接口路径里没有账号 id：
 *
 * POST   /api/v1/auth/captcha                 发送登录验证码
 * POST   /api/v1/auth/login/password           密码登录 → token
 * POST   /api/v1/auth/login/captcha            验证码登录 → token
 * POST   /api/v1/auth/logout                   退出登录（客户端删掉 token）
 * GET    /api/v1/account                      自己的账号 + 签到/作业状态（支持 ETag/304）
 * PATCH  /api/v1/account                      修改开关与签到时间
 * GET    /api/v1/experiment-courses           课程 / 教学班
 * GET    /api/v1/experiment-classmates         同学列表
 * GET    /api/v1/experiments                  实验列表
 * POST   /api/v1/experiment-reports            开始上传实验报告 → 202 + jobId
 * GET    /api/v1/experiment-reports/jobs/{id}  查询上传任务状态
 * GET    /api/v1/experiment-reports/download-url
 *
 * 需要登录的接口从 [UplusSession.token] 取 token，放在 Authorization: Bearer 头里。
 */
class UplusApi(
    private val baseUrl: String = ServerConfig.baseUrl,
    private val client: OkHttpClient = sharedHttpClient,
) {

    /** 账号轮询结果：notModified = true 表示服务端返回 304，沿用本地的账号即可。 */
    data class AccountSnapshot(
        val account: Account?,
        val etag: String?,
        val notModified: Boolean,
    )

    private val json = Json {
        ignoreUnknownKeys = true
        coerceInputValues = true
    }

    private val jsonMediaType = "application/json; charset=utf-8".toMediaType()

    /** 上传报告的请求可能要等平台转换，默认 45 秒不够；任务轮询本身还是很快的。 */
    private val uploadClient: OkHttpClient by lazy {
        client.newBuilder()
            .callTimeout(Duration.ofMinutes(2))
            .readTimeout(Duration.ofMinutes(2))
            .build()
    }

    /**
     * 拉取自己的账号。带上上次的 ETag 时，如果账号状态没变，服务端返回 304，不传正文。
     */
    suspend fun account(etag: String? = null): AccountSnapshot {
        val builder = Request.Builder()
            .url(url("/api/v1/account"))
            .get()
            .headers(commonHeaders())
        if (!etag.isNullOrBlank()) builder.header("If-None-Match", etag)
        val raw = send(builder.build())
        if (raw.code == 304) {
            return AccountSnapshot(account = null, etag = etag, notModified = true)
        }
        val body = ensureOk(raw)
        val account = decode(AccountEnvelope.serializer(), body, "账号信息").account
            ?: throw ApiException("服务端没有返回账号信息", ApiException.Kind.OTHER)
        return AccountSnapshot(account = account, etag = raw.etag, notModified = false)
    }

    suspend fun sendCaptcha(phone: String) {
        val payload = buildJsonObject { put("phone", phone) }
        execute(jsonRequest(url("/api/v1/auth/captcha"), payload, "POST"))
    }

    suspend fun loginWithPassword(phone: String, password: String): LoginResponse {
        val payload = buildJsonObject {
            put("phone", phone)
            put("password", password)
        }
        return loginFrom(execute(jsonRequest(url("/api/v1/auth/login/password"), payload, "POST")))
    }

    suspend fun loginWithCaptcha(phone: String, captcha: String): LoginResponse {
        val payload = buildJsonObject {
            put("phone", phone)
            put("captcha", captcha)
        }
        return loginFrom(execute(jsonRequest(url("/api/v1/auth/login/captcha"), payload, "POST")))
    }

    /** 退出登录：服务端只是确认；客户端随后删掉自己保存的 token。 */
    suspend fun logout() {
        execute(jsonRequest(url("/api/v1/auth/logout"), buildJsonObject { }, "POST"))
    }

    suspend fun updateSettings(
        signInEnabled: Boolean? = null,
        homeworkEnabled: Boolean? = null,
        time: Int? = null,
    ): Account {
        if (signInEnabled == null && homeworkEnabled == null && time == null) {
            throw ApiException("没有需要修改的设置", ApiException.Kind.OTHER)
        }
        val payload = buildJsonObject {
            signInEnabled?.let { put("signInEnabled", it) }
            homeworkEnabled?.let { put("homeworkEnabled", it) }
            time?.let { put("time", it) }
        }
        return accountFrom(execute(jsonRequest(url("/api/v1/account"), payload, "PATCH")))
    }

    suspend fun experimentCourses(): List<ExperimentCourse> =
        decode(
            ExperimentCoursesEnvelope.serializer(),
            execute(get("/api/v1/experiment-courses")),
            "实验课程",
        ).courses

    suspend fun experimentClassmates(courseId: String, teachClassId: String): List<ExperimentClassmate> =
        decode(
            ExperimentClassmatesEnvelope.serializer(),
            execute(
                get(
                    "/api/v1/experiment-classmates",
                    "courseId" to courseId,
                    "teachClassId" to teachClassId,
                ),
            ),
            "同学列表",
        ).classmates

    suspend fun experiments(teachClassId: String): List<Experiment> =
        decode(
            ExperimentsEnvelope.serializer(),
            execute(get("/api/v1/experiments", "teachClassId" to teachClassId)),
            "实验列表",
        ).experiments

    /**
     * 开始上传并提交实验报告。服务端立即返回 202 + jobId，实际的上传与平台格式转换在后台执行，
     * 再用 [experimentReportUpload] 轮询任务状态。这样请求都很短，不会被 Cloudflare 100 秒超时打断。
     */
    suspend fun startExperimentReportUpload(
        courseId: String,
        teachClassId: String,
        testcaseId: String,
        fileName: String,
        bytes: ByteArray,
    ): UploadJob {
        val multipart = MultipartBody.Builder()
            .setType(MultipartBody.FORM)
            .addFormDataPart("courseId", courseId)
            .addFormDataPart("teachClassId", teachClassId)
            .addFormDataPart("testcaseId", testcaseId)
            .addFormDataPart("file", fileName, bytes.toRequestBody(mimeTypeOf(fileName).toMediaType()))
            .build()
        val request = Request.Builder()
            .url(url("/api/v1/experiment-reports"))
            .post(multipart)
            .headers(commonHeaders())
            .build()
        return decode(UploadJob.serializer(), execute(request, uploadClient), "上传任务")
    }

    /** 查询上传任务状态：pending / succeeded / failed。 */
    suspend fun experimentReportUpload(jobId: String): UploadJob =
        decode(
            UploadJob.serializer(),
            execute(get("/api/v1/experiment-reports/jobs/$jobId")),
            "上传任务",
        )

    /** 获取某位同学在某次实验中的报告临时下载链接。 */
    suspend fun experimentReportDownloadUrl(
        testcaseId: String,
        teachClassId: String,
        userId: String,
    ): String =
        decode(
            DownloadUrlResponse.serializer(),
            execute(
                get(
                    "/api/v1/experiment-reports/download-url",
                    "testcaseId" to testcaseId,
                    "teachClassId" to teachClassId,
                    "userId" to userId,
                ),
            ),
            "下载链接",
        ).url

    private fun url(path: String, vararg query: Pair<String, String>): HttpUrl {
        val builder = (baseUrl.trimEnd('/') + path).toHttpUrl().newBuilder()
        for ((name, value) in query) {
            builder.addQueryParameter(name, value)
        }
        return builder.build()
    }

    private fun get(path: String, vararg query: Pair<String, String>): Request =
        Request.Builder()
            .url(url(path, *query))
            .get()
            .headers(commonHeaders())
            .build()

    private fun jsonRequest(target: HttpUrl, payload: JsonObject, method: String): Request =
        Request.Builder()
            .url(target)
            .method(method, payload.toString().toRequestBody(jsonMediaType))
            .headers(commonHeaders())
            .build()

    private fun loginFrom(body: String): LoginResponse {
        val response = decode(LoginResponse.serializer(), body, "登录结果")
        if (response.token.isBlank()) {
            throw ApiException("服务端没有返回登录凭证", ApiException.Kind.OTHER)
        }
        return response
    }

    private fun accountFrom(body: String): Account =
        decode(AccountEnvelope.serializer(), body, "账号信息").account
            ?: throw ApiException("服务端没有返回账号信息", ApiException.Kind.OTHER)

    private fun <T> decode(serializer: KSerializer<T>, body: String, what: String): T =
        try {
            json.decodeFromString(serializer, body)
        } catch (e: Exception) {
            throw ApiException("解析${what}失败：${e.message ?: "响应格式不正确"}", ApiException.Kind.OTHER)
        }

    private fun commonHeaders(): Headers =
        Headers.Builder()
            .add("Accept", "application/json")
            .add("User-Agent", "UPLUS-Android/${BuildConfig.VERSION_NAME}")
            .apply {
                UplusSession.token?.takeIf { it.isNotBlank() }?.let { add("Authorization", "Bearer $it") }
                if (ServerConfig.CF_ACCESS_CLIENT_ID.isNotBlank()) {
                    add("CF-Access-Client-Id", ServerConfig.CF_ACCESS_CLIENT_ID)
                    add("CF-Access-Client-Secret", ServerConfig.CF_ACCESS_CLIENT_SECRET)
                }
            }
            .build()

    /** 服务端响应（不做状态码判断），用于需要自己处理 304 的接口。 */
    private data class RawResponse(
        val code: Int,
        val etag: String?,
        val contentType: String?,
        val cfMitigated: Boolean,
        val body: String,
    )

    private suspend fun send(request: Request, engine: OkHttpClient = client): RawResponse =
        withContext(Dispatchers.IO) {
            val response = try {
                engine.newCall(request).execute()
            } catch (e: IOException) {
                throw ApiException(offlineMessage(e), ApiException.Kind.OFFLINE)
            }
            response.use { resp ->
                RawResponse(
                    code = resp.code,
                    etag = resp.header("ETag"),
                    contentType = resp.header("Content-Type"),
                    cfMitigated = resp.header("cf-mitigated") != null,
                    body = resp.body.string(),
                )
            }
        }

    private fun ensureOk(raw: RawResponse): String {
        if (raw.code in 200..299) return raw.body
        throw errorFor(raw)
    }

    private suspend fun execute(request: Request, engine: OkHttpClient = client): String =
        ensureOk(send(request, engine))

    private fun errorFor(raw: RawResponse): ApiException {
        val code = raw.code
        val contentType = raw.contentType.orEmpty()
        val looksHtml = contentType.contains("text/html", ignoreCase = true) ||
            raw.body.trimStart().startsWith("<")

        // Cloudflare 的 Managed Challenge / 代理错误页都是 HTML，原生客户端拿不到 cookie，只能提示用户去放行。
        if (looksHtml) {
            val challenged = raw.cfMitigated || code == 403 || code == 503
            val hint = if (challenged) {
                "服务器被 Cloudflare 拦下（HTTP $code）。请在 Cloudflare 为 $baseUrl/api/* 跳过 Managed Challenge，" +
                    "或改用不经 Cloudflare 的地址。"
            } else {
                "服务器返回了 HTML 页面（HTTP $code），可能被反向代理或网关拦截。"
            }
            return ApiException(hint, ApiException.Kind.BLOCKED, code)
        }

        val message = runCatching {
            (json.parseToJsonElement(raw.body) as? JsonObject)
                ?.get("error")
                ?.let { it as? JsonPrimitive }
                ?.content
        }.getOrNull()

        if (!message.isNullOrBlank()) {
            val kind = if (code == 404) ApiException.Kind.OTHER else ApiException.Kind.SERVER
            return ApiException(message, kind, code)
        }

        return when (code) {
            404 -> ApiException("接口不存在（HTTP 404）", ApiException.Kind.SERVER, code)
            502, 503, 504 -> ApiException("服务器暂时不可用（HTTP $code），请稍后重试", ApiException.Kind.SERVER, code)
            else -> ApiException("请求失败（HTTP $code）", ApiException.Kind.SERVER, code)
        }
    }

    private fun offlineMessage(e: IOException): String {
        val host = baseUrl.removePrefix("https://").removePrefix("http://")
        return when (e) {
            is UnknownHostException -> "找不到服务器 $host，请检查网络"
            is ConnectException -> "无法连接到 $host，请检查网络或服务端是否在运行"
            is SocketTimeoutException -> "连接 $host 超时，请稍后重试"
            is SSLException -> "与 $host 的 HTTPS 连接失败：${e.message ?: "证书可能不被信任"}"
            else -> "连接 $host 失败：${e.message ?: "请检查网络"}"
        }
    }

    private companion object {
        fun mimeTypeOf(fileName: String): String = when (fileName.substringAfterLast('.', "").lowercase()) {
            "pdf" -> "application/pdf"
            "docx" -> "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
            else -> "application/octet-stream"
        }
    }
}

/**
 * 两个 ViewModel（账号 / 实验报告）共用同一个 OkHttpClient：
 * 共享连接池、HTTP/2 连接和 TLS 会话，前台每秒轮询时不会反复建连。
 * OkHttp 会自动带上 Accept-Encoding: gzip 并解压服务端的 gzip 响应。
 */
private val sharedHttpClient: OkHttpClient by lazy {
    OkHttpClient.Builder()
        .connectTimeout(Duration.ofSeconds(10))
        .readTimeout(Duration.ofSeconds(30))
        .callTimeout(Duration.ofSeconds(45))
        .retryOnConnectionFailure(true)
        .build()
}
