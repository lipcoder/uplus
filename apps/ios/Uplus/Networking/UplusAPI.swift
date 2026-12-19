import Foundation

/// 调用服务端失败时抛出；message 直接展示给用户。
struct APIError: LocalizedError, Equatable {
    let message: String
    /// HTTP 状态码；离线、解析失败等拿不到响应时为 nil。
    let statusCode: Int?

    var errorDescription: String? { message }
}

enum ServerConfig {
    /// 服务端地址；改成你自己的部署地址（末尾不要带斜杠）。
    static let baseURL = URL(string: "https://uplus.lipcoder.top")!

    /// 可选：如果服务端放在 Cloudflare Access 后面，把 Service Token 填进来。
    /// 普通的 Cloudflare 代理（没有 Access）保持为空即可。
    static let cfAccessClientId = ""
    static let cfAccessClientSecret = ""
}

/// 单用户视角的 UPLUS API（/api/v1）客户端。
/// 服务端管理多个账号，但每次请求只携带本机 Keychain 里的会话 token，
/// 服务端只返回、只修改 token 对应的那一个账号：
///
/// POST   /api/v1/auth/captcha                  发送登录验证码
/// POST   /api/v1/auth/login/password            密码登录 → token
/// POST   /api/v1/auth/login/captcha             验证码登录 → token
/// POST   /api/v1/auth/logout                    退出登录（客户端删掉 token）
/// GET    /api/v1/account                       自己的账号 + 状态（支持 ETag / 304）
/// PATCH  /api/v1/account                       修改开关与签到时间
/// GET    /api/v1/experiment-courses            课程 / 教学班
/// GET    /api/v1/experiment-classmates          同学列表
/// GET    /api/v1/experiments                   实验列表
/// POST   /api/v1/experiment-reports             开始上传报告 → 202 + jobId
/// GET    /api/v1/experiment-reports/jobs/{id}   查询上传任务状态
/// GET    /api/v1/experiment-reports/download-url
struct UplusAPI {
    var baseURL: URL = ServerConfig.baseURL

    /// 账号轮询结果：notModified 表示服务端返回 304，继续用本地的账号即可。
    struct AccountFetch {
        let account: Account?
        let etag: String?
        let notModified: Bool
    }

    /// 所有 UplusAPI 实例共用一个 URLSession：共享连接池和 HTTP/2 / HTTP/3 连接，
    /// 前台每秒轮询时不用反复做 DNS、TCP、TLS 握手。
    private static let session: URLSession = {
        let configuration = URLSessionConfiguration.default
        configuration.timeoutIntervalForRequest = 30
        configuration.timeoutIntervalForResource = 300
        configuration.requestCachePolicy = .reloadIgnoringLocalCacheData
        configuration.httpMaximumConnectionsPerHost = 4
        return URLSession(configuration: configuration)
    }()

    private let decoder = JSONDecoder()
    private let encoder = JSONEncoder()

    // MARK: - 账号

    /// 拉取自己的账号。带上次的 ETag 时，如果状态没变，服务端返回 304 且不传正文。
    func account(etag: String? = nil) async throws -> AccountFetch {
        var headers: [String: String] = [:]
        if let etag, !etag.isEmpty {
            headers["If-None-Match"] = etag
        }
        let request = try makeRequest(path: "/api/v1/account", headers: headers)
        let (data, response) = try await send(request)
        if response.statusCode == 304 {
            return AccountFetch(account: nil, etag: etag, notModified: true)
        }
        let valid = try validated(data, response)
        let envelope: AccountEnvelope = try decode(valid)
        return AccountFetch(
            account: envelope.account,
            etag: response.value(forHTTPHeaderField: "ETag"),
            notModified: false
        )
    }

    func sendCaptcha(phone: String) async throws {
        let _: MessageResponse = try await fetch(
            path: "/api/v1/auth/captcha",
            method: "POST",
            json: PhonePayload(phone: phone)
        )
    }

