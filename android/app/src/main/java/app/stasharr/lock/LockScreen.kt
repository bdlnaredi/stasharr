package app.stasharr.lock

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsFocusedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.systemBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.Backspace
import androidx.compose.material.icons.rounded.Fingerprint
import androidx.compose.material.icons.rounded.Lock
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.fragment.app.FragmentActivity
import app.stasharr.ui.theme.Brand
import kotlinx.coroutines.delay

/** Shows the lock screen over the app while it is locked. */
@Composable
fun LockGate(onSignOut: () -> Unit, content: @Composable () -> Unit) {
    Box(Modifier.fillMaxSize()) {
        content()
        if (AppLock.enabled && AppLock.locked) {
            LockScreen(onSignOut)
        }
    }
}

@Composable
private fun LockScreen(onSignOut: () -> Unit) {
    val context = LocalContext.current
    val activity = context as? FragmentActivity
    var pin by remember { mutableStateOf("") }
    var shake by remember { mutableIntStateOf(0) }
    var wait by remember { mutableIntStateOf(AppLock.waitSeconds()) }
    var forgot by remember { mutableStateOf(false) }
    val canBio = AppLock.useBiometric && AppLock.biometricAvailable(context)

    // the system prompt comes up by itself
    LaunchedEffect(Unit) {
        if (canBio && activity != null) AppLock.promptBiometric(activity)
    }
    // count down after too many wrong PINs
    LaunchedEffect(shake) {
        wait = AppLock.waitSeconds()
        while (wait > 0) {
            delay(1000)
            wait = AppLock.waitSeconds()
        }
    }
    // Back leaves the app instead of going around the lock
    BackHandler { activity?.moveTaskToBack(true) }

    fun press(d: String) {
        if (wait > 0 || pin.length >= 8) return
        pin += d
    }

    fun submit() {
        if (pin.length < 4) return
        if (!AppLock.tryUnlock(context, pin)) {
            pin = ""
            shake++
        }
    }

    Column(
        Modifier
            .fillMaxSize()
            .background(Brand.Background)
            // nothing under the lock screen can be touched
            .clickable(interactionSource = remember { MutableInteractionSource() }, indication = null) {}
            .systemBarsPadding()
            .onKeyEvent { e ->
                if (e.type != KeyEventType.KeyUp) return@onKeyEvent false
                when (e.key) {
                    Key.Zero, Key.NumPad0 -> press("0")
                    Key.One, Key.NumPad1 -> press("1")
                    Key.Two, Key.NumPad2 -> press("2")
                    Key.Three, Key.NumPad3 -> press("3")
                    Key.Four, Key.NumPad4 -> press("4")
                    Key.Five, Key.NumPad5 -> press("5")
                    Key.Six, Key.NumPad6 -> press("6")
                    Key.Seven, Key.NumPad7 -> press("7")
                    Key.Eight, Key.NumPad8 -> press("8")
                    Key.Nine, Key.NumPad9 -> press("9")
                    Key.Backspace, Key.Delete -> pin = pin.dropLast(1)
                    Key.NumPadEnter -> submit()
                    else -> return@onKeyEvent false
                }
                true
            },
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Icon(Icons.Rounded.Lock, null, tint = Brand.Pink, modifier = Modifier.size(40.dp))
        Spacer(Modifier.height(12.dp))
        Text("Stasharr is locked", style = MaterialTheme.typography.titleLarge, color = Brand.Text)
        Spacer(Modifier.height(6.dp))
        Text(
            when {
                wait > 0 -> "Too many wrong PINs. Try again in $wait s."
                AppLock.wrongTries > 0 -> "Wrong PIN. Try again."
                else -> "Enter your PIN"
            },
            color = if (AppLock.wrongTries > 0 || wait > 0) Brand.Pink else Brand.TextMuted,
            style = MaterialTheme.typography.bodyMedium,
        )
        Spacer(Modifier.height(18.dp))
        PinDots(pin.length)
        Spacer(Modifier.height(22.dp))
        PinPad(
            onDigit = { press(it) },
            onBack = { pin = pin.dropLast(1) },
            onOk = { submit() },
            okEnabled = pin.length >= 4 && wait == 0,
        )
        Spacer(Modifier.height(18.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            if (canBio && activity != null) {
                TextButton(onClick = { AppLock.promptBiometric(activity) }) {
                    Icon(Icons.Rounded.Fingerprint, null)
                    Spacer(Modifier.width(6.dp))
                    Text("Use fingerprint")
                }
            }
            TextButton(onClick = { forgot = true }) { Text("Forgot PIN?") }
        }
    }

    if (forgot) {
        AlertDialog(
            onDismissRequest = { forgot = false },
            title = { Text("Forgot your PIN?") },
            text = {
                Text("Stasharr will turn the lock off and sign you out. Sign in again with your Stasharr password, then set a new PIN under You.")
            },
            confirmButton = {
                TextButton(onClick = {
                    forgot = false
                    AppLock.forgotPin(context, onSignOut)
                }) { Text("Sign out") }
            },
            dismissButton = { TextButton(onClick = { forgot = false }) { Text("Cancel") } },
        )
    }
}

@Composable
fun PinDots(count: Int, size: Int = 8) {
    Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        val shown = maxOf(4, minOf(size, count + if (count < size) 1 else 0))
        repeat(shown) { i ->
            Box(
                Modifier
                    .size(14.dp)
                    .clip(CircleShape)
                    .background(if (i < count) Brand.Pink else Color.Transparent)
                    .border(1.5.dp, if (i < count) Brand.Pink else Brand.TextMuted, CircleShape)
            )
        }
    }
}

