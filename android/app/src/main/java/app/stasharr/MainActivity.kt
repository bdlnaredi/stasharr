package app.stasharr

import androidx.fragment.app.FragmentActivity
import app.stasharr.lock.LockGate
import app.stasharr.lock.signOutAndRestart
import android.content.Intent
import android.os.Bundle
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import app.stasharr.alerts.FavoriteAlertsState
import app.stasharr.ui.StasharrRoot
import app.stasharr.ui.theme.StasharrTheme

class MainActivity : FragmentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.dark(android.graphics.Color.TRANSPARENT),
            navigationBarStyle = SystemBarStyle.dark(android.graphics.Color.TRANSPARENT),
        )
        super.onCreate(savedInstanceState)
        openFrom(intent)
        setContent {
            StasharrTheme {
                LockGate(onSignOut = { signOutAndRestart(this) }) {
                    StasharrRoot()
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        openFrom(intent)
    }

    // a notification about a new scene opens that scene
    private fun openFrom(intent: Intent?) {
        intent?.getStringExtra(FavoriteAlertsState.EXTRA_SCENE)?.let {
            FavoriteAlertsState.openScene = it
            intent.removeExtra(FavoriteAlertsState.EXTRA_SCENE)
        }
    }
}