    func loginWithPassword(phone: String, password: String) async throws -> LoginResponse {
        try await login(path: "/api/v1/auth/login/password", json: PasswordLoginPayload(phone: phone, password: password))
    }

    func loginWithCaptcha(phone: String, captcha: String) async throws -> LoginResponse {
        try await login(path: "/api/v1/auth/login/captcha", json: CaptchaLoginPayload(phone: phone, captcha: captcha))
    }

    private func login<Body: Encodable>(path: String, json body: Body) async throws -> LoginResponse {
        let response: LoginResponse = try await fetch(path: path, method: "POST", json: body)
        guard !response.token.isEmpty else {
            throw APIError(message: "服务端没有返回登录凭证", statusCode: nil)
        }
        return response
    }

    /// 退出登录：服务端只是确认；客户端随后删除 Keychain 里的 token。
    func logout() async throws {
        struct Empty: Encodable {}
        let _: MessageResponse = try await fetch(path: "/api/v1/auth/logout", method: "POST", json: Empty())
    }

    func updateSettings(signInEnabled: Bool? = nil, homeworkEnabled: Bool? = nil, time: Int? = nil) async throws -> Account {
        guard signInEnabled != nil || homeworkEnabled != nil || time != nil else {
            throw APIError(message: "没有需要修改的设置", statusCode: nil)
        }
        let envelope: AccountEnvelope = try await fetch(
            path: "/api/v1/account",
            method: "PATCH",
            json: SettingsPayload(signInEnabled: signInEnabled, homeworkEnabled: homeworkEnabled, time: time)
        )
        guard let account = envelope.account else {
            throw APIError(message: "服务端没有返回账号信息", statusCode: nil)
        }
        return account
    }

    // MARK: - 实验报告

    func experimentCourses() async throws -> [ExperimentCourse] {
        let response: ExperimentCoursesResponse = try await fetch(path: "/api/v1/experiment-courses")
        return response.courses
    }

    func experimentClassmates(courseId: String, teachClassId: String) async throws -> [ExperimentClassmate] {
        let response: ExperimentClassmatesResponse = try await fetch(
            path: "/api/v1/experiment-classmates",
            query: [
                URLQueryItem(name: "courseId", value: courseId),
                URLQueryItem(name: "teachClassId", value: teachClassId),
            ]
        )
        return response.classmates
    }

    func experiments(teachClassId: String) async throws -> [Experiment] {
        let response: ExperimentsResponse = try await fetch(
            path: "/api/v1/experiments",
            query: [URLQueryItem(name: "teachClassId", value: teachClassId)]
        )
        return response.experiments
    }

    /// 开始上传并提交实验报告。服务端立即返回 202 + jobId，实际上传与平台格式转换在后台执行；
    /// 再用 experimentReportUpload(jobId:) 查询状态。每个请求都很短，不会被 Cloudflare 100 秒超时打断。
    func startExperimentReportUpload(
        courseId: String,
        teachClassId: String,
        testcaseId: String,
        fileName: String,
        data: Data
    ) async throws -> UploadJob {
        let boundary = "uplus-\(UUID().uuidString)"
        var body = Data()

        func appendField(_ name: String, _ value: String) {
            body.appendUTF8("--\(boundary)\r\n")
            body.appendUTF8("Content-Disposition: form-data; name=\"\(name)\"\r\n\r\n")
            body.appendUTF8(value)
            body.appendUTF8("\r\n")
        }
        appendField("courseId", courseId)
        appendField("teachClassId", teachClassId)
        appendField("testcaseId", testcaseId)

        let safeName = fileName
            .replacingOccurrences(of: "\"", with: "_")
            .replacingOccurrences(of: "\r", with: "")
            .replacingOccurrences(of: "\n", with: "")
        body.appendUTF8("--\(boundary)\r\n")
        body.appendUTF8("Content-Disposition: form-data; name=\"file\"; filename=\"\(safeName)\"\r\n")
        body.appendUTF8("Content-Type: \(mimeType(of: fileName))\r\n\r\n")
        body.append(data)
        body.appendUTF8("\r\n--\(boundary)--\r\n")

        var request = try makeRequest(
            path: "/api/v1/experiment-reports",
            method: "POST",
            body: body,
            contentType: "multipart/form-data; boundary=\(boundary)"
        )
        request.timeoutInterval = 300
        let (responseData, response) = try await send(request)
        let valid = try validated(responseData, response)
        return try decode(valid)
    }