/** A number pad that works by touch and with a TV remote. */
@Composable
fun PinPad(onDigit: (String) -> Unit, onBack: () -> Unit, onOk: () -> Unit, okEnabled: Boolean) {
    val first = remember { FocusRequester() }
    LaunchedEffect(Unit) { runCatching { first.requestFocus() } }
    val rows = listOf(listOf("1", "2", "3"), listOf("4", "5", "6"), listOf("7", "8", "9"), listOf("⌫", "0", "OK"))
    Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
        rows.forEach { row ->
            Row(horizontalArrangement = Arrangement.spacedBy(18.dp)) {
                row.forEach { k ->
                    val mod = if (k == "1") Modifier.focusRequester(first) else Modifier
                    PadKey(
                        label = k,
                        enabled = k != "OK" || okEnabled,
                        modifier = mod,
                        onClick = {
                            when (k) {
                                "⌫" -> onBack()
                                "OK" -> onOk()
                                else -> onDigit(k)
                            }
                        },
                    )
                }
            }
        }
    }
}

@Composable
private fun PadKey(label: String, enabled: Boolean, modifier: Modifier, onClick: () -> Unit) {
    val source = remember { MutableInteractionSource() }
    val focused by source.collectIsFocusedAsState()
    Box(
        modifier
            .size(68.dp)
            .clip(CircleShape)
            .background(
                when {
                    focused -> Brand.Pink.copy(alpha = 0.35f)
                    label == "OK" && enabled -> Brand.Pink.copy(alpha = 0.85f)
                    else -> Brand.Surface
                }
            )
            .border(if (focused) 2.dp else 0.dp, if (focused) Brand.Pink else Color.Transparent, CircleShape)
            .clickable(enabled = enabled, interactionSource = source, indication = null, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        if (label == "⌫") {
            Icon(Icons.AutoMirrored.Rounded.Backspace, "Delete", tint = Brand.Text)
        } else {
            Text(
                label,
                fontSize = if (label == "OK") 18.sp else 26.sp,
                fontWeight = FontWeight.SemiBold,
                color = if (enabled) Brand.Text else Brand.TextMuted,
                textAlign = TextAlign.Center,
            )
        }
    }
}

/**
 * Asks for a new PIN twice, or the current PIN once (to change or turn off
 * the lock). Calls onDone with the PIN entered.
 */
@Composable
fun PinDialog(mode: PinDialogMode, onDismiss: () -> Unit, onDone: (String) -> Unit) {
    val context = LocalContext.current
    var pin by remember { mutableStateOf("") }
    var first by remember { mutableStateOf<String?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    val title = when {
        mode == PinDialogMode.Current -> "Enter your current PIN"
        first == null -> "Choose a PIN (4 to 8 digits)"
        else -> "Enter the PIN again"
    }

    fun ok() {
        if (pin.length < 4) return
        when {
            mode == PinDialogMode.Current -> {
                if (AppLock.checkPin(context, pin)) onDone(pin) else {
                    error = "Wrong PIN"
                    pin = ""
                }
            }
            first == null -> {
                first = pin
                pin = ""
                error = null
            }
            first == pin -> onDone(pin)
            else -> {
                error = "The PINs did not match. Choose again."
                first = null
                pin = ""
            }
        }
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title) },
        text = {
            Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                PinDots(pin.length)
                if (error != null) {
                    Spacer(Modifier.height(8.dp))
                    Text(error!!, color = Brand.Pink, style = MaterialTheme.typography.bodySmall)
                }
                Spacer(Modifier.height(16.dp))
                PinPad(
                    onDigit = { if (pin.length < 8) pin += it },
                    onBack = { pin = pin.dropLast(1) },
                    onOk = { ok() },
                    okEnabled = pin.length >= 4,
                )
            }
        },
        confirmButton = {},
        dismissButton = { TextButton(onClick = onDismiss) { Text("Cancel") } },
    )
}

