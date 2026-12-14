package io.vpangn.app.ui.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.PowerSettingsNew
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import io.vpangn.app.data.models.VPangNConstants
import io.vpangn.app.ui.theme.VPangNSemanticColors

/**
 * One-click instant connect orb with breathing semantic aura:
 * Disconnected (Quiet Slate) -> WARP (Warm Amber Gold) -> Custom Node (Electric Blue / Emerald).
 */
@Composable
fun HeroConnectOrb(
    semanticState: String,
    isBusy: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val primaryColor by animateColorAsState(
        targetValue = VPangNSemanticColors.accentForSemanticState(semanticState),
        animationSpec = tween(450),
        label = "orbPrimary"
    )
    val secondaryColor by animateColorAsState(
        targetValue = VPangNSemanticColors.secondaryAccentForSemanticState(semanticState),
        animationSpec = tween(450),
        label = "orbSecondary"
    )

    val isConnected = semanticState != VPangNConstants.SEMANTIC_DISCONNECTED
    val infinite = rememberInfiniteTransition(label = "orbBreath")
    val pulseScale by infinite.animateFloat(
        initialValue = 1.0f,
        targetValue = if (isConnected) 1.12f else 1.03f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = if (isConnected) 1800 else 2800, easing = FastOutSlowInEasing),
            repeatMode = RepeatMode.Reverse
        ),
        label = "orbScale"
    )

    Box(
        contentAlignment = Alignment.Center,
        modifier = modifier.size(188.dp)
    ) {
        // Outer breathing aura
        Box(
            modifier = Modifier
                .size(176.dp)
                .scale(pulseScale)
                .clip(CircleShape)
                .background(primaryColor.copy(alpha = if (isConnected) 0.22f else 0.12f))
        )

        // Middle halo
        Box(
            modifier = Modifier
                .size(152.dp)
                .clip(CircleShape)
                .background(primaryColor.copy(alpha = if (isConnected) 0.34f else 0.18f))
        )

        // Core interactive button
        Box(
            contentAlignment = Alignment.Center,
            modifier = Modifier
                .size(128.dp)
                .shadow(elevation = if (isConnected) 16.dp else 6.dp, shape = CircleShape)
                .clip(CircleShape)
                .background(
                    Brush.linearGradient(
                        colors = listOf(primaryColor, secondaryColor)
                    )
                )
                .clickable(enabled = !isBusy, onClick = onClick)
        ) {
            if (isBusy) {
                CircularProgressIndicator(
                    color = Color.White,
                    strokeWidth = 3.5.dp,
                    modifier = Modifier.size(44.dp)
                )
            } else {
                Icon(
                    imageVector = Icons.Rounded.PowerSettingsNew,
                    contentDescription = "一鍵連線",
                    tint = Color.White,
                    modifier = Modifier.size(52.dp)
                )
            }
        }
    }
}