    /// 查询上传任务状态：pending / succeeded / failed。
    func experimentReportUpload(jobId: String) async throws -> UploadJob {
        let job: UploadJob = try await fetch(path: "/api/v1/experiment-reports/jobs/\(jobId)")
        return job
    }

    /// 获取某位同学在某次实验中的报告临时下载链接。
    func experimentReportDownloadURL(testcaseId: String, teachClassId: String, userId: String) async throws -> URL {
        let response: DownloadURLResponse = try await fetch(
            path: "/api/v1/experiment-reports/download-url",
            query: [
                URLQueryItem(name: "testcaseId", value: testcaseId),
                URLQueryItem(name: "teachClassId", value: teachClassId),
                URLQueryItem(name: "userId", value: userId),
            ]
        )
        guard let url = URL(string: response.url), !response.url.isEmpty else {
            throw APIError(message: "服务端返回的下载地址无效", statusCode: nil)
        }
        return url
    }

    // MARK: - 请求

    private func makeRequest(
        path: String,
        method: String = "GET",
        query: [URLQueryItem] = [],
        headers: [String: String] = [:],
        body: Data? = nil,
        contentType: String? = nil
    ) throws -> URLRequest {
        guard var components = URLComponents(url: baseURL, resolvingAgainstBaseURL: false) else {
            throw APIError(message: "服务端地址无效", statusCode: nil)
        }
        if components.path == "/" { components.path = "" }
        components.path += path
        if !query.isEmpty { components.queryItems = query }
        guard let url = components.url else {
            throw APIError(message: "请求地址无效", statusCode: nil)
        }

        var request = URLRequest(url: url)
        request.httpMethod = method
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        request.setValue("UPLUS-iOS/1.0.0", forHTTPHeaderField: "User-Agent")
        request.setValue("no-store", forHTTPHeaderField: "Cache-Control")
        for (name, value) in headers {
            request.setValue(value, forHTTPHeaderField: name)
        }
        if let token = TokenStore.load() {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        if !ServerConfig.cfAccessClientId.isEmpty {
            request.setValue(ServerConfig.cfAccessClientId, forHTTPHeaderField: "CF-Access-Client-Id")
            request.setValue(ServerConfig.cfAccessClientSecret, forHTTPHeaderField: "CF-Access-Client-Secret")
        }
        if let body {
            request.httpBody = body
            request.setValue(contentType ?? "application/json; charset=utf-8", forHTTPHeaderField: "Content-Type")
        }
        return request
    }

    private func fetch<T: Decodable>(
        path: String,
        method: String = "GET",
        query: [URLQueryItem] = [],
        body: Data? = nil,
        contentType: String? = nil
    ) async throws -> T {
        let request = try makeRequest(path: path, method: method, query: query, body: body, contentType: contentType)
        let (data, response) = try await send(request)
        let valid = try validated(data, response)
        return try decode(valid)
    }

    private func fetch<T: Decodable, Body: Encodable>(path: String, method: String, json body: Body) async throws -> T {
        let data: Data
        do {
            data = try encoder.encode(body)
        } catch {
            throw APIError(message: "构造请求失败：\(error.localizedDescription)", statusCode: nil)
        }
        return try await fetch(path: path, method: method, body: data)
    }

    private func send(_ request: URLRequest) async throws -> (Data, HTTPURLResponse) {
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await Self.session.data(for: request)
        } catch let error as URLError {
            if error.code == .cancelled { throw CancellationError() }
            throw APIError(message: offlineMessage(error), statusCode: nil)
        } catch {
            throw APIError(message: "请求失败：\(error.localizedDescription)", statusCode: nil)
        }
        guard let http = response as? HTTPURLResponse else {
            throw APIError(message: "服务器响应无效", statusCode: nil)
        }
        return (data, http)
    }

