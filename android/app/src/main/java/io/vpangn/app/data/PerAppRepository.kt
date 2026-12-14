package io.vpangn.app.data

import android.content.Context
import android.content.pm.ApplicationInfo
import android.content.pm.PackageManager
import kotlinx.serialization.Serializable

enum class PerAppMode {
    ALL_APPS,
    BYPASS_SELECTED, // Blacklist: selected apps bypass VPN (direct)
    PROXY_SELECTED   // Whitelist: only selected apps go through VPN
}

@Serializable
data class PerAppPolicy(
    val mode: PerAppMode = PerAppMode.ALL_APPS,
    val selectedPackages: Set<String> = emptySet(),
    val showSystemApps: Boolean = false
) {
    /**
     * Resolves exact packages to apply to Android VpnService.Builder, guaranteeing
     * selfPackageName is NEVER routed back through the VPN tunnel (zero routing loop).
     */
    fun resolveVpnBuilderPackages(selfPackageName: String): Pair<Set<String>, Set<String>> {
        return when (mode) {
            PerAppMode.ALL_APPS -> emptySet<String>() to setOf(selfPackageName)
            PerAppMode.BYPASS_SELECTED -> emptySet<String>() to (selectedPackages + selfPackageName)
            PerAppMode.PROXY_SELECTED -> {
                val allowed = selectedPackages - selfPackageName
                if (allowed.isEmpty()) {
                    // Safe fallback: if whitelist is empty, route all except self so VPN stays functional
                    emptySet<String>() to setOf(selfPackageName)
                } else {
                    allowed to emptySet()
                }
            }
        }
    }
}

data class InstalledAppItem(
    val packageName: String,
    val label: String,
    val isSystemApp: Boolean
)

class PerAppRepository(private val context: Context) {
    private val prefs = context.getSharedPreferences("vpangn_per_app", Context.MODE_PRIVATE)

    fun loadPolicy(): PerAppPolicy {
        val modeName = prefs.getString("mode", PerAppMode.ALL_APPS.name) ?: PerAppMode.ALL_APPS.name
        val mode = runCatching { PerAppMode.valueOf(modeName) }.getOrDefault(PerAppMode.ALL_APPS)
        val pkgs = prefs.getStringSet("packages", emptySet())?.toSet() ?: emptySet()
        val showSys = prefs.getBoolean("show_system", false)
        return PerAppPolicy(mode = mode, selectedPackages = pkgs, showSystemApps = showSys)
    }

    fun savePolicy(policy: PerAppPolicy) {
        prefs.edit()
            .putString("mode", policy.mode.name)
            .putStringSet("packages", policy.selectedPackages)
            .putBoolean("show_system", policy.showSystemApps)
            .apply()
    }

    fun loadInstalledApps(includeSystem: Boolean): List<InstalledAppItem> {
        val pm = context.packageManager
        val selfPkg = context.packageName
        val apps = runCatching { pm.getInstalledApplications(PackageManager.GET_META_DATA) }
            .getOrDefault(emptyList())

        return apps
            .asSequence()
            .filter { it.packageName != selfPkg }
            .map { info ->
                val isSys = (info.flags and ApplicationInfo.FLAG_SYSTEM) != 0
                val label = runCatching { pm.getApplicationLabel(info).toString() }
                    .getOrDefault(info.packageName)
                InstalledAppItem(
                    packageName = info.packageName,
                    label = label,
                    isSystemApp = isSys
                )
            }
            .filter { includeSystem || !it.isSystemApp }
            .sortedWith(compareBy<InstalledAppItem> { it.isSystemApp }.thenBy { it.label.lowercase() })
            .toList()
    }
}
