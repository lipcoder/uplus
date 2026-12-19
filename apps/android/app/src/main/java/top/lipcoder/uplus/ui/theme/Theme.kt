package top.lipcoder.uplus.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

/** 薄荷绿主色 + 浅色背景的单一浅色主题（客户端独立设计，不再对应网页）。 */
private val UplusColorScheme = lightColorScheme(
    primary = Color(0xFF167A61),
    onPrimary = Color(0xFFFFFFFF),
    primaryContainer = Color(0xFFE8F5EE),
    onPrimaryContainer = Color(0xFF087457),
    secondary = Color(0xFF15856D),
    onSecondary = Color(0xFFFFFFFF),
    secondaryContainer = Color(0xFFEDF5F0),
    onSecondaryContainer = Color(0xFF167A61),
    background = Color(0xFFF4F6F5),
    onBackground = Color(0xFF172B29),
    surface = Color(0xFFFFFFFF),
    onSurface = Color(0xFF172B29),
    surfaceVariant = Color(0xFFF1F4F2),
    onSurfaceVariant = Color(0xFF60756D),
    outline = Color(0xFFDFE7E3),
    outlineVariant = Color(0xFFE6ECE8),
    error = Color(0xFFA33F29),
    onError = Color(0xFFFFFFFF),
    errorContainer = Color(0xFFFFF0EB),
    onErrorContainer = Color(0xFFA33F29),
)

/** App 只有浅色一套配色。 */
@Composable
fun UplusTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = UplusColorScheme,
        typography = Typography(),
        content = content,
    )
}
