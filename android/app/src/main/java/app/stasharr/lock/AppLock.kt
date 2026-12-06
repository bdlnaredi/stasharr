package app.stasharr.lock

import android.app.Activity
import android.app.Application
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.Bundle
import android.os.SystemClock
import android.view.WindowManager
import androidx.biometric.BiometricManager
import androidx.biometric.BiometricManager.Authenticators.BIOMETRIC_STRONG
import androidx.biometric.BiometricManager.Authenticators.BIOMETRIC_WEAK
import androidx.biometric.BiometricPrompt
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.core.content.ContextCompat
import androidx.fragment.app.FragmentActivity
import app.stasharr.MainActivity
import app.stasharr.StasharrApp
import app.stasharr.ui.SiteMode
import java.security.MessageDigest
import java.security.SecureRandom

/**
 * Stasharr: the app lock. When on, the app asks for the fingerprint (or
 * face) or a PIN when it opens, and again after it was away for the chosen
 * time. It also shows blank in recent apps and blocks screenshots.
 *
 * The PIN is kept only as a salted hash on this phone.
 */
object AppLock {
    private const val PREFS = "app_lock"

    /** Whether the lock is on. */
    var enabled by mutableStateOf(false)
        private set

    /** Whether the fingerprint (or face) can unlock, besides the PIN. */
    var useBiometric by mutableStateOf(true)
        private set

    /** Seconds away before it locks again: 0 is at once. */
    var lockAfter by mutableIntStateOf(0)
        private set

    /** Blank in recent apps, and no screenshots or screen recording. */
    var hideContent by mutableStateOf(true)
        private set

    /** Whether the app is locked now. */
    var locked by mutableStateOf(false)
        private set

    /** Wrong PINs in a row, to slow guessing down. */
    var wrongTries by mutableIntStateOf(0)
        private set
    private var waitUntil = 0L

    val lockAfterChoices = listOf(0 to "At once", 60 to "1 minute", 300 to "5 minutes", 900 to "15 minutes")

    private var started = 0
    private var leftAt = 0L
    private val activities = mutableListOf<Activity>()

    fun install(app: Application) {
        val p = app.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        enabled = p.getBoolean("enabled", false) && p.getString("pin", null) != null
        useBiometric = p.getBoolean("biometric", true)
        lockAfter = p.getInt("after", 0)
        hideContent = p.getBoolean("hide", true)
        // wrong PINs survive closing the app, so it cannot be used to skip the wait
        wrongTries = p.getInt("wrong", 0)
        val left = (p.getLong("wait_until", 0L) - System.currentTimeMillis()).coerceIn(0L, 900_000L)
        if (left > 0) waitUntil = SystemClock.elapsedRealtime() + left
        // a fresh start is always locked
        locked = enabled

        app.registerActivityLifecycleCallbacks(object : Application.ActivityLifecycleCallbacks {
            override fun onActivityCreated(a: Activity, b: Bundle?) {
                activities.add(a)
                applySecure(a)
            }

            override fun onActivityStarted(a: Activity) {
                if (started == 0 && enabled && leftAt > 0 &&
                    SystemClock.elapsedRealtime() - leftAt >= lockAfter * 1000L
                ) {
                    locked = true
                }
                started++
            }

            override fun onActivityStopped(a: Activity) {
                started = (started - 1).coerceAtLeast(0)
                if (started == 0) leftAt = SystemClock.elapsedRealtime()
            }

            override fun onActivityDestroyed(a: Activity) {
                activities.remove(a)
            }

            override fun onActivityResumed(a: Activity) {}
            override fun onActivityPaused(a: Activity) {}
            override fun onActivitySaveInstanceState(a: Activity, b: Bundle) {}
        })
    }

    private fun applySecure(a: Activity) {
        if (enabled && hideContent) {
            a.window.setFlags(WindowManager.LayoutParams.FLAG_SECURE, WindowManager.LayoutParams.FLAG_SECURE)
        } else {
            a.window.clearFlags(WindowManager.LayoutParams.FLAG_SECURE)
        }
    }

    private fun applySecureAll() = activities.toList().forEach { applySecure(it) }

    // ------------------------------------------------------------ PIN

    private fun hash(salt: String, pin: String): String {
        val d = MessageDigest.getInstance("SHA-256").digest((salt + ":" + pin).toByteArray())
        return d.joinToString("") { "%02x".format(it) }
    }

    fun checkPin(context: Context, pin: String): Boolean {
        val p = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val salt = p.getString("salt", null) ?: return false
        val want = p.getString("pin", null) ?: return false
        return MessageDigest.isEqual(hash(salt, pin).toByteArray(), want.toByteArray())
    }

