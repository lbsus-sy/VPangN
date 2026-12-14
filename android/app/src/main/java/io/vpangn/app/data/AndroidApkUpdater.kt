package io.vpangn.app.data

import android.content.Context
import android.content.Intent
import androidx.core.content.FileProvider
import io.vpangn.app.data.models.UpdateInfo
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File
import java.io.FileOutputStream
import java.net.HttpURLConnection
import java.net.URL
import java.security.MessageDigest

/**
 * Zero-waste dynamic Android APK updater:
 *  - Always wipes cacheDir/updates/ BEFORE downloading and on EVERY app startup (so after installing an update,
 *    the ~54 MB APK is automatically deleted on next launch -> 0 bytes wasted storage!).
 *  - Streams directly to a .part file with on-the-fly SHA-256 verification and deletes immediately on error/mismatch.
 */
object AndroidApkUpdater {

    private fun updatesDir(context: Context): File = File(context.cacheDir, "updates")

    fun cleanupUpdateCache(context: Context): Pair<Int, Long> {
        val dir = updatesDir(context)
        if (!dir.exists()) return 0 to 0L
        var removed = 0
        var freed = 0L
        dir.listFiles()?.forEach { file ->
            runCatching {
                val len = if (file.isFile) file.length() else 0L
                if (file.deleteRecursively()) {
                    removed++
                    freed += len
                }
            }
        }
        runCatching { dir.delete() }
        return removed to freed
    }

    suspend fun downloadAndVerifyApk(
        context: Context,
        info: UpdateInfo,
        onProgress: (downloaded: Long, total: Long) -> Unit
    ): File = withContext(Dispatchers.IO) {
        val assetUrl = info.assetUrl.trim()
        require(assetUrl.isNotBlank()) { "此版本未包含 Android APK 安裝檔。" }

        cleanupUpdateCache(context)
        val dir = updatesDir(context).apply { mkdirs() }
        val finalApk = File(dir, "vpangn-v${info.latestVersion}-android.apk")
        val partFile = File(dir, "vpangn-update.apk.part")
        if (partFile.exists()) partFile.delete()

        var conn: HttpURLConnection? = null
        try {
            var currentUrl = assetUrl
            var redirects = 0
            while (redirects < 6) {
                conn = (URL(currentUrl).openConnection() as HttpURLConnection).apply {
                    instanceFollowRedirects = false
                    connectTimeout = 15_000
                    readTimeout = 60_000
                    setRequestProperty("User-Agent", "VPangN-Android-Updater/1.4.0")
                }
                val code = conn.responseCode
                if (code in 300..399) {
                    val loc = conn.getHeaderField("Location")
                        ?: throw IllegalStateException("Redirect missing Location header")
                    conn.disconnect()
                    currentUrl = URL(URL(currentUrl), loc).toString()
                    redirects++
                    continue
                }
                if (code != HttpURLConnection.HTTP_OK) {
                    throw IllegalStateException("下載失敗 (HTTP $code)")
                }
                break
            }

            val activeConn = conn ?: throw IllegalStateException("無法建立下載連線")
            val total = activeConn.contentLengthLong
            val digest = MessageDigest.getInstance("SHA-256")
            var downloaded = 0L

            activeConn.inputStream.use { input ->
                FileOutputStream(partFile).use { output ->
                    val buffer = ByteArray(32 * 1024)
                    while (true) {
                        val read = input.read(buffer)
                        if (read <= 0) break
                        output.write(buffer, 0, read)
                        digest.update(buffer, 0, read)
                        downloaded += read
                        onProgress(downloaded, total)
                    }
                    output.flush()
                }
            }

            val expected = info.assetSha256.trim().lowercase().removePrefix("sha256:")
            if (expected.isNotBlank()) {
                val actual = digest.digest().joinToString("") { "%02x".format(it) }
                if (!actual.equals(expected, ignoreCase = true)) {
                    partFile.delete()
                    throw IllegalStateException("APK SHA-256 校驗失敗，已自動刪除損毀檔案。")
                }
            }

            if (finalApk.exists()) finalApk.delete()
            if (!partFile.renameTo(finalApk)) {
                partFile.delete()
                throw IllegalStateException("無法準備 APK 安裝檔案。")
            }
            finalApk
        } catch (ex: Exception) {
            partFile.delete()
            throw ex
        } finally {
            conn?.disconnect()
        }
    }

    fun launchPackageInstaller(context: Context, apkFile: File) {
        val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", apkFile)
        val intent = Intent(Intent.ACTION_VIEW).apply {
            setDataAndType(uri, "application/vnd.android.package-archive")
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        context.startActivity(intent)
    }
}
