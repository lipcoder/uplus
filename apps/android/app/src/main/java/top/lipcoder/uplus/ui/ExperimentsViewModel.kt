package top.lipcoder.uplus.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import top.lipcoder.uplus.data.ApiException
import top.lipcoder.uplus.data.Experiment
import top.lipcoder.uplus.data.ExperimentClassmate
import top.lipcoder.uplus.data.ExperimentCourse
import top.lipcoder.uplus.data.UplusApi

/**
 * “实验报告”页的状态：课程 / 教学班 → 同学 + 实验 → 上传或下载报告。
 * 接口都不带账号 id，服务端按请求里的 token 操作当前账号自己的数据。
 */
class ExperimentsViewModel(
    private val api: UplusApi = UplusApi(),
) : ViewModel() {

    data class UiState(
        val courses: List<ExperimentCourse> = emptyList(),
        val loadingCourses: Boolean = false,
        val coursesLoaded: Boolean = false,
        val courseError: String? = null,
        val selectedCourseIndex: Int = -1,
        val classmates: List<ExperimentClassmate> = emptyList(),
        val experiments: List<Experiment> = emptyList(),
        val loadingDetails: Boolean = false,
        val detailError: String? = null,
        val selectedTestcaseId: String = "",
        val uidInput: String = "",
        val pickedFileName: String = "",
        /** 选中的报告文件的完整内容（最多 20MB）；未选择时为 null。 */
        val pickedBytes: ByteArray? = null,
        val fileError: String? = null,
        val uploading: Boolean = false,
        val uploadMessage: String? = null,
        val uploadError: String? = null,
        val downloading: Boolean = false,
        val downloadUrl: String? = null,
        val downloadError: String? = null,
    ) {
        val selectedCourse: ExperimentCourse? get() = courses.getOrNull(selectedCourseIndex)
        val selectedExperiment: Experiment? get() = experiments.firstOrNull { it.testcaseId == selectedTestcaseId }
    }

    private val _state = MutableStateFlow(UiState())
    val state: StateFlow<UiState> = _state.asStateFlow()

    private var accountKey = ""
    private var detailRequest = 0

    /** 账号切换（退出后重新登录）时清空旧账号的实验数据，并重新读取课程。 */
    fun start(key: String) {
        if (key == accountKey) return
        accountKey = key
        detailRequest++
        _state.value = UiState()
        loadCourses()
    }

    fun loadCourses() {
        if (_state.value.loadingCourses) return
        _state.update { it.copy(loadingCourses = true, courseError = null) }
        viewModelScope.launch {
            try {
                val courses = api.experimentCourses()
                _state.update {
                    it.copy(
                        courses = courses,
                        coursesLoaded = true,
                        loadingCourses = false,
                        courseError = null,
                    )
                }
            } catch (e: ApiException) {
                _state.update {
                    it.copy(coursesLoaded = true, loadingCourses = false, courseError = e.message)
                }
            }
        }
    }

    /** 清空当前选择，重新读取课程列表。 */
    fun reload() {
        detailRequest++
        _state.update {
            it.copy(
                selectedCourseIndex = -1,
                classmates = emptyList(),
                experiments = emptyList(),
                loadingDetails = false,
                detailError = null,
                selectedTestcaseId = "",
                uidInput = "",
                uploadMessage = null,
                uploadError = null,
                downloadUrl = null,
                downloadError = null,
                fileError = null,
            )
        }
        loadCourses()
    }

    fun selectCourse(index: Int) {
        val course = _state.value.courses.getOrNull(index) ?: return
        val seq = ++detailRequest
        _state.update {
            it.copy(
                selectedCourseIndex = index,
                classmates = emptyList(),
                experiments = emptyList(),
                loadingDetails = true,
                detailError = null,
                selectedTestcaseId = "",
                uidInput = "",
                uploadMessage = null,
                uploadError = null,
                downloadUrl = null,
                downloadError = null,
                fileError = null,
            )
        }
        viewModelScope.launch {
            try {
                val (classmates, experiments) = coroutineScope {
                    val mates = async { api.experimentClassmates(course.courseId, course.teachClassId) }
                    val tests = async { api.experiments(course.teachClassId) }
                    mates.await() to tests.await()
                }
                if (seq != detailRequest) return@launch
                _state.update {
                    it.copy(classmates = classmates, experiments = experiments, loadingDetails = false)
                }
            } catch (e: ApiException) {
                if (seq == detailRequest) {
                    _state.update { it.copy(loadingDetails = false, detailError = e.message) }
                }
            }
        }
    }

    fun selectExperiment(testcaseId: String) {
        _state.update {
            it.copy(
                selectedTestcaseId = testcaseId,
                uploadMessage = null,
                uploadError = null,
                downloadUrl = null,
                downloadError = null,
            )
        }
    }

    fun setUid(text: String) {
        _state.update { it.copy(uidInput = text, downloadUrl = null, downloadError = null) }
    }

    /** 点击同学名字：把 UID 填入下载区域。 */
    fun pickClassmate(userId: String) {
        if (userId.isBlank()) return
        _state.update { it.copy(uidInput = userId, downloadUrl = null, downloadError = null) }
    }

    fun setFile(name: String, bytes: ByteArray) {
        _state.update {
            it.copy(
                pickedFileName = name,
                pickedBytes = bytes,
                fileError = null,
                uploadMessage = null,
                uploadError = null,
            )
        }
    }

    fun setFileError(message: String) {
        _state.update {
            it.copy(
                pickedFileName = "",
                pickedBytes = null,
                fileError = message,
                uploadMessage = null,
                uploadError = null,
            )
        }
    }

    fun clearFile() {
        _state.update { it.copy(pickedFileName = "", pickedBytes = null, fileError = null) }
    }

    fun upload() {
        val current = _state.value
        val course = current.selectedCourse ?: return
        val experiment = current.selectedExperiment ?: return
        val bytes = current.pickedBytes ?: return
        if (current.uploading) return
        val seq = detailRequest

        _state.update { it.copy(uploading = true, uploadMessage = null, uploadError = null, fileError = null) }
        viewModelScope.launch {
            try {
                // 服务端立即返回 202 + jobId，实际的上传与平台格式转换在后台完成；
                // 这里每秒轮询一次任务状态，单个请求都很短，适合经过 Cloudflare。
                val job = api.startExperimentReportUpload(
                    courseId = course.courseId,
                    teachClassId = course.teachClassId,
                    testcaseId = experiment.testcaseId,
                    fileName = current.pickedFileName,
                    bytes = bytes,
                )
                var status = job
                var waited = 0L
                while (status.status != "succeeded" && status.status != "failed") {
                    if (waited >= UPLOAD_TIMEOUT_MS) {
                        throw ApiException("上传任务超时，请稍后在实验列表确认是否已提交", ApiException.Kind.OTHER)
                    }
                    delay(UPLOAD_POLL_INTERVAL_MS)
                    waited += UPLOAD_POLL_INTERVAL_MS
                    status = api.experimentReportUpload(job.jobId)
                }
                if (status.status == "failed") {
                    throw ApiException(
                        status.error?.takeIf { it.isNotBlank() } ?: "实验报告上传失败",
                        ApiException.Kind.SERVER,
                    )
                }

                val stillSame = seq == detailRequest
                _state.update {
                    it.copy(
                        uploading = false,
                        uploadMessage = if (stillSame) {
                            status.message?.takeIf { it.isNotBlank() } ?: "实验报告已上传并提交"
                        } else {
                            null
                        },
                        pickedFileName = if (stillSame) "" else it.pickedFileName,
                        pickedBytes = if (stillSame) null else it.pickedBytes,
                    )
                }
                if (stillSame) {
                    // 上传成功后重新读一次实验列表，让“已提交”标记及时刷新。
                    try {
                        val experiments = api.experiments(course.teachClassId)
                        if (seq == detailRequest && _state.value.selectedCourse == course) {
                            _state.update { state ->
                                state.copy(
                                    experiments = experiments,
                                    selectedTestcaseId = if (experiments.any { it.testcaseId == state.selectedTestcaseId }) {
                                        state.selectedTestcaseId
                                    } else {
                                        ""
                                    },
                                )
                            }
                        }
                    } catch (_: ApiException) {
                        // 列表刷新失败不影响已经成功的上传结果。
                    }
                }
            } catch (e: ApiException) {
                _state.update {
                    it.copy(
                        uploading = false,
                        uploadError = if (seq == detailRequest) e.message else null,
                    )
                }
            }
        }
    }

    private companion object {
        /** 上传任务状态轮询间隔。 */
        const val UPLOAD_POLL_INTERVAL_MS = 1_000L

        /** 客户端最多等待的上传时间；服务端的任务是 5 分钟超时。 */
        const val UPLOAD_TIMEOUT_MS = 6 * 60 * 1000L
    }

    fun download() {
        val current = _state.value
        val course = current.selectedCourse ?: return
        val experiment = current.selectedExperiment ?: return
        val uid = current.uidInput.trim()
        if (uid.isEmpty() || current.downloading) return
        val seq = detailRequest

        _state.update { it.copy(downloading = true, downloadUrl = null, downloadError = null) }
        viewModelScope.launch {
            try {
                val url = api.experimentReportDownloadUrl(
                    testcaseId = experiment.testcaseId,
                    teachClassId = course.teachClassId,
                    userId = uid,
                )
                _state.update {
                    it.copy(
                        downloading = false,
                        downloadUrl = if (seq == detailRequest) url else it.downloadUrl,
                    )
                }
            } catch (e: ApiException) {
                _state.update {
                    it.copy(
                        downloading = false,
                        downloadError = if (seq == detailRequest) e.message else it.downloadError,
                    )
                }
            }
        }
    }
}