    /** Seconds to wait before the next try, after several wrong PINs. */
    fun waitSeconds(): Int {
        val left = waitUntil - SystemClock.elapsedRealtime()
        return if (left > 0) ((left + 999) / 1000).toInt() else 0
    }

    /** Tries a PIN on the lock screen; unlocks when right. */
    fun tryUnlock(context: Context, pin: String): Boolean {
        if (waitSeconds() > 0) return false
        if (checkPin(context, pin)) {
            resetTries(context)
            locked = false
            return true
        }
        wrongTries++
        var wallUntil = 0L
        // after 5 wrong: 30 s, doubling each time, at most 15 minutes
        if (wrongTries >= 5) {
            val secs = (30L shl (wrongTries - 5).coerceAtMost(5)).coerceAtMost(900L)
            waitUntil = SystemClock.elapsedRealtime() + secs * 1000
            wallUntil = System.currentTimeMillis() + secs * 1000
        }
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit()
            .putInt("wrong", wrongTries)
            .putLong("wait_until", wallUntil)
            .apply()
        return false
    }

    private fun resetTries(context: Context) {
        wrongTries = 0
        waitUntil = 0L
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit()
            .remove("wrong").remove("wait_until").apply()
    }

    /** Turns the lock on with a new PIN. */
    fun turnOn(context: Context, pin: String) {
        val salt = ByteArray(16).also { SecureRandom().nextBytes(it) }.joinToString("") { "%02x".format(it) }
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit()
            .putString("salt", salt)
            .putString("pin", hash(salt, pin))
            .putBoolean("enabled", true)
            .apply()
        enabled = true
        locked = false
        applySecureAll()
    }

    fun turnOff(context: Context) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit()
            .remove("salt").remove("pin").putBoolean("enabled", false).apply()
        enabled = false
        locked = false
        applySecureAll()
    }

    fun setBiometric(context: Context, on: Boolean) {
        useBiometric = on
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putBoolean("biometric", on).apply()
    }

    fun setLockAfter(context: Context, seconds: Int) {
        lockAfter = seconds
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putInt("after", seconds).apply()
    }

    fun setHideContent(context: Context, on: Boolean) {
        hideContent = on
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putBoolean("hide", on).apply()
        applySecureAll()
    }

    /** Locks now (the lock screen's "Lock now" and the settings). */
    fun lockNow() {
        if (enabled) locked = true
    }

    // ------------------------------------------------------------ fingerprint

    /** Whether this phone has a fingerprint or face unlock set up. */
    // (Android 9 and newer: older ones draw the prompt with a theme the app
    // does not use, so they unlock with the PIN)
    fun biometricAvailable(context: Context): Boolean =
        Build.VERSION.SDK_INT >= Build.VERSION_CODES.P &&
            BiometricManager.from(context).canAuthenticate(BIOMETRIC_STRONG or BIOMETRIC_WEAK) == BiometricManager.BIOMETRIC_SUCCESS

    /** Shows the system fingerprint (or face) prompt; unlocks on success. */
    fun promptBiometric(activity: FragmentActivity) {
        if (!enabled || !useBiometric || !biometricAvailable(activity)) return
        val prompt = BiometricPrompt(
            activity,
            ContextCompat.getMainExecutor(activity),
            object : BiometricPrompt.AuthenticationCallback() {
                override fun onAuthenticationSucceeded(result: BiometricPrompt.AuthenticationResult) {
                    resetTries(activity)
                    locked = false
                }
            },
        )
        val info = BiometricPrompt.PromptInfo.Builder()
            .setTitle("Unlock Stasharr")
            .setNegativeButtonText("Use PIN")
            .setAllowedAuthenticators(BIOMETRIC_STRONG or BIOMETRIC_WEAK)
            .build()
        runCatching { prompt.authenticate(info) }
    }

    // ------------------------------------------------------------ forgotten PIN

    /**
     * Forgotten PIN: turns the lock off and signs out of the server, so
     * whoever unlocks must know the Stasharr password.
     */
    fun forgotPin(context: Context, signOut: () -> Unit) {
        turnOff(context)
        signOut()
    }
}

/**
 * Signs out of the server (keeping its address) and starts the app again at
 * the sign in screen: after "Forgot PIN?".
 */
fun signOutAndRestart(activity: Activity) {
    val application = activity.application as StasharrApp
    SiteMode.clear(application)
    val server = application.session.serverUrl
    application.session.clear()
    application.session.serverUrl = server
    application.session.loggedOut = true
    val start = Intent(activity, MainActivity::class.java)
        .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK)
    activity.startActivity(start)
    activity.finish()
}
