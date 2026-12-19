import SwiftUI
import UniformTypeIdentifiers

/// 实验报告页：选课程 / 教学班 → 看同学与实验 → 上传自己的报告或下载同学的。
/// 账号由会话 token 决定，这里不需要也不传账号 id。
struct ExperimentsView: View {
    @StateObject private var model = ExperimentsStore()
    @EnvironmentObject private var store: UplusStore

    @State private var showImporter = false
    @State private var showUploadConfirm = false

    private var reportContentTypes: [UTType] {
        var types: [UTType] = [.pdf]
        if let docx = UTType(filenameExtension: "docx") {
            types.append(docx)
        }
        return types
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    coursePicker
                    if model.loadingDetails {
                        LoadingRow("正在读取同学和实验…")
                    }
                    if let detailError = model.detailError {
                        ErrorText(detailError)
                    }
                    if model.selectedCourse != nil {
                        classmatesCard
                        experimentsCard
                        uploadCard
                        downloadCard
                    } else if model.coursesLoaded && !model.courses.isEmpty && !model.loadingDetails {
                        Text("先在上方选择一个课程 / 教学班。")
                            .font(.system(size: 12))
                            .foregroundStyle(Theme.muted)
                    }
                    Spacer(minLength: 8)
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 12)
            }
            .background(Theme.background.ignoresSafeArea())
            .navigationTitle("实验报告")
            .toolbar {
                ToolbarItem(placement: .navigationBarTrailing) {
                    Button("刷新") {
                        model.reload()
                    }
                    .disabled(model.uploading)
                }
            }
            .task(id: store.account?.maskedPhone ?? "") {
                if let key = store.account?.maskedPhone {
                    await model.start(accountKey: key)
                }
            }
            .fileImporter(
                isPresented: $showImporter,
                allowedContentTypes: reportContentTypes,
                allowsMultipleSelection: false
            ) { result in
                handleImport(result)
            }
            .alert("确认提交实验报告", isPresented: $showUploadConfirm) {
                Button("上传并提交") {
                    model.upload()
                }
                Button("取消", role: .cancel) {}
            } message: {
                if let course = model.selectedCourse, let experiment = model.selectedExperiment {
                    Text("用当前账号向「\(course.displayName)」的「\(experiment.name.isEmpty ? experiment.testcaseId : experiment.name)」提交「\(model.pickedFileName)」？")
                }
            }
        }
    }

    // MARK: - 课程选择

    @ViewBuilder
    private var coursePicker: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("课程 / 教学班")
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(Theme.muted)

            if model.loadingCourses && model.courses.isEmpty {
                LoadingRow("正在读取课程…")
            } else if let error = model.courseError, model.courses.isEmpty {
                ErrorText(error)
                Button("重试") {
                    Task { await model.loadCourses() }
                }
                .font(.system(size: 13))
            } else if model.courses.isEmpty && model.coursesLoaded {
                Text("这个账号在 U+ 上没有可用的课程或教学班。")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.muted)
            } else {
                Menu {
                    ForEach(model.courses.indices, id: \.self) { index in
                        Button {
                            model.selectCourse(index)
                        } label: {
                            if model.selectedCourseIndex == index {
                                Label(model.courses[index].displayName, systemImage: "checkmark")
                            } else {
                                Text(model.courses[index].displayName)
                            }
                        }
                    }
                } label: {
                    HStack(spacing: 6) {
                        Text(model.selectedCourse?.displayName ?? "请选择课程")
                            .lineLimit(1)
                            .font(.system(size: 14))
                            .foregroundStyle(Theme.text)
                        Spacer(minLength: 0)
                        Image(systemName: "chevron.up.chevron.down")
                            .font(.system(size: 11))
                            .foregroundStyle(Theme.muted)
                    }
                    .padding(.horizontal, 12)
                    .padding(.vertical, 10)
                    .background(
                        RoundedRectangle(cornerRadius: 10, style: .continuous).fill(Color.white)
                    )
                    .overlay(
                        RoundedRectangle(cornerRadius: 10, style: .continuous).stroke(Theme.line, lineWidth: 1)
                    )
                }
                .disabled(model.uploading)
            }
        }
        .cardStyle()
    }

    // MARK: - 同学

    private var classmatesCard: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(model.classmates.isEmpty ? "同学" : "同学 · \(model.classmates.count) 人")
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(Theme.text)
            Text("点击同学名字会把 UID 填入下方下载区域。")
                .font(.system(size: 11))
                .foregroundStyle(Theme.muted)

            if model.classmates.isEmpty {
                Text("这个教学班没有同学信息。")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.muted)
            } else {
                LazyVGrid(
                    columns: [GridItem(.adaptive(minimum: 104), spacing: 8)],
                    alignment: .leading,
                    spacing: 8
                ) {
                    ForEach(model.classmates.indices, id: \.self) { index in
                        let mate = model.classmates[index]
                        let selected = !model.uidInput.isEmpty && model.uidInput == mate.userId
                        Button {
                            model.pickClassmate(mate.userId)
                        } label: {
                            Text(mateLabel(mate))
                                .font(.system(size: 12))
                                .lineLimit(1)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 7)
                                .frame(maxWidth: .infinity)
                                .foregroundStyle(selected ? Color.white : Theme.text)
                                .background(
                                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                                        .fill(selected ? Theme.accent : Theme.panel)
                                )
                        }
                        .buttonStyle(.plain)
                        .disabled(mate.userId.isEmpty)
                    }
                }
            }
        }
        .cardStyle()
    }

    private func mateLabel(_ mate: ExperimentClassmate) -> String {
        var text = mate.name.isEmpty ? "未命名同学" : mate.name
        if let code = mate.code, !code.isEmpty {
            text += " \(code)"
        }
        return text
    }

    // MARK: - 实验

    private var experimentsCard: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(model.experiments.isEmpty ? "实验" : "实验 · \(model.experiments.count) 个")
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(Theme.text)
            Text("先选择一个实验，再上传或下载它的报告。已提交状态来自 U+ 平台。")
                .font(.system(size: 11))
                .foregroundStyle(Theme.muted)

            if model.experiments.isEmpty {
                Text("这个课程暂时没有实验。")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.muted)
            } else {
                LazyVGrid(
                    columns: [GridItem(.adaptive(minimum: 130), spacing: 8)],
                    alignment: .leading,
                    spacing: 8
                ) {
                    ForEach(model.experiments.indices, id: \.self) { index in
                        let experiment = model.experiments[index]
                        let selected = experiment.testcaseId == model.selectedTestcaseId
                        Button {
                            model.selectExperiment(experiment.testcaseId)
                        } label: {
                            Text(experimentLabel(experiment))
                                .font(.system(size: 12))
                                .lineLimit(2)
                                .multilineTextAlignment(.leading)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 7)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .foregroundStyle(selected ? Color.white : Theme.text)
                                .background(
                                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                                        .fill(selected ? Theme.accent : Theme.panel)
                                )
                        }
                        .buttonStyle(.plain)
                    }
                }
            }
        }
        .cardStyle()
    }

    private func experimentLabel(_ experiment: Experiment) -> String {
        let name = experiment.name.isEmpty ? experiment.testcaseId : experiment.name
        return "\(name) · \(experiment.submitted ? "已提交" : "未提交")"
    }

    // MARK: - 上传

    private var uploadCard: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("上传实验报告")
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(Theme.text)
            Text("上传到当前账号并提交到选中的实验。仅支持 docx / pdf，最大 20MB。")
                .font(.system(size: 11))
                .foregroundStyle(Theme.muted)

            HStack(spacing: 10) {
                Button("选择文件") {
                    showImporter = true
                }
                .buttonStyle(.bordered)
                .disabled(model.uploading)

                Text(model.pickedFileName.isEmpty ? "未选择文件" : model.pickedFileName)
                    .font(.system(size: 12))
                    .foregroundStyle(model.pickedFileName.isEmpty ? Theme.muted : Theme.text)
                    .lineLimit(1)
                Spacer(minLength: 0)
            }

            if let fileError = model.fileError {
                ErrorText(fileError)
            }

            Button {
                showUploadConfirm = true
            } label: {
                HStack(spacing: 8) {
                    if model.uploading {
                        ProgressView().tint(.white)
                    }
                    Text(model.uploading ? "正在上传并等待平台转换…" : "上传并提交")
                }
                .frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)
            .tint(Theme.accent)
            .disabled(model.uploading || model.selectedExperiment == nil || model.pickedData == nil)

            if model.selectedExperiment == nil {
                Text("请先选择实验。")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.muted)
            }

            if let uploadMessage = model.uploadMessage {
                SuccessText(uploadMessage)
            }
            if let uploadError = model.uploadError {
                ErrorText(uploadError)
            }
        }
        .cardStyle()
    }

    // MARK: - 下载

    private var downloadCard: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("下载同学报告")
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(Theme.text)
            Text("先选择实验，再点同学名字（或手动输入 UID），由 U+ 平台生成临时下载链接。")
                .font(.system(size: 11))
                .foregroundStyle(Theme.muted)

            TextField("同学 UID", text: Binding(
                get: { model.uidInput },
                set: { model.setUid($0) }
            ))
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .disabled(model.downloading)
            .fieldStyle()

            Button {
                model.download()
            } label: {
                HStack(spacing: 8) {
                    if model.downloading {
                        ProgressView().tint(.white)
                    }
                    Text(model.downloading ? "正在获取下载链接…" : "获取下载链接")
                }
                .frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)
            .tint(Theme.accent)
            .disabled(
                model.downloading ||
                    model.selectedExperiment == nil ||
                    model.uidInput.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            )

            if let downloadError = model.downloadError {
                ErrorText(downloadError)
            }
            if let url = model.downloadUrl {
                SuccessText("下载链接已生成。")
                Link(destination: url) {
                    Text("用浏览器打开下载链接")
                        .font(.system(size: 13, weight: .medium))
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 10)
                        .foregroundStyle(Theme.accent)
                        .background(
                            RoundedRectangle(cornerRadius: 10, style: .continuous)
                                .stroke(Theme.accent, lineWidth: 1)
                        )
                }
            }
        }
        .cardStyle()
    }

    // MARK: - 文件选择

    private func handleImport(_ result: Result<[URL], Error>) {
        switch result {
        case .failure(let error):
            model.setFileError("读取文件失败：\(error.localizedDescription)")
        case .success(let urls):
            guard let url = urls.first else { return }
            let started = url.startAccessingSecurityScopedResource()
            defer {
                if started { url.stopAccessingSecurityScopedResource() }
            }
            do {
                let values = try url.resourceValues(forKeys: [.fileSizeKey, .nameKey])
                if let size = values.fileSize, size > 20 * 1024 * 1024 {
                    model.setFileError("文件超过 20MB，请压缩后再上传")
                    return
                }
                let data = try Data(contentsOf: url)
                if data.isEmpty {
                    model.setFileError("文件为空，请重新选择")
                    return
                }
                if data.count > 20 * 1024 * 1024 {
                    model.setFileError("文件超过 20MB，请压缩后再上传")
                    return
                }
                model.setFile(name: values.name ?? url.lastPathComponent, data: data)
            } catch {
                model.setFileError("读取文件失败，请重新选择文件")
            }
        }
    }
}
