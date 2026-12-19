package top.lipcoder.uplus

import android.graphics.Color
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import top.lipcoder.uplus.ui.UplusApp
import top.lipcoder.uplus.ui.theme.UplusTheme

class MainActivity : ComponentActivity() {

    override fun onCreate(savedInstanceState: Bundle?) {
        // 界面固定浅色，因此状态栏 / 导航栏强制使用深色图标，避免系统深色模式下看不见。
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.light(Color.TRANSPARENT, Color.TRANSPARENT),
            navigationBarStyle = SystemBarStyle.light(Color.TRANSPARENT, Color.TRANSPARENT),
        )
        super.onCreate(savedInstanceState)
        setContent {
            UplusTheme {
                UplusApp()
            }
        }
    }
}
