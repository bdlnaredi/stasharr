package app.stasharr.ui.screens

import android.view.ViewGroup
import androidx.annotation.OptIn
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.ui.AspectRatioFrameLayout
import androidx.media3.ui.PlayerView
import app.stasharr.app
import app.stasharr.data.TvProgramme
import app.stasharr.player.newPlayer
import app.stasharr.ui.LocalNav
import app.stasharr.ui.components.GradientText
import app.stasharr.ui.components.LoadingBox
import app.stasharr.ui.theme.Brand

private val lengths = listOf(5, 10, 20, 30)

/** The converted stream of a scene from a point in its file, for videos the phone cannot play. */
private fun convertedUrl(stream: String, start: Double): String {
    val q = stream.indexOf('?')
    val path = if (q >= 0) stream.substring(0, q) else stream
    val query = if (q >= 0) stream.substring(q + 1) else ""
    val live = path.removeSuffix("/stream") + "/stream.mp4"
    val params = listOf(query, "start=${start.toInt()}").filter { it.isNotBlank() }.joinToString("&")
    return "$live?$params"
}

private fun clipItem(c: TvProgramme): MediaItem? {
    val stream = c.scene.paths.stream ?: return null
    return MediaItem.Builder()
        .setUri(stream)
        .setClippingConfiguration(
            MediaItem.ClippingConfiguration.Builder()
                .setStartPositionMs((c.fileStart * 1000).toLong())
                .setEndPositionMs((c.fileEnd * 1000).toLong())
                .build()
        )
        .build()
}

/**
 * A performer's best of: the best moments of all their scenes, played one
 * after another. Previous and next skip between moments.
 */
@OptIn(UnstableApi::class)
@Composable
fun SupercutScreen(id: String, name: String) {
    val context = LocalContext.current
    val nav = LocalNav.current
    var minutes by remember { mutableIntStateOf(10) }
    var clips by remember { mutableStateOf<List<TvProgramme>?>(null) }
    var current by remember { mutableIntStateOf(0) }

    val player = remember { newPlayer(context) }
    DisposableEffect(Unit) { onDispose { player.release() } }
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    DisposableEffect(lifecycle) {
        val obs = LifecycleEventObserver { _, e -> if (e == Lifecycle.Event.ON_PAUSE) player.pause() }
        lifecycle.addObserver(obs)
        onDispose { lifecycle.removeObserver(obs) }
    }

    LaunchedEffect(minutes) {
        clips = null
        val list = runCatching { app.repo.performerSupercut(id, minutes) }.getOrDefault(emptyList())
        clips = list
        current = 0
        val items = list.mapNotNull { clipItem(it) }
        player.setMediaItems(items)
        player.prepare()
        player.playWhenReady = true
    }

    DisposableEffect(player) {
        val listener = object : Player.Listener {
            override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) {
                current = player.currentMediaItemIndex
            }

            override fun onPlayerError(error: PlaybackException) {
                // the phone can't play this file: the converted stream of the moment
                val list = clips ?: return
                val i = player.currentMediaItemIndex
                val c = list.getOrNull(i) ?: return
                val stream = c.scene.paths.stream ?: return
                val item = MediaItem.Builder()
                    .setUri(convertedUrl(stream, c.fileStart))
                    .setClippingConfiguration(
                        MediaItem.ClippingConfiguration.Builder()
                            .setEndPositionMs(((c.fileEnd - c.fileStart.toInt()) * 1000).toLong())
                            .build()
                    )
                    .build()
                player.replaceMediaItem(i, item)
                player.prepare()
                player.playWhenReady = true
            }
        }
        player.addListener(listener)
        onDispose { player.removeListener(listener) }
    }

    Column(Modifier.fillMaxSize().background(Brand.Background)) {
        Column(Modifier.fillMaxWidth().statusBarsPadding().padding(horizontal = 18.dp, vertical = 10.dp)) {
            Text("BEST OF", color = Brand.Pink, fontSize = 12.sp, fontWeight = FontWeight.Bold)
            GradientText(name.ifBlank { "Best of" })
            Row(Modifier.padding(top = 10.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                lengths.forEach { m ->
                    Text(
                        "$m min",
                        color = Color.White,
                        fontSize = 13.sp,
                        modifier = Modifier
                            .clip(RoundedCornerShape(50))
                            .background(if (m == minutes) Color(0xFFE11D48) else Brand.Surface)
                            .clickable { minutes = m }
                            .padding(horizontal = 14.dp, vertical = 7.dp),
                    )
                }
            }
        }
        val list = clips
        when {
            list == null -> LoadingBox()
            list.isEmpty() -> Box(Modifier.fillMaxSize().padding(24.dp), contentAlignment = Alignment.Center) {
                Text("No scenes to make a best of from yet.", color = Brand.TextMuted)
            }
            else -> {
                AndroidView(
                    factory = { ctx ->
                        PlayerView(ctx).apply {
                            useController = true
                            resizeMode = AspectRatioFrameLayout.RESIZE_MODE_FIT
                            layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
                            this.player = player
                        }
                    },
                    modifier = Modifier.fillMaxWidth().aspectRatio(16f / 9f).background(Color.Black),
                )
                val c = list.getOrNull(current)
                if (c != null) {
                    Column(Modifier.padding(horizontal = 18.dp, vertical = 14.dp)) {
                        Text(c.displayTitle, color = Brand.Text, fontWeight = FontWeight.Bold, maxLines = 2, overflow = TextOverflow.Ellipsis)
                        Text("Moment ${current + 1} of ${list.size}", color = Brand.TextMuted, fontSize = 13.sp)
                        Text(
                            "Open scene",
                            color = Color.White,
                            fontWeight = FontWeight.Bold,
                            modifier = Modifier
                                .padding(top = 12.dp)
                                .clip(RoundedCornerShape(50))
                                .background(Color(0xFFE11D48))
                                .clickable {
                                    player.pause()
                                    val into = (player.currentPosition / 1000.0)
                                    nav.play(c.scene.id, c.start + into)
                                }
                                .padding(horizontal = 18.dp, vertical = 9.dp),
                        )
                    }
                }
            }
        }
    }
}
