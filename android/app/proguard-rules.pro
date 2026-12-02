-keep class dev.netsight.mr.model.** { *; }
-keep class com.pico.spatial.** { *; }
-dontwarn com.pico.spatial.**
-keepattributes *Annotation*, InnerClasses
-dontnote kotlinx.serialization.AnnotationsKt
-keepclassmembers class kotlinx.serialization.json.** {
    *** Companion;
}
-keepclasseswithmembers class kotlinx.serialization.json.** {
    kotlinx.serialization.KSerializer serializer(...);
}
-keep,includedescriptorclasses class dev.netsight.mr.**$$serializer { *; }
-keepclassmembers class dev.netsight.mr.** {
    *** Companion;
}
-keepclasseswithmembers class dev.netsight.mr.** {
    kotlinx.serialization.KSerializer serializer(...);
}
