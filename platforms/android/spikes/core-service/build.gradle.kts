// The spike app: no dependencies beyond the Android SDK. Native libraries come prebuilt from scripts/build-native.sh (build/native/jniLibs).
plugins { id("com.android.application") version "8.13.2" }

android {
    namespace = "app.msime.spike.coreservice"
    compileSdk = 36
    defaultConfig {
        applicationId = "app.msime.spike.coreservice"
        minSdk = 28
        targetSdk = 36
        versionCode = 1
        versionName = "0.0.1"
        ndk { abiFilters += "arm64-v8a" }
    }
    sourceSets["main"].jniLibs.srcDir(layout.buildDirectory.dir("native/jniLibs"))
    // Extracted libraries: engine-go's Open needs libmsime_core.so to be a real file (load_cgo.go), so nativeLibraryDir must hold it.
    packaging { jniLibs { useLegacyPackaging = true } }
    buildTypes { getByName("debug") { isMinifyEnabled = false } }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}
