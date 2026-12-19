import Combine
import Foundation

private let uploadPollIntervalNanoseconds: UInt64 = 1_000_000_000
private let uploadTimeoutSeconds: UInt64 = 360

/// “实验报告”页的状态：课程 / 教学班 → 同学 + 实验 → 上传或下载报告。
/// 接口都不带账号 id，服务端按请求里的 token 操作当前账号自己的数据。
@MainActor
final class ExperimentsStore: ObservableObject {
    @Published var courses: [ExperimentCourse] = []
    @Published var loadingCourses = false
    @Published var coursesLoaded = false
    @Published var courseError: String?

    @Published var selectedCourseIndex: Int?
    @Published var classmates: [ExperimentClassmate] = []
    @Published var experiments: [Experiment] = []
    @Published var loadingDetails = false
    @Published var detailError: String?
    @Published var selectedTestcaseId = ""

    @Published var uidInput = ""
    @Published var pickedFileName = ""
    @Published var pickedData: Data?
    @Published var fileError: String?

    @Published var uploading = false
    @Published var uploadMessage: String?
    @Published var uploadError: String?

    @Published var downloading = false
    @Published var downloadUrl: URL?
    @Published var downloadError: String?

    private let api = UplusAPI()
    private var accountKey = ""
    private var detailRequest = 0

    var selectedCourse: ExperimentCourse? {
        guard let index = selectedCourseIndex, courses.indices.contains(index) else { return nil }
        return courses[index]
    }

    var selectedExperiment: Experiment? {
        experiments.first { $0.testcaseId == selectedTestcaseId }
    }

    /// 账号切换（退出后重新登录）时清空旧账号的实验数据，并重新读取课程。
    func start(accountKey: String) async {
        guard accountKey != self.accountKey else { return }
        self.accountKey = accountKey
        detailRequest += 1

        courses = []
        loadingCourses = false
        coursesLoaded = false
        courseError = nil
        selectedCourseIndex = nil
        classmates = []
        experiments = []
        loadingDetails = false
        detailError = nil
        selectedTestcaseId = ""
        uidInput = ""
        pickedFileName = ""
        pickedData = nil
        fileError = nil
        uploading = false
        uploadMessage = nil
        uploadError = nil
        downloading = false
        downloadUrl = nil
        downloadError = nil

        await loadCourses()
    }

    func loadCourses() async {
        guard !loadingCourses else { return }
        loadingCourses = true
        courseError = nil
        defer { loadingCourses = false }
        do {
            courses = try await api.experimentCourses()
            coursesLoaded = true
        } catch is CancellationError {
            return
        } catch {
            coursesLoaded = true
            courseError = errorText(error)
        }
    }

    /// 清空当前选择，重新读取课程列表。
    func reload() {
        detailRequest += 1
        selectedCourseIndex = nil
        classmates = []
        experiments = []
        loadingDetails = false
        detailError = nil
        selectedTestcaseId = ""
        uidInput = ""
        uploadMessage = nil
        uploadError = nil
        fileError = nil
        downloadUrl = nil
        downloadError = nil
        Task { await loadCourses() }
    }

    func selectCourse(_ index: Int) {
        guard courses.indices.contains(index) else { return }
        let course = courses[index]
        detailRequest += 1
        let seq = detailRequest

        selectedCourseIndex = index
        classmates = []
        experiments = []
        loadingDetails = true
        detailError = nil
        selectedTestcaseId = ""
        uidInput = ""
        uploadMessage = nil
        uploadError = nil
        fileError = nil
        downloadUrl = nil
        downloadError = nil

        Task {
            do {
                async let mates = api.experimentClassmates(courseId: course.courseId, teachClassId: course.teachClassId)
                async let tests = api.experiments(teachClassId: course.teachClassId)
                let (loadedClassmates, loadedExperiments) = try await (mates, tests)
                guard seq == detailRequest else { return }
                classmates = loadedClassmates
                experiments = loadedExperiments
                loadingDetails = false
            } catch is CancellationError {
                return
            } catch {
                guard seq == detailRequest else { return }
                loadingDetails = false
                detailError = errorText(error)
            }
        }
    }

