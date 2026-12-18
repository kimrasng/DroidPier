import org.jetbrains.intellij.platform.gradle.TestFrameworkType
import org.jetbrains.kotlin.gradle.dsl.JvmTarget
import org.jetbrains.kotlin.gradle.dsl.KotlinVersion

plugins {
    id("org.jetbrains.kotlin.jvm") version "2.3.10"
    id("org.jetbrains.intellij.platform") version "2.20.1"
}

group = "com.droidpier"
version = providers.gradleProperty("pluginVersion").get()

val studioPath: String = providers.environmentVariable("ANDROID_STUDIO_PATH")
    .orElse(providers.gradleProperty("studioPath"))
    .get()

repositories {
    mavenCentral()
    intellijPlatform {
        defaultRepositories()
    }
}

dependencies {
    intellijPlatform {
        // Builds against the locally installed Android Studio so no IDE download is needed.
        local(studioPath)
        bundledPlugin("org.jetbrains.android")
        testFramework(TestFrameworkType.Platform)
    }
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.opentest4j:opentest4j:1.3.0")
}

kotlin {
    jvmToolchain(21)
    compilerOptions {
        jvmTarget.set(JvmTarget.JVM_21)
        // Studio 2026.1 bundles the Kotlin 2.3 standard library.
        apiVersion.set(KotlinVersion.KOTLIN_2_3)
        languageVersion.set(KotlinVersion.KOTLIN_2_3)
    }
}

intellijPlatform {
    buildSearchableOptions = false
    pluginConfiguration {
        id = "com.droidpier.studio"
        name = "DroidPier"
        version = project.version.toString()
        ideaVersion {
            sinceBuild = providers.gradleProperty("pluginSinceBuild")
            untilBuild = providers.gradleProperty("pluginUntilBuild")
        }
    }
}

tasks {
    runIde {
        // ./gradlew runIde -PfakeCli=dev/fake-remote-android lets the sandbox IDE use a fake CLI.
        providers.gradleProperty("fakeCli").orNull?.let {
            environment("DROIDPIER_CLI", file(it).absolutePath)
        }
        providers.gradleProperty("openProject").orNull?.let { args(it) }
        jvmArgumentProviders += CommandLineArgumentProvider {
            listOf(
                "-Ddisable.android.first.run=true",
                "-Didea.trust.all.projects=true",
                "-Djb.consents.confirmation.enabled=false",
                "-Djb.privacy.policy.text=<!--999.999-->",
                "-Didea.initially.ask.config=never",
            )
        }
    }
    test {
        useJUnit()
    }
}
