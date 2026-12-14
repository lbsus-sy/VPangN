package io.vpangn.app.ui.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import io.vpangn.app.data.Formatters
import io.vpangn.app.data.models.TrafficStats
import io.vpangn.app.ui.theme.VPangNSemanticColors
import io.vpangn.app.viewmodel.TrafficSample
import kotlin.math.max

/**
 * Native Compose Canvas smooth cubic Bezier real-time upload/download throughput curve.
 */
@Composable
fun SmoothTrafficGraph(
    samples: List<TrafficSample>,
    traffic: TrafficStats,
    modifier: Modifier = Modifier
) {
    val gridColor = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)

    Card(
        modifier = modifier.fillMaxWidth(),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f))
    ) {
        Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text(
                    text = "即時上下行速率",
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold
                )
                Text(
                    text = "${traffic.activeConnections} 活躍連線",
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(20.dp)
            ) {
                Column {
                    Text("↓ 下行速率", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text(
                        Formatters.formatSpeed(traffic.downloadBytesPerSec),
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.Bold,
                        color = VPangNSemanticColors.EmeraldGreen
                    )
                    Text(
                        "總計 ${Formatters.formatBytes(traffic.downloadBytesTotal)}",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
                Column {
                    Text("↑ 上行速率", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text(
                        Formatters.formatSpeed(traffic.uploadBytesPerSec),
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.Bold,
                        color = VPangNSemanticColors.ElectricBlue
                    )
                    Text(
                        "總計 ${Formatters.formatBytes(traffic.uploadBytesTotal)}",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
            }

            Canvas(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(92.dp)
            ) {
                val w = size.width
                val h = size.height
                if (w <= 0f || h <= 0f || samples.size < 2) return@Canvas

                // Subtle horizontal guide lines
                for (i in 1..3) {
                    val y = h * i / 4f
                    drawLine(gridColor, Offset(0f, y), Offset(w, y), strokeWidth = 1f)
                }

                val peak = max(
                    1024.0 * 16.0,
                    samples.maxOf { max(it.downloadBps, it.uploadBps) } * 1.2
                )

                fun buildCurves(selector: (TrafficSample) -> Double): Pair<Path, Path> {
                    val stroke = Path()
                    val fill = Path()
                    val step = w / (samples.size - 1).toFloat()
                    var prevX = 0f
                    var prevY = h - ((selector(samples[0]) / peak).toFloat() * (h - 8f)) - 4f
                    stroke.moveTo(prevX, prevY)
                    fill.moveTo(0f, h)
                    fill.lineTo(prevX, prevY)

                    for (i in 1 until samples.size) {
                        val x = i * step
                        val y = h - ((selector(samples[i]) / peak).toFloat().coerceIn(0f, 1f) * (h - 8f)) - 4f
                        val midX = (prevX + x) / 2f
                        stroke.cubicTo(midX, prevY, midX, y, x, y)
                        fill.cubicTo(midX, prevY, midX, y, x, y)
                        prevX = x
                        prevY = y
                    }
                    fill.lineTo(w, h)
                    fill.close()
                    return stroke to fill
                }

                val (downStroke, downFill) = buildCurves { it.downloadBps }
                drawPath(
                    path = downFill,
                    brush = Brush.verticalGradient(
                        listOf(
                            VPangNSemanticColors.EmeraldGreen.copy(alpha = 0.28f),
                            VPangNSemanticColors.EmeraldGreen.copy(alpha = 0.02f)
                        )
                    )
                )
                drawPath(
                    path = downStroke,
                    color = VPangNSemanticColors.EmeraldGreen,
                    style = Stroke(width = 3.5f, cap = StrokeCap.Round)
                )

                val (upStroke, _) = buildCurves { it.uploadBps }
                drawPath(
                    path = upStroke,
                    color = VPangNSemanticColors.ElectricBlue,
                    style = Stroke(width = 2.6f, cap = StrokeCap.Round)
                )
            }
        }
    }
}
