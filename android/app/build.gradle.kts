plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.android)
    alias(libs.plugins.kotlin.serialization)
    alias(libs.plugins.compose.compiler)
}

android {
    namespace = "dev.netsight.mr"
    compileSdk = 35

    defaultConfig {
        applicationId = "dev.netsight.mr"
        minSdk = 32
        targetSdk = 35
        versionCode = 5
        versionName = "0.3.2"
        testApplicationId = "dev.netsight.mr.networkcheck"
        testInstrumentationRunner = "dev.netsight.mr.network.HeadsetNetworkSmokeRunner"

        ndk {
            abiFilters.add("arm64-v8a")
        }
        androidResources {
            noCompress += listOf(".bundle", ".glb", ".ktx", ".usdz")
        }
    }

    buildTypes {
        debug {
            isMinifyEnabled = false
        }
        release {
            isMinifyEnabled = false
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro",
            )
            // Vibe Lab signs release APKs with the platform key in the cloud, and the
            // default local/CI `./gradlew assembleRelease` must not attach any signing
            // config: AGP then emits app-release-unsigned.apk and the build needs no
            // keystore or secret. Local headset side-loading only:
            //   ./gradlew assembleRelease -Pvibelab.localDebugSigning=true
            // That signs the release variant with the Android debug keystore and emits
            // app-release.apk. The flag defaults OFF and is never set by CI or the Vibe
            // Lab cloud build. A real release keystore (keystore.properties or env vars,
            // never committed; see .gitignore) is wired by the maintainer under U5.
            if ((project.findProperty("vibelab.localDebugSigning") as? String)?.toBoolean() == true) {
                signingConfig = signingConfigs.getByName("debug")
            }
        }
    }

    packaging {
        jniLibs {
            useLegacyPackaging = false
        }
        resources {
            excludes += "/META-INF/{AL2.0,LGPL2.1}"
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_11
        targetCompatibility = JavaVersion.VERSION_11
    }

    kotlinOptions {
        jvmTarget = "11"
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    testOptions {
        unitTests.isReturnDefaultValues = true
    }

    lint {
        abortOnError = true
        warningsAsErrors = false
        checkReleaseBuilds = false
    }
}

dependencies {
    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.annotation)
    implementation(libs.androidx.appcompat)
    implementation(libs.androidx.security.crypto)
    implementation(libs.androidx.media3.exoplayer)
    implementation(libs.androidx.media3.exoplayer.rtsp)
    implementation(libs.androidx.media3.exoplayer.hls)
    implementation(libs.androidx.media3.ui)

    implementation(platform(libs.spatial.bom))
    implementation(libs.spatial.core)
    implementation(libs.spatial.foundation)
    implementation(libs.spatial.ui.platform)
    implementation(libs.spatial.ui.foundation)
    implementation(libs.spatial.ui.design)
    implementation(libs.spatial.ui.sense)
    implementation(libs.spatial.ui.tracking)

    implementation(libs.kotlinx.coroutines.core)
    implementation(libs.kotlinx.coroutines.android)
    implementation(libs.kotlinx.serialization.json)
    implementation(libs.okhttp)

    testImplementation(libs.junit)
    testImplementation(libs.kotlinx.coroutines.test)
}

// Required by PICO Spatial BOM 6.3.4 so upstream Compose UI artifacts do not collide with Spatial UI.
configurations.all {
    resolutionStrategy {
        exclude("androidx.compose.ui", "ui")
        exclude("androidx.compose.ui", "ui-graphics")
        exclude("androidx.compose.ui", "ui-text")
        exclude("androidx.compose.foundation", "foundation")
    }
}