    private func validated(_ data: Data, _ response: HTTPURLResponse) throws -> Data {
        if (200..<300).contains(response.statusCode) {
            return data
        }
        throw errorFor(response, data)
    }

    private func decode<T: Decodable>(_ data: Data) throws -> T {
        do {
            return try decoder.decode(T.self, from: data)
        } catch {
            throw APIError(message: "解析服务器响应失败：\(error.localizedDescription)", statusCode: nil)
        }
    }

    private func errorFor(_ response: HTTPURLResponse, _ data: Data) -> APIError {
        let status = response.statusCode
        let body = String(data: data, encoding: .utf8) ?? ""
        let contentType = response.value(forHTTPHeaderField: "Content-Type") ?? ""
        let trimmed = body.trimmingCharacters(in: .whitespacesAndNewlines)

        // Cloudflare 的 Managed Challenge / 代理错误页都是 HTML，原生客户端拿不到 cookie，只能提示用户去放行。
        let looksHTML = contentType.lowercased().contains("text/html") || trimmed.hasPrefix("<")
        if looksHTML {
            let challenged = response.value(forHTTPHeaderField: "cf-mitigated") != nil || status == 403 || status == 503
            let message = challenged
                ? "服务器被 Cloudflare 拦下（HTTP \(status)）。请在 Cloudflare 为 \(baseURL.absoluteString)/api/* 跳过 Managed Challenge，或改用不经 Cloudflare 的地址。"
                : "服务器返回了 HTML 页面（HTTP \(status)），可能被反向代理或网关拦截。"
            return APIError(message: message, statusCode: status)
        }

        if let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
           let message = object["error"] as? String, !message.isEmpty {
            return APIError(message: message, statusCode: status)
        }

        switch status {
        case 404:
            return APIError(message: "接口不存在（HTTP 404）", statusCode: status)
        case 502, 503, 504:
            return APIError(message: "服务器暂时不可用（HTTP \(status)），请稍后重试", statusCode: status)
        default:
            return APIError(message: "请求失败（HTTP \(status)）", statusCode: status)
        }
    }

    private func offlineMessage(_ error: URLError) -> String {
        let host = baseURL.host ?? baseURL.absoluteString
        switch error.code {
        case .cannotFindHost:
            return "找不到服务器 \(host)，请检查网络"
        case .cannotConnectToHost:
            return "无法连接到 \(host)，请检查网络或服务端是否在运行"
        case .timedOut:
            return "连接 \(host) 超时，请稍后重试"
        case .secureConnectionFailed, .serverCertificateUntrusted, .serverCertificateHasBadDate,
             .serverCertificateNotYetValid, .serverCertificateHasUnknownRoot:
            return "与 \(host) 的 HTTPS 连接失败：证书可能不被信任"
        default:
            return "连接 \(host) 失败：\(error.localizedDescription)"
        }
    }

    private func mimeType(of fileName: String) -> String {
        switch URL(fileURLWithPath: fileName).pathExtension.lowercased() {
        case "pdf":
            return "application/pdf"
        case "docx":
            return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
        default:
            return "application/octet-stream"
        }
    }
}

private struct PhonePayload: Encodable {
    let phone: String
}

private struct PasswordLoginPayload: Encodable {
    let phone: String
    let password: String
}

private struct CaptchaLoginPayload: Encodable {
    let phone: String
    let captcha: String
}

private struct SettingsPayload: Encodable {
    let signInEnabled: Bool?
    let homeworkEnabled: Bool?
    let time: Int?
}

private extension Data {
    mutating func appendUTF8(_ string: String) {
        if let chunk = string.data(using: .utf8) {
            append(chunk)
        }
    }
}
