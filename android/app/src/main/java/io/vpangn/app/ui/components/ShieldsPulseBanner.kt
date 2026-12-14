package io.vpangn.app.ui.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Shield
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.vpangn.app.data.Formatters
import io.vpangn.app.data.models.ShieldsStatsSnapshot
import io.vpangn.app.data.models.VPangNConstants
import io.vpangn.app.ui.theme.VPangNSemanticColors
import kotlinx.coroutines.delay

/**
 * Brave-style VPangN Shields card with 3-tier switch and subtle emerald micro-glow pulse on ad block.
 */
@Composable
fun ShieldsPulseBanner(
    level: String,
    stats: ShieldsStatsSnapshot,
    pulseTick: Long,
    lastBlockedDomain: String,
    onSelectTier: (String) -> Unit,
    modifier: Modifier = Modifier
) {
    var glowing by remember { mutableStateOf(false) }
    LaunchedEffect(pulseTick) {
        if (pulseTick > 0L) {
            glowing = true
            delay(650)
            glowing = false
        }
    }

    val borderColor by animateColorAsState(
        targetValue = if (glowing) VPangNSemanticColors.EmeraldGreen
        else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f),
        animationSpec = tween(350),
        label = "shieldsPulseBorder"
    )

    Card(
        modifier = modifier.fillMaxWidth(),
        border = BorderStroke(if (glowing) 2.dp else 1.dp, borderColor),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f))
    ) {
        Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Row(
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Icon(
                        imageVector = Icons.Rounded.Shield,
                        contentDescription = null,
                        tint = if (level == VPangNConstants.SHIELDS_OFF) VPangNSemanticColors.DisconnectedSlate
                        else VPangNSemanticColors.EmeraldGreen,
                        modifier = Modifier.size(26.dp)
                    )
                    Column {
                        Text(
                            "VPangN Shields 去廣告護盾",
                            style = MaterialTheme.typography.titleMedium,
                            fontWeight = FontWeight.SemiBold
                        )
                        Text(
                            "DNS + Route + QUIC/UDP443 同步阻斷",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                }
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text("今日已攔截廣告", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text(
                        stats.todayBlockedCount.toString(),
                        style = MaterialTheme.typography.headlineSmall,
                        fontWeight = FontWeight.Bold,
                        color = VPangNSemanticColors.EmeraldGreen
                    )
                }
                Column(modifier = Modifier.weight(1f)) {
                    Text("預估節省流量", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text(
                        Formatters.formatBytes(stats.todaySavedBytes),
                        style = MaterialTheme.typography.headlineSmall,
                        fontWeight = FontWeight.Bold,
                        color = VPangNSemanticColors.ElectricBlue
                    )
                }
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                listOf(
                    VPangNConstants.SHIELDS_OFF to "關閉",
                    VPangNConstants.SHIELDS_STANDARD to "標準護盾",
                    VPangNConstants.SHIELDS_AGGRESSIVE to "強力護盾"
                ).forEach { (tier, label) ->
                    FilterChip(
                        selected = level == tier,
                        onClick = { onSelectTier(tier) },
                        label = { Text(label) },
                        modifier = Modifier.weight(1f)
                    )
                }
            }

            Text(
                text = "最近攔截：$lastBlockedDomain",
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}
