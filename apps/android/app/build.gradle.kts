import org.jetbrains.kotlin.gradle.dsl.JvmTarget
import java.util.Properties

plugins {
    // Kotlin 编译由 AGP 9 内置支持，这里只额外启用 Compose 与序列化编译器插件。
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
}

// 服务端地址直接写死在这里；客户端访问的是单用户 UPLUS API（/api/v1）。
// 需要临时连别的地址（例如本机调试）时用 -Puplus.baseUrl=... 覆盖，源码不用改。
val serverBaseUrl: String =
    providers.gradleProperty("uplus.baseUrl").getOrElse("https://uplus.lipcoder.top")

// release 签名：优先用 apps/android/keystore.properties（已被 gitignore，不要提交）。
// 没有这个文件时退回 debug 签名，保证 assembleRelease 始终能产出可安装的包。
val releaseKeystoreProps = Properties().apply {
    val file = rootProject.file("keystore.properties")
    if (file.isFile) file.inputStream().use { load(it) }
}
val releaseStoreFile: String = releaseKeystoreProps.getProperty("storeFile")?.takeIf { it.isNotBlank() } ?: ""
val hasReleaseKey: Boolean = releaseStoreFile.isNotEmpty()

android {
    namespace = "top.lipcoder.uplus"
    compileSdk = 37

    defaultConfig {
        applicationId = "top.lipcoder.uplus"
        minSdk = 26
        targetSdk = 37
        versionCode = 1
        versionName = "1.0.0"
        buildConfigField("String", "BASE_URL", "\"$serverBaseUrl\"")
    }

    signingConfigs {
        if (hasReleaseKey) {
            create("release") {
                storeFile = rootProject.file(releaseStoreFile)
                storePassword = releaseKeystoreProps.getProperty("storePassword")
                keyAlias = releaseKeystoreProps.getProperty("keyAlias")
                keyPassword = releaseKeystoreProps.getProperty("keyPassword")
            }
        }
    }

    buildTypes {
        release {
            // 开 R8 + 资源压缩：实测 release 从 8.5 MB 降到约 1.4 MB。
            // kotlinx.serialization / OkHttp / Compose 的 keep 规则由各自 AAR 自带，
            // 额外的自定义规则写在 proguard-rules.pro。
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = if (hasReleaseKey) {
                signingConfigs.getByName("release")
            } else {
                signingConfigs.getByName("debug")
            }
        }
    }

    dependenciesInfo {
        // 不往包里写入依赖清单（省几十 KB，对运行没有影响）。
        includeInApk = false
        includeInBundle = false
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    packaging {
        resources {
            excludes += "/META-INF/{AL2.0,LGPL2.1}"
        }
    }
}

kotlin {
    compilerOptions {
        jvmTarget.set(JvmTarget.JVM_17)
    }
}

dependencies {
    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.lifecycle.runtime.ktx)
    implementation(libs.androidx.lifecycle.runtime.compose)
    implementation(libs.androidx.lifecycle.viewmodel.compose)

    implementation(platform(libs.androidx.compose.bom))
    implementation(libs.androidx.compose.ui)
    implementation(libs.androidx.compose.ui.graphics)
    implementation(libs.androidx.compose.ui.tooling.preview)
    implementation(libs.androidx.compose.material3)
    debugImplementation(libs.androidx.compose.ui.tooling)

    // REST 客户端与 JSON：PATCH 需要 OkHttp；解析用 kotlinx.serialization。
    implementation(libs.okhttp)
    implementation(libs.kotlinx.serialization.json)
}
