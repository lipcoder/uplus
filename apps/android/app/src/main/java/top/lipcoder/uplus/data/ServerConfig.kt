package top.lipcoder.uplus.data

import top.lipcoder.uplus.BuildConfig

/**
 * 服务端地址写死在构建配置里（见 app/build.gradle.kts 的 BASE_URL）。
 * 客户端访问的是 UPLUS API（/api/v1）——登录后只返回自己的 U+ 账号，也没有网页界面。
 */
object ServerConfig {

    /** 例如 https://uplus.lipcoder.top，末尾不带斜杠。 */
    val baseUrl: String = BuildConfig.BASE_URL.trimEnd('/')

    /**
     * 可选：如果服务端放在 Cloudflare Access 后面，把 Service Token 填进来，
     * 客户端会自动带上 CF-Access-Client-Id / CF-Access-Client-Secret 头。
     * 普通的 Cloudflare 代理（没有 Access）保持为空即可。
     */
    const val CF_ACCESS_CLIENT_ID: String = ""
    const val CF_ACCESS_CLIENT_SECRET: String = ""
}
