// 只给 CI 用的 Gradle init 脚本：把 MSIME_MAVEN_CENTRAL_MIRROR 指定的 Maven Central 镜像插到 mavenCentral() 前面（google() 仍排第一），镜像上没有的版本（404）照常退回 Maven Central。
// GitHub 托管 runner 会被 Maven Central 按出口 IP 限流四十分钟以上（#12154），镜像换一台主机下载。只写进 settings.gradle.kts 会连累本地：开发者的网络未必连得上镜像，而 Gradle 连接超时不会改试下一个仓库。
// 由 resolve-gradle-classpath.sh 装进 Gradle 用户目录的 init.d；镜像本身出错时它把这个文件拿掉，下一轮和之后的构建步骤只走 Maven Central。没设环境变量时什么都不做。
val mirror = System.getenv("MSIME_MAVEN_CENTRAL_MIRROR")?.trim().orEmpty()
if (mirror.isNotEmpty()) {
    settingsEvaluated {
        for (repositories in listOf(pluginManagement.repositories, dependencyResolutionManagement.repositories)) {
            val central = repositories.withType(MavenArtifactRepository::class.java)
                .firstOrNull { it.url.host == "repo.maven.apache.org" } ?: continue
            // 仓库按加入顺序查找；先摘下 Maven Central，加上镜像，再把 Maven Central 放回最后。
            repositories.remove(central)
            repositories.maven {
                name = "MavenCentralMirror"
                url = uri(mirror)
            }
            repositories.add(central)
        }
    }
}
