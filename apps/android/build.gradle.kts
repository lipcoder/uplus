plugins {
    // AGP 9 起 Kotlin 支持内置，不再需要 org.jetbrains.kotlin.android；
    // compose / serialization 两个 Kotlin 插件仍然要声明，Gradle 会据此对齐 KGP 版本。
    alias(libs.plugins.android.application) apply false
    alias(libs.plugins.kotlin.compose) apply false
    alias(libs.plugins.kotlin.serialization) apply false
}
