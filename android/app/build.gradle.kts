// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    alias(libs.plugins.android.application)
}

// Version from client/package.json.
val clientPackage = layout.projectDirectory.file("../../client/package.json")
val appVersion: String = Regex("\"version\"\\s*:\\s*\"([^\"]+)\"")
    .find(providers.fileContents(clientPackage).asText.get())
    ?.groupValues?.get(1)
    ?: error("no version in client/package.json")

// versionCode = (major * 1_000_000 + minor * 1_000 + patch) * 100 + N for -rc.N (1–98), + 99 for the release.
val appVersionCode: Int = Regex("^(\\d+)\\.(\\d+)\\.(\\d+)(?:-rc\\.(\\d+))?$").find(appVersion)
    ?.destructured
    ?.let { (major, minor, patch, rc) ->
        val step = if (rc.isEmpty()) 99 else rc.toInt().also { require(it in 1..98) { "rc.$it: 1–98 only" } }
        (major.toInt() * 1_000_000 + minor.toInt() * 1_000 + patch.toInt()) * 100 + step
    }
    ?: error("client/package.json: version $appVersion is not major.minor.patch or major.minor.patch-rc.N")

// APKs: de.iguild.palaver-<version>-release.apk / -debug.apk.
base {
    archivesName.set("de.iguild.palaver-$appVersion")
}

// Renderer and bridge script from `make web-android`.
val webAssets = layout.projectDirectory.dir("../../client/dist/android")

// Release signing from ~/.gradle/gradle.properties (make release-android checks them first).
val releaseStoreFile = providers.gradleProperty("palaverStoreFile")
val releaseStorePassword = providers.gradleProperty("palaverStorePassword")
val releaseKeyAlias = providers.gradleProperty("palaverKeyAlias")
val releaseKeyPassword = providers.gradleProperty("palaverKeyPassword").orElse(releaseStorePassword)

android {
    namespace = "de.iguild.palaver"
    compileSdk = libs.versions.compileSdk.get().toInt()
    compileSdkMinor = libs.versions.compileSdkMinor.get().toInt()

    defaultConfig {
        applicationId = "de.iguild.palaver"
        minSdk = libs.versions.minSdk.get().toInt()
        targetSdk = libs.versions.targetSdk.get().toInt()
        versionCode = appVersionCode
        versionName = appVersion
    }

    signingConfigs {
        if (releaseStoreFile.isPresent && releaseStorePassword.isPresent && releaseKeyAlias.isPresent) {
            create("release") {
                storeFile = file(releaseStoreFile.get())
                storePassword = releaseStorePassword.get()
                keyAlias = releaseKeyAlias.get()
                keyPassword = releaseKeyPassword.get()
            }
        }
    }

    buildTypes {
        debug {
            applicationIdSuffix = ".debug"
        }
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = signingConfigs.findByName("release")
        }
    }

    buildFeatures {
        buildConfig = true
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_21
        targetCompatibility = JavaVersion.VERSION_21
    }

    lint {
        lintConfig = file("lint.xml")
        abortOnError = true
        warningsAsErrors = true
        checkReleaseBuilds = true
    }
}

androidComponents {
    onVariants { variant ->
        variant.sources.assets?.addStaticSourceDirectory(webAssets.asFile.path)
    }
}

kotlin {
    compilerOptions {
        jvmTarget.set(JvmTarget.JVM_21)
        allWarningsAsErrors.set(true)
    }
}

// gradle.lockfile: the resolved tree make audit-deps scans; refresh with make lock-android.
dependencyLocking {
    lockAllConfigurations()
}

dependencies {
    implementation(libs.androidx.activity)
    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.webkit)
    // scrypt (MasterKey).
    implementation(libs.bouncycastle.prov)
    // QR codes for signing in another device, scanned by Google Play services (no camera permission).
    implementation(libs.play.services.code.scanner)
    implementation(libs.androidx.fragment)
    // Turning camera photos upright on Android 8 (Photos.kt).
    implementation(libs.androidx.exifinterface)

    testImplementation(libs.junit)

    // AGP's lint tool pulls these in with known vulnerabilities (make audit-deps).
    constraints {
        add("androidLintTool", libs.lintTool.guava)
        add("androidLintTool", libs.lintTool.commonsLang)
        add("androidLintTool", libs.lintTool.httpClient)
        add("androidLintTool", libs.lintTool.bcpkix)
        add("androidLintTool", libs.bouncycastle.prov)
        add("androidLintTool", libs.lintTool.bcutil)
    }
}
