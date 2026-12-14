package io.vpangn.app.data

import io.vpangn.app.data.models.RouteRuleConfig
import io.vpangn.app.data.models.VPangNConfig
import io.vpangn.app.data.models.VPangNConstants
import io.vpangn.app.data.models.ValidationErrorItem
import io.vpangn.app.data.models.ValidationResult
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

enum class ConfigOrigin {
    SERVER_LOAD,
    NODE_FORM,
    ROUTING_CANVAS,
    CODE_EDITOR,
    QUICK_ACTION
}

data class BidirectionalConfigState(
    val config: VPangNConfig = VPangNConfig(),
    val rawJson: String = VPangNConstants.JsonFormat.encodeToString(VPangNConfig.serializer(), VPangNConfig()),
    val isDirty: Boolean = false,
    val jsonSyntaxError: String? = null,
    val validation: ValidationResult = ValidationResult(valid = true),
    val lastOrigin: ConfigOrigin = ConfigOrigin.SERVER_LOAD
)

/**
 * Single source of truth synchronizing VPangN's three-layer visual editor on Android:
 * Layer 1 (Node Form Cards) <-> Layer 2 (Routing Rules Canvas) <-> Layer 3 (JSON Code Editor).
 */
class BidirectionalConfigStore {
    private val _state = MutableStateFlow(BidirectionalConfigState())
    val state: StateFlow<BidirectionalConfigState> = _state.asStateFlow()

    val currentConfig: VPangNConfig get() = _state.value.config
    val rawJson: String get() = _state.value.rawJson

    fun loadFromCore(config: VPangNConfig) {
        val normalized = normalizeRuleOrders(config)
        val json = VPangNConstants.JsonFormat.encodeToString(VPangNConfig.serializer(), normalized)
        _state.value = BidirectionalConfigState(
            config = normalized,
            rawJson = json,
            isDirty = false,
            jsonSyntaxError = null,
            validation = ValidationResult(valid = true),
            lastOrigin = ConfigOrigin.SERVER_LOAD
        )
    }

    fun commitVisualChange(origin: ConfigOrigin, transform: (VPangNConfig) -> VPangNConfig) {
        val updated = normalizeRuleOrders(transform(_state.value.config))
        val json = VPangNConstants.JsonFormat.encodeToString(VPangNConfig.serializer(), updated)
        _state.value = _state.value.copy(
            config = updated,
            rawJson = json,
            isDirty = true,
            jsonSyntaxError = null,
            lastOrigin = origin
        )
    }

    fun moveRoutingRule(fromIndex: Int, toIndex: Int) {
        val rules = _state.value.config.routing.rules.toMutableList()
        if (fromIndex !in rules.indices || toIndex !in rules.indices || fromIndex == toIndex) return
        val item = rules.removeAt(fromIndex)
        rules.add(toIndex, item)
        commitVisualChange(ConfigOrigin.ROUTING_CANVAS) { cfg ->
            cfg.copy(routing = cfg.routing.copy(rules = rules))
        }
    }

    fun applyRawJson(raw: String): Boolean {
        return try {
            val parsed = VPangNConstants.JsonFormat.decodeFromString(VPangNConfig.serializer(), raw)
            _state.value = _state.value.copy(
                config = parsed,
                rawJson = raw,
                isDirty = true,
                jsonSyntaxError = null,
                lastOrigin = ConfigOrigin.CODE_EDITOR
            )
            true
        } catch (ex: Exception) {
            _state.value = _state.value.copy(
                rawJson = raw,
                isDirty = true,
                jsonSyntaxError = ex.message ?: "JSON 語法錯誤",
                validation = ValidationResult(
                    valid = false,
                    errors = listOf(
                        ValidationErrorItem(
                            path = "$",
                            code = "json_syntax",
                            message = ex.message ?: "JSON 解析失敗"
                        )
                    )
                ),
                lastOrigin = ConfigOrigin.CODE_EDITOR
            )
            false
        }
    }

    fun updateValidation(result: ValidationResult) {
        _state.value = _state.value.copy(validation = result)
    }

    fun markSaved(savedConfig: VPangNConfig? = null) {
        val cfg = savedConfig ?: _state.value.config
        val json = VPangNConstants.JsonFormat.encodeToString(VPangNConfig.serializer(), cfg)
        _state.value = _state.value.copy(
            config = cfg,
            rawJson = json,
            isDirty = false,
            jsonSyntaxError = null
        )
    }

    private fun normalizeRuleOrders(cfg: VPangNConfig): VPangNConfig {
        val reordered: List<RouteRuleConfig> = cfg.routing.rules.mapIndexed { idx, r ->
            r.copy(order = (idx + 1) * 10)
        }
        return cfg.copy(routing = cfg.routing.copy(rules = reordered))
    }
}
