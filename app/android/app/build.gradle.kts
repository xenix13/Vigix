plugins {
    id("com.android.application")
    // The Flutter Gradle Plugin must be applied after the Android and Kotlin Gradle plugins.
    id("dev.flutter.flutter-gradle-plugin")
}

android {
    namespace = "fr.vigix.vigix"
    compileSdk = 37 // requis par flutter_local_notifications et androidx.core récents
    ndkVersion = flutter.ndkVersion

    compileOptions {
        isCoreLibraryDesugaringEnabled = true // requis par flutter_local_notifications
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    defaultConfig {
        // TODO: Specify your own unique Application ID (https://developer.android.com/studio/build/application-id.html).
        applicationId = "fr.vigix.vigix"
        // You can update the following values to match your application needs.
        // For more information, see: https://flutter.dev/to/review-gradle-config.
        minSdk = flutter.minSdkVersion // stockage chiffré (Keystore) et scanner de QR code
        targetSdk = flutter.targetSdkVersion
        // Uses the version code from pubspec.yaml. When using split APKs, 1000 * ABI_VERSION
        // is added automatically by Flutter. (https://developer.android.com/studio/build/configure-apk-splits#configure-APK-versions)
        // You can force using the value of versionCode by specifying the `-P force-version-code-ignoring-abi=true`
        // flag during build.
        versionCode = flutter.versionCode
        versionName = flutter.versionName
    }

    // Clé de signature fixe : Android n'accepte une mise à jour que si elle est signée
    // par la même clé que l'appli installée. La CI la reçoit par des secrets GitHub
    // (voir docs/android-signature.md) ; sans eux (développement), clé de débogage.
    val keystore = System.getenv("VIGIX_ANDROID_KEYSTORE")?.takeIf { it.isNotBlank() }?.let { file(it) }
    signingConfigs {
        if (keystore != null && keystore.exists()) {
            create("release") {
                storeFile = keystore
                // Un secret GitHub absent arrive comme un texte vide : on le traite comme absent.
                fun env(name: String) = System.getenv(name)?.trim()?.takeIf { it.isNotEmpty() }
                storePassword = env("VIGIX_ANDROID_STORE_PASSWORD")
                keyAlias = env("VIGIX_ANDROID_KEY_ALIAS") ?: "vigix"
                keyPassword = env("VIGIX_ANDROID_KEY_PASSWORD") ?: env("VIGIX_ANDROID_STORE_PASSWORD")
            }
        }
    }

    buildTypes {
        release {
            signingConfig = signingConfigs.findByName("release") ?: signingConfigs.getByName("debug")
        }
    }
}

kotlin {
    compilerOptions {
        jvmTarget = org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17
    }
}

flutter {
    source = "../.."
}

dependencies {
    coreLibraryDesugaring("com.android.tools:desugar_jdk_libs:2.1.4")
}