    func selectExperiment(_ id: String) {
        selectedTestcaseId = id
        uploadMessage = nil
        uploadError = nil
        downloadUrl = nil
        downloadError = nil
    }

    func setUid(_ text: String) {
        uidInput = text
        downloadUrl = nil
        downloadError = nil
    }

    /// 点击同学名字：把 UID 填入下载区域。
    func pickClassmate(_ userId: String) {
        guard !userId.isEmpty else { return }
        uidInput = userId
        downloadUrl = nil
        downloadError = nil
    }

    func setFile(name: String, data: Data) {
        pickedFileName = name
        pickedData = data
        fileError = nil
        uploadMessage = nil
        uploadError = nil
    }

    func setFileError(_ message: String) {
        pickedFileName = ""
        pickedData = nil
        fileError = message
        uploadMessage = nil
        uploadError = nil
    }

    func clearFile() {
        pickedFileName = ""
        pickedData = nil
        fileError = nil
    }

    func upload() {
        guard let course = selectedCourse,
              let experiment = selectedExperiment,
              let data = pickedData,
              !uploading else { return }
        let seq = detailRequest
        let fileName = pickedFileName

        uploading = true
        uploadMessage = nil
        uploadError = nil
        fileError = nil

        Task {
            do {
                // 服务端立即返回 202 + jobId，上传与平台格式转换在后台执行；这里轮询任务状态。
                let job = try await api.startExperimentReportUpload(
                    courseId: course.courseId,
                    teachClassId: course.teachClassId,
                    testcaseId: experiment.testcaseId,
                    fileName: fileName,
                    data: data
                )
                var status = job
                var waited: UInt64 = 0
                while status.status != "succeeded" && status.status != "failed" {
                    if waited >= uploadTimeoutSeconds {
                        throw APIError(message: "上传任务超时，请稍后在实验列表确认是否已提交", statusCode: nil)
                    }
                    try await Task.sleep(nanoseconds: uploadPollIntervalNanoseconds)
                    waited += 1
                    status = try await api.experimentReportUpload(jobId: job.jobId)
                }
                if status.status == "failed" {
                    throw APIError(message: nonEmpty(status.error) ?? "实验报告上传失败", statusCode: nil)
                }

                let stillSame = seq == detailRequest
                uploading = false
                if stillSame {
                    uploadMessage = nonEmpty(status.message) ?? "实验报告已上传并提交"
                    pickedFileName = ""
                    pickedData = nil
                    await refreshExperiments(for: course, seq: seq)
                }
            } catch is CancellationError {
                uploading = false
            } catch {
                uploading = false
                if seq == detailRequest {
                    uploadError = errorText(error)
                }
            }
        }
    }

    /// 上传成功后重新读一次实验列表，让“已提交”标记及时刷新。
    private func refreshExperiments(for course: ExperimentCourse, seq: Int) async {
        do {
            let latest = try await api.experiments(teachClassId: course.teachClassId)
            guard seq == detailRequest, selectedCourse == course else { return }
            experiments = latest
            if !latest.contains(where: { $0.testcaseId == selectedTestcaseId }) {
                selectedTestcaseId = ""
            }
        } catch {
            // 列表刷新失败不影响已经成功的上传结果。
        }
    }

    func download() {
        guard let course = selectedCourse, let experiment = selectedExperiment, !downloading else { return }
        let uid = uidInput.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !uid.isEmpty else { return }

        let seq = detailRequest
        downloading = true
        downloadUrl = nil
        downloadError = nil

        Task {
            do {
                let url = try await api.experimentReportDownloadURL(
                    testcaseId: experiment.testcaseId,
                    teachClassId: course.teachClassId,
                    userId: uid
                )
                downloading = false
                if seq == detailRequest {
                    downloadUrl = url
                }
            } catch is CancellationError {
                downloading = false
            } catch {
                downloading = false
                if seq == detailRequest {
                    downloadError = errorText(error)
                }
            }
        }
    }

    private func nonEmpty(_ value: String?) -> String? {
        guard let value, !value.isEmpty else { return nil }
        return value
    }

    private func errorText(_ error: Error) -> String {
        (error as? APIError)?.message ?? error.localizedDescription
    }
}
