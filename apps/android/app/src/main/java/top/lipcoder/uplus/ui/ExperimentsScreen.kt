package top.lipcoder.uplus.ui

import android.content.ContentResolver
import android.net.Uri
import android.provider.OpenableColumns
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import top.lipcoder.uplus.data.Experiment
import top.lipcoder.uplus.data.ExperimentClassmate
import top.lipcoder.uplus.data.ExperimentCourse
import java.io.ByteArrayOutputStream
import java.io.InputStream

private const val MAX_REPORT_BYTES = 20 * 1024 * 1024

private val REPORT_MIME_TYPES = arrayOf(
    "application/pdf",
    "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
)

/**
 * 实验报告页：选课程 / 教学班 → 看同学与实验 → 上传自己的报告或下载同学的。
 * 接口不带账号 id：服务端按请求里的 token 识别当前账号，只读写它自己的数据。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ExperimentsScreen(
    accountKey: String,
    viewModel: ExperimentsViewModel = viewModel(),
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val uriHandler = LocalUriHandler.current
    val scope = rememberCoroutineScope()

    LaunchedEffect(accountKey) { viewModel.start(accountKey) }

    var showUploadConfirm by remember { mutableStateOf(false) }

    val picker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        scope.launch {
            val picked = withContext(Dispatchers.IO) { readPickedFile(context.contentResolver, uri) }
            when {
                picked == null -> viewModel.setFileError("读取文件失败，请重新选择文件")
                picked.second.isEmpty() -> viewModel.setFileError("文件为空，请重新选择")
                picked.second.size > MAX_REPORT_BYTES -> viewModel.setFileError("文件超过 20MB，请压缩后再上传")
                else -> viewModel.setFile(picked.first, picked.second)
            }
        }
    }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, top = 14.dp, end = 16.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(
                        text = "实验报告",
                        fontSize = 19.sp,
                        fontWeight = FontWeight.Bold,
                        color = MaterialTheme.colorScheme.onBackground,
                    )
                    Text(
                        text = "选择课程后查看同学与实验，上传或下载报告。",
                        fontSize = 11.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                TextButton(onClick = { viewModel.reload() }, enabled = !state.uploading) {
                    Text("刷新", fontSize = 13.sp)
                }
            }
        }

        item {
            CoursePicker(
                state = state,
                onRetry = viewModel::loadCourses,
                onSelect = viewModel::selectCourse,
            )
        }

        if (state.loadingDetails) {
            item { LoadingRow("正在读取同学和实验…") }
        }

        state.detailError?.let { message ->
            item { InlineError(message) }
        }

        val course = state.selectedCourse
        if (course != null) {
            item {
                ClassmatesCard(
                    classmates = state.classmates,
                    selectedUid = state.uidInput,
                    onPick = viewModel::pickClassmate,
                )
            }
            item {
                ExperimentsCard(
                    experiments = state.experiments,
                    selectedTestcaseId = state.selectedTestcaseId,
                    onSelect = viewModel::selectExperiment,
                )
            }
            item {
                UploadCard(
                    state = state,
                    onPickFile = { picker.launch(REPORT_MIME_TYPES) },
                    onUpload = { showUploadConfirm = true },
                )
            }
            item {
                DownloadCard(
                    state = state,
                    onUidChange = viewModel::setUid,
                    onDownload = viewModel::download,
                    onOpenUrl = { url ->
                        runCatching { uriHandler.openUri(url) }
                    },
                )
            }
        } else if (state.coursesLoaded && state.courses.isNotEmpty() && !state.loadingDetails) {
            item {
                Text(
                    text = "先在上方选择一个课程 / 教学班。",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }

        item { Spacer(Modifier.height(8.dp)) }
    }

    if (showUploadConfirm) {
        val course = state.selectedCourse
        val experiment = state.selectedExperiment
        if (course != null && experiment != null && state.pickedBytes != null) {
            AlertDialog(
                onDismissRequest = { showUploadConfirm = false },
                title = { Text("确认提交实验报告") },
                text = {
                    Text(
                        "用当前账号向「${courseLabel(course)}」的「${experiment.name.ifBlank { experiment.testcaseId }}」" +
                            "提交「${state.pickedFileName}」？提交后可以在实验列表里看到“已提交”。",
                    )
                },
                confirmButton = {
                    TextButton(onClick = {
                        showUploadConfirm = false
                        viewModel.upload()
                    }) { Text("上传并提交") }
                },
                dismissButton = {
                    TextButton(onClick = { showUploadConfirm = false }) { Text("取消") }
                },
            )
        }
    }
}

@Composable
private fun CoursePicker(
    state: ExperimentsViewModel.UiState,
    onRetry: () -> Unit,
    onSelect: (Int) -> Unit,
) {
    var expanded by remember { mutableStateOf(false) }

    SectionCard {
        Text(
            text = "课程 / 教学班",
            fontSize = 13.sp,
            fontWeight = FontWeight.SemiBold,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        when {
            state.loadingCourses && state.courses.isEmpty() -> LoadingRow("正在读取课程…")
            state.courseError != null && state.courses.isEmpty() -> {
                InlineError(state.courseError)
                TextButton(onClick = onRetry) { Text("重试", fontSize = 13.sp) }
            }
            state.courses.isEmpty() && state.coursesLoaded -> Text(
                text = "这个账号在 U+ 上没有可用的课程或教学班。",
                fontSize = 12.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            else -> Box(Modifier.fillMaxWidth()) {
                OutlinedButton(
                    onClick = { expanded = true },
                    modifier = Modifier.fillMaxWidth(),
                    enabled = !state.uploading,
                ) {
                    Text(
                        text = state.selectedCourse?.let(::courseLabel) ?: "请选择课程",
                        modifier = Modifier.weight(1f),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        fontSize = 13.sp,
                    )
                    Text("▾", fontSize = 13.sp)
                }
                DropdownMenu(expanded = expanded, onDismissRequest = { expanded = false }) {
                    state.courses.forEachIndexed { index, course ->
                        DropdownMenuItem(
                            text = { Text(courseLabel(course), fontSize = 13.sp) },
                            onClick = {
                                expanded = false
                                onSelect(index)
                            },
                        )
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class, ExperimentalMaterial3Api::class)
@Composable
private fun ClassmatesCard(
    classmates: List<ExperimentClassmate>,
    selectedUid: String,
    onPick: (String) -> Unit,
) {
    SectionCard {
        Text(
            text = if (classmates.isEmpty()) "同学" else "同学 · ${classmates.size} 人",
            fontSize = 14.sp,
            fontWeight = FontWeight.SemiBold,
            color = MaterialTheme.colorScheme.onSurface,
        )
        Text(
            text = "点击同学名字会把 UID 填入下方下载区域。",
            fontSize = 11.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        if (classmates.isEmpty()) {
            Text(
                text = "这个教学班没有同学信息。",
                fontSize = 12.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        } else {
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                classmates.forEach { mate ->
                    FilterChip(
                        selected = selectedUid.isNotBlank() && selectedUid == mate.userId,
                        onClick = { onPick(mate.userId) },
                        enabled = mate.userId.isNotBlank(),
                        label = {
                            Text(
                                text = mate.name.ifBlank { "未命名同学" } +
                                    if (mate.code.isNotBlank()) " ${mate.code}" else "",
                                fontSize = 12.sp,
                            )
                        },
                    )
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class, ExperimentalMaterial3Api::class)
@Composable
private fun ExperimentsCard(
    experiments: List<Experiment>,
    selectedTestcaseId: String,
    onSelect: (String) -> Unit,
) {
    SectionCard {
        Text(
            text = if (experiments.isEmpty()) "实验" else "实验 · ${experiments.size} 个",
            fontSize = 14.sp,
            fontWeight = FontWeight.SemiBold,
            color = MaterialTheme.colorScheme.onSurface,
        )
        Text(
            text = "先选择一个实验，再上传或下载它的报告。已提交状态来自 U+ 平台。",
            fontSize = 11.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        if (experiments.isEmpty()) {
            Text(
                text = "这个课程暂时没有实验。",
                fontSize = 12.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        } else {
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                experiments.forEach { experiment ->
                    FilterChip(
                        selected = experiment.testcaseId == selectedTestcaseId,
                        onClick = { onSelect(experiment.testcaseId) },
                        label = {
                            Text(
                                text = experiment.name.ifBlank { experiment.testcaseId } +
                                    " · " + if (experiment.submitted) "已提交" else "未提交",
                                fontSize = 12.sp,
                            )
                        },
                    )
                }
            }
        }
    }
}

@Composable
private fun UploadCard(
    state: ExperimentsViewModel.UiState,
    onPickFile: () -> Unit,
    onUpload: () -> Unit,
) {
    val experiment = state.selectedExperiment

    SectionCard {
        Text(
            text = "上传实验报告",
            fontSize = 14.sp,
            fontWeight = FontWeight.SemiBold,
            color = MaterialTheme.colorScheme.onSurface,
        )
        Text(
            text = "上传到当前账号并提交到选中的实验。仅支持 docx / pdf，最大 20MB。",
            fontSize = 11.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )

        Row(verticalAlignment = Alignment.CenterVertically) {
            OutlinedButton(onClick = onPickFile, enabled = !state.uploading) {
                Text("选择文件", fontSize = 13.sp)
            }
            Spacer(Modifier.width(10.dp))
            Text(
                text = state.pickedFileName.ifBlank { "未选择文件" },
                modifier = Modifier.weight(1f),
                fontSize = 12.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                color = if (state.pickedFileName.isBlank()) {
                    MaterialTheme.colorScheme.onSurfaceVariant
                } else {
                    MaterialTheme.colorScheme.onSurface
                },
            )
        }

        state.fileError?.let { InlineError(it) }

        Button(
            onClick = onUpload,
            enabled = !state.uploading && experiment != null && state.pickedBytes != null,
            modifier = Modifier.fillMaxWidth(),
        ) {
            if (state.uploading) {
                CircularProgressIndicator(
                    modifier = Modifier.size(14.dp),
                    strokeWidth = 2.dp,
                    color = MaterialTheme.colorScheme.onPrimary,
                )
                Spacer(Modifier.width(8.dp))
            }
            Text(
                text = if (state.uploading) "正在上传并等待平台转换…" else "上传并提交",
                fontSize = 13.sp,
            )
        }

        if (experiment == null) {
            Text(
                text = "请先选择实验。",
                fontSize = 11.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }

        state.uploadMessage?.let { InlineSuccess(it) }
        state.uploadError?.let { InlineError(it) }
    }
}

@Composable
private fun DownloadCard(
    state: ExperimentsViewModel.UiState,
    onUidChange: (String) -> Unit,
    onDownload: () -> Unit,
    onOpenUrl: (String) -> Unit,
) {
    SectionCard {
        Text(
            text = "下载同学报告",
            fontSize = 14.sp,
            fontWeight = FontWeight.SemiBold,
            color = MaterialTheme.colorScheme.onSurface,
        )
        Text(
            text = "先选择实验，再点同学名字（或手动输入 UID），由 U+ 平台生成临时下载链接。",
            fontSize = 11.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )

        OutlinedTextField(
            value = state.uidInput,
            onValueChange = onUidChange,
            modifier = Modifier.fillMaxWidth(),
            label = { Text("同学 UID") },
            singleLine = true,
            enabled = !state.downloading,
        )

        Button(
            onClick = onDownload,
            enabled = !state.downloading && state.selectedExperiment != null && state.uidInput.isNotBlank(),
            modifier = Modifier.fillMaxWidth(),
        ) {
            if (state.downloading) {
                CircularProgressIndicator(
                    modifier = Modifier.size(14.dp),
                    strokeWidth = 2.dp,
                    color = MaterialTheme.colorScheme.onPrimary,
                )
                Spacer(Modifier.width(8.dp))
            }
            Text(
                text = if (state.downloading) "正在获取下载链接…" else "获取下载链接",
                fontSize = 13.sp,
            )
        }

        state.downloadError?.let { InlineError(it) }
        state.downloadUrl?.let { url ->
            InlineSuccess("下载链接已生成。")
            OutlinedButton(
                onClick = { onOpenUrl(url) },
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text("用浏览器打开下载链接", fontSize = 13.sp)
            }
        }
    }
}

@Composable
private fun SectionCard(content: @Composable ColumnScope.() -> Unit) {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(18.dp),
        color = MaterialTheme.colorScheme.surface,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
    ) {
        Column(
            modifier = Modifier.padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
            content = content,
        )
    }
}

@Composable
private fun LoadingRow(text: String) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        CircularProgressIndicator(
            modifier = Modifier.size(14.dp),
            strokeWidth = 2.dp,
            color = MaterialTheme.colorScheme.primary,
        )
        Spacer(Modifier.width(8.dp))
        Text(text, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun InlineError(message: String) {
    Text(
        text = message,
        fontSize = 12.sp,
        lineHeight = 18.sp,
        color = MaterialTheme.colorScheme.error,
    )
}

@Composable
private fun InlineSuccess(message: String) {
    Text(
        text = message,
        fontSize = 12.sp,
        lineHeight = 18.sp,
        color = MaterialTheme.colorScheme.primary,
    )
}

private fun courseLabel(course: ExperimentCourse): String {
    val name = course.courseName.ifBlank { course.courseId }
    return if (course.teachClassName.isBlank()) name else "$name · ${course.teachClassName}"
}

/** 读取系统文件选择器返回的 Uri：文件名 + 最多 MAX_REPORT_BYTES+1 字节内容。 */
private fun readPickedFile(resolver: ContentResolver, uri: Uri): Pair<String, ByteArray>? = try {
    val name = queryDisplayName(resolver, uri)?.takeIf { it.isNotBlank() }
        ?: uri.lastPathSegment?.substringAfterLast('/')?.takeIf { it.isNotBlank() }
        ?: "report"
    val stream = resolver.openInputStream(uri)
    if (stream == null) {
        null
    } else {
        name to stream.use { readUpTo(it, MAX_REPORT_BYTES + 1) }
    }
} catch (_: Exception) {
    null
}

private fun queryDisplayName(resolver: ContentResolver, uri: Uri): String? =
    resolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { cursor ->
        if (cursor.moveToFirst()) {
            val index = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
            if (index >= 0) cursor.getString(index) else null
        } else {
            null
        }
    }

private fun readUpTo(stream: InputStream, limit: Int): ByteArray {
    val out = ByteArrayOutputStream()
    val buffer = ByteArray(16 * 1024)
    var total = 0
    while (total < limit) {
        val read = stream.read(buffer)
        if (read < 0) break
        val keep = minOf(read, limit - total)
        if (keep > 0) {
            out.write(buffer, 0, keep)
            total += keep
        }
    }
    return out.toByteArray()
}
