import Foundation

/// 与 Go 端 server.SignInStatus 一一对应。
struct SignInStatus: Codable, Equatable {
    var status: String = ""
    /// 本次签到剩余秒数，没有进行中的签到时为 null。
    var remainingSeconds: Int?
    var courseSignInId: String = ""
    /// 服务端只在有签到码时返回（Go 端带 omitempty）。
    var signInCode: String?
}

/// 一门课程的作业快照，与 Go 端 server.CourseHomework 一一对应。
struct CourseHomework: Codable, Equatable {
    var name: String = ""
    var hasHomework: Bool = false
    var pending: Int = 0
    var pendingSubmit: Int = 0
    var submitted: Int = 0
    var skipped: Int?
    var expired: Int = 0
    var error: String?
    var warning: String?
    /// 服务端拼好的展示文案，例如“2 题待答”。
    var label: String = ""

    var displayLabel: String {
        if !label.isEmpty { return label }
        if let error, !error.isEmpty { return error }
        return "—"
    }

    /// 有待答、待提交、已截止或跳过的作业时返回 true。
    var hasTodo: Bool {
        pending > 0 || pendingSubmit > 0 || expired > 0 || (skipped ?? 0) > 0
    }
}

/// 与 Go 端 server.HomeworkStatus 一一对应。
struct HomeworkStatus: Codable, Equatable {
    var status: String = ""
    var pending: Int = 0
    var courses: [CourseHomework]?
}

/// 当前登录账号的视图（Go 端 api.accountResponse）。
/// 服务端虽然管理多个账号，但这里只返回 token 对应的那一个，所以没有 id。
/// 手机号由服务端脱敏成 maskedPhone，客户端拿不到完整号码。
struct Account: Codable, Equatable {
    var maskedPhone: String = ""
    var signInEnabled: Bool = false
    var homeworkEnabled: Bool = false
    /// 签到时间：本次签到剩余多少秒时执行。
    var time: Int = 0
    /// RFC3339 字符串，可能为 null。
    var lastTime: String?
    var signIn: SignInStatus = SignInStatus()
    var homework: HomeworkStatus = HomeworkStatus()
}

struct AccountEnvelope: Codable, Equatable {
    var account: Account?
}

/// 登录接口的返回：会话 token + 自己的账号。
struct LoginResponse: Codable, Equatable {
    var token: String = ""
    var expiresAt: String?
    var account: Account?
}

/// 实验报告后台上传任务的状态（POST /experiment-reports 与 job 查询共用）。
struct UploadJob: Codable, Equatable {
    var jobId: String = ""
    /// pending / succeeded / failed
    var status: String = ""
    var message: String?
    var error: String?
}

/// 课程 / 教学班组合。
struct ExperimentCourse: Codable, Equatable, Identifiable {
    var courseId: String = ""
    var courseName: String = ""
    var teachClassId: String = ""
    var teachClassName: String?

    var id: String { courseId + "|" + teachClassId }

    var displayName: String {
        let name = courseName.isEmpty ? courseId : courseName
        guard let teachClassName, !teachClassName.isEmpty else { return name }
        return "\(name) · \(teachClassName)"
    }
}

/// 教学班中的一位同学。
struct ExperimentClassmate: Codable, Equatable {
    var userId: String = ""
    var name: String = ""
    var code: String?
}

/// 课程中的一个实验。
struct Experiment: Codable, Equatable {
    var testcaseId: String = ""
    var name: String = ""
    var submitted: Bool = false
}

struct ExperimentCoursesResponse: Codable {
    var courses: [ExperimentCourse] = []
}

struct ExperimentClassmatesResponse: Codable {
    var classmates: [ExperimentClassmate] = []
}

struct ExperimentsResponse: Codable {
    var experiments: [Experiment] = []
}

struct MessageResponse: Codable {
    var message: String = ""
}

struct DownloadURLResponse: Codable {
    var url: String = ""
}
