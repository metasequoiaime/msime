// WP0-F spike: a standalone Gradle project, not included from platforms/android/gradle-app/settings.gradle.kts. Build it with scripts/build-apk.sh, which runs the product's Gradle wrapper with -p pointing here.
pluginManagement {
    repositories { google(); mavenCentral() }
}
dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories { google(); mavenCentral() }
}
rootProject.name = "msime-core-service-spike"