enum class PinDialogMode { New, Current }

/** The App lock settings, under You. */
@Composable
fun AppLockSettings() {
    val context = LocalContext.current
    var dialog by remember { mutableStateOf<String?>(null) }
    Column(Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 6.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text("App lock", style = MaterialTheme.typography.titleSmall)
                Text(
                    "Ask for your fingerprint or a PIN when Stasharr opens. Kept on this phone only.",
                    style = MaterialTheme.typography.bodySmall,
                    color = Brand.TextMuted,
                )
            }
            androidx.compose.material3.Switch(
                checked = AppLock.enabled,
                onCheckedChange = { on -> dialog = if (on) "on" else "off" },
            )
        }
        if (AppLock.enabled) {
            Spacer(Modifier.height(8.dp))
            Text("Lock again after leaving the app", style = MaterialTheme.typography.bodySmall, color = Brand.TextMuted)
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.padding(top = 4.dp)) {
                AppLock.lockAfterChoices.forEach { (secs, label) ->
                    val on = AppLock.lockAfter == secs
                    Text(
                        label,
                        style = MaterialTheme.typography.labelMedium,
                        color = if (on) Color.White else Brand.Text,
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(if (on) Brand.Pink else Brand.Surface)
                            .clickable { AppLock.setLockAfter(context, secs) }
                            .padding(horizontal = 12.dp, vertical = 6.dp),
                    )
                }
            }
            if (AppLock.biometricAvailable(context)) {
                SettingSwitch("Unlock with fingerprint or face", AppLock.useBiometric) { AppLock.setBiometric(context, it) }
            }
            SettingSwitch("Hide in recent apps and block screenshots", AppLock.hideContent) { AppLock.setHideContent(context, it) }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                TextButton(onClick = { dialog = "change" }) { Text("Change PIN") }
                TextButton(onClick = { AppLock.lockNow() }) { Text("Lock now") }
            }
        }
    }

    when (dialog) {
        "on" -> PinDialog(PinDialogMode.New, onDismiss = { dialog = null }) {
            AppLock.turnOn(context, it)
            dialog = null
        }
        "off" -> PinDialog(PinDialogMode.Current, onDismiss = { dialog = null }) {
            AppLock.turnOff(context)
            dialog = null
        }
        "change" -> PinDialog(PinDialogMode.Current, onDismiss = { dialog = null }) { dialog = "new" }
        "new" -> PinDialog(PinDialogMode.New, onDismiss = { dialog = null }) {
            AppLock.turnOn(context, it)
            dialog = null
        }
    }
}

@Composable
private fun SettingSwitch(label: String, checked: Boolean, onChange: (Boolean) -> Unit) {
    Row(Modifier.fillMaxWidth().padding(top = 6.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(label, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f))
        androidx.compose.material3.Switch(checked = checked, onCheckedChange = onChange)
    }
}
