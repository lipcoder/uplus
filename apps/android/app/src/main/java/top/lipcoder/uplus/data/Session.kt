package top.lipcoder.uplus.data

import android.content.Context
import android.content.SharedPreferences

/**
 * 进程内的会话 token。服务端每个账号登录后签发自己的 token，请求时放在
 * Authorization: Bearer 头里；UplusApi 从这个对象读取当前 token。
 */
object UplusSession {
    @Volatile
    var token: String? = null
}

/**
 * 把会话 token 存到应用私有的 SharedPreferences。
 * 退出登录只会清掉本机的 token，不会删除服务端保存的账号。
 */
class TokenStore(context: Context) {
    private val prefs: SharedPreferences =
        context.applicationContext.getSharedPreferences("uplus_session", Context.MODE_PRIVATE)

    fun load(): String? = prefs.getString(KEY_TOKEN, null)?.takeIf { it.isNotBlank() }

    fun save(token: String) {
        prefs.edit().putString(KEY_TOKEN, token).apply()
    }

    fun clear() {
        prefs.edit().remove(KEY_TOKEN).apply()
    }

    private companion object {
        const val KEY_TOKEN = "token"
    }
}
