// UPLUS 的 Android 客户端：纯 Kotlin，通过 HTTP 调用 Go 服务端暴露的单用户 API（/api/v1）。
pluginManagement {
    repositories {
        google()
        mavenCentral()
        gradlePluginPortal()
    }
}

dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories {
        google()
        mavenCentral()
    }
}

rootProject.name = "uplus-phone"
include(":app")
