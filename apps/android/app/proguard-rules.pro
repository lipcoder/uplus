# 保留 kotlinx.serialization 生成的序列化器（当前 release 未开启混淆，留作备用）。
-keepattributes *Annotation*, InnerClasses
-dontnote kotlinx.serialization.**
-keepclassmembers class top.lipcoder.uplus.** {
    *** Companion;
}
