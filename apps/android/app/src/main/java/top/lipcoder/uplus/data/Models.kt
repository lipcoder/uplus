package top.lipcoder.uplus.data

import kotlinx.serialization.Serializable

/** 与 Go 端 server.SignInStatus 一一对应。 */
@Serializable
data class SignInStatus(
    val status: String = "",
    /** 本次签到剩余秒数，没有进行中的签到时为 null。 */
    val remainingSeconds: Int? = null,
    val courseSignInId: String = "",
    /** 服务端只在有签到码时返回（Go 端带 omitempty）。 */
    val signInCode: String? = null,
)

/** 一门课程的作业快照，与 Go 端 server.CourseHomework 一一对应。 */
@Serializable
data class CourseHomework(
    val name: String = "",
    val hasHomework: Boolean = false,
    val pending: Int = 0,
    val pendingSubmit: Int = 0,
    val submitted: Int = 0,
    val skipped: Int = 0,
    val expired: Int = 0,
    val error: String = "",
    val warning: String = "",
    /** 服务端拼好的展示文案，例如“2 题待答”。 */
    val label: String = "",
)

/** 与 Go 端 server.HomeworkStatus 一一对应。 */
@Serializable
data class HomeworkStatus(
    val status: String = "",
    val pending: Int = 0,
    val courses: List<CourseHomework> = emptyList(),
)

/**
 * 客户端自己的账号视图（来自 Go 端 api.accountResponse）。服务端管理多个账号，
 * 但登录后这里只返回 token 对应的那一个，所以没有 id。手机号由服务端脱敏成 maskedPhone。
 */
@Serializable
data class Account(
    val maskedPhone: String = "",
    val signInEnabled: Boolean = false,
    val homeworkEnabled: Boolean = false,
    /** 签到时间：本次签到剩余多少秒时执行。 */
    val time: Int = 0,
    /** RFC3339 字符串，可能为 null。 */
    val lastTime: String? = null,
    val signIn: SignInStatus = SignInStatus(),
    val homework: HomeworkStatus = HomeworkStatus(),
)

/** GET /api/v1/account 与 PATCH /api/v1/account 的返回外壳。 */
@Serializable
data class AccountEnvelope(
    val account: Account? = null,
)

/** 登录接口的返回：会话 token + 自己的账号。 */
@Serializable
data class LoginResponse(
    val token: String = "",
    /** RFC3339 字符串。 */
    val expiresAt: String? = null,
    val account: Account? = null,
)

/** 实验报告后台上传任务的状态（POST /api/v1/experiment-reports 与 job 查询共用）。 */
@Serializable
data class UploadJob(
    val jobId: String = "",
    /** pending / succeeded / failed */
    val status: String = "",
    val message: String? = null,
    val error: String? = null,
)

/** 课程 / 教学班组合。 */
@Serializable
data class ExperimentCourse(
    val courseId: String = "",
    val courseName: String = "",
    val teachClassId: String = "",
    val teachClassName: String = "",
)

/** 教学班中的一位同学。 */
@Serializable
data class ExperimentClassmate(
    val userId: String = "",
    val name: String = "",
    val code: String = "",
)

/** 课程中的一个实验。 */
@Serializable
data class Experiment(
    val testcaseId: String = "",
    val name: String = "",
    val submitted: Boolean = false,
)

@Serializable
data class ExperimentCoursesEnvelope(
    val courses: List<ExperimentCourse> = emptyList(),
)

@Serializable
data class ExperimentClassmatesEnvelope(
    val classmates: List<ExperimentClassmate> = emptyList(),
)

@Serializable
data class ExperimentsEnvelope(
    val experiments: List<Experiment> = emptyList(),
)

@Serializable
data class MessageResponse(
    val message: String = "",
)

@Serializable
data class DownloadUrlResponse(
    val url: String = "",
)
