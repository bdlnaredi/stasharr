package app.stasharr.ui.screens

import android.view.ViewGroup
import androidx.annotation.OptIn
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.VolumeOff
import androidx.compose.material.icons.automirrored.rounded.VolumeUp
import androidx.compose.material.icons.rounded.Fullscreen
import androidx.compose.material.icons.rounded.FullscreenExit
import androidx.compose.material.icons.rounded.KeyboardArrowDown
import androidx.compose.material.icons.rounded.KeyboardArrowUp
import androidx.compose.material.icons.rounded.LiveTv
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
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
import app.stasharr.data.TvNow
import app.stasharr.data.TvProgramme
import app.stasharr.player.newPlayer
import app.stasharr.ui.LocalNav
import app.stasharr.ui.components.GradientText
import app.stasharr.ui.components.LoadingBox
import app.stasharr.ui.theme.Brand
import coil.compose.AsyncImage
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** Where a programme was when the server was asked, and when that was. */
private data class Tuned(val now: TvNow, val at: Long) {
    /** How far into the scene's file the channel is now. */
    fun fileTime(): Double {
        val elapsed = (System.currentTimeMillis() - at) / 1000.0
        val p = now.programme
        return minOf(p.fileStart + now.offset + elapsed, p.fileEnd - 1)
    }
}

/** The converted stream of a scene from a point in its file, for videos the phone cannot play. */
private fun liveUrl(stream: String, start: Double): String {
    val q = stream.indexOf('?')
    val path = if (q >= 0) stream.substring(0, q) else stream
    val query = if (q >= 0) stream.substring(q + 1) else ""
    val live = path.removeSuffix("/stream") + "/stream.mp4"
    val params = listOf(query, "start=${start.toInt()}").filter { it.isNotBlank() }.joinToString("&")
    return "$live?$params"
}

private fun clock(sec: Double): String {
    val s = maxOf(0, sec.toInt())
    val h = s / 3600
    val m = (s % 3600) / 60
    val r = (s % 60).toString().padStart(2, '0')
    return if (h > 0) "$h:${m.toString().padStart(2, '0')}:$r" else "$m:$r"
}

/**
 * TV: endless channels of scenes or marker moments that are on whether
 * anyone watches. Tune in and it plays from wherever the channel is now;
 * swipe the picture up or down to change channel.
 */
@OptIn(UnstableApi::class)
@Composable
fun TvScreen() {
    val context = LocalContext.current
    val nav = LocalNav.current
    val scope = rememberCoroutineScope()

    var guide by remember { mutableStateOf<List<TvNow>?>(null) }
    var guideAt by remember { mutableLongStateOf(System.currentTimeMillis()) }
    var channelId by remember { mutableStateOf<String?>(null) }
    var tuned by remember { mutableStateOf<Tuned?>(null) }
    var empty by remember { mutableStateOf(false) }
    var muted by remember { mutableStateOf(false) }
    var full by remember { mutableStateOf(false) }
    var showInfo by remember { mutableStateOf(true) }
    // set when the converted stream is used: where in the file it starts
    var liveBase by remember { mutableStateOf<Double?>(null) }
    var tick by remember { mutableIntStateOf(0) }

    val player = remember { newPlayer(context) }
    DisposableEffect(Unit) { onDispose { player.release() } }

    val lifecycle = LocalLifecycleOwner.current.lifecycle
    DisposableEffect(lifecycle) {
        val obs = LifecycleEventObserver { _, e ->
            if (e == Lifecycle.Event.ON_PAUSE) player.pause()
            // live TV: back from the background, catch up with the channel
            if (e == Lifecycle.Event.ON_RESUME && tuned != null) tick++
        }
        lifecycle.addObserver(obs)
        onDispose { lifecycle.removeObserver(obs) }
    }
    LaunchedEffect(muted) { player.volume = if (muted) 0f else 1f }

    // the channel guide, refreshed every minute
    LaunchedEffect(Unit) {
        while (true) {
            runCatching { app.repo.tvGuide() }.onSuccess {
                guide = it
                guideAt = System.currentTimeMillis()
            }
            if (guide == null) guide = emptyList()
            delay(60_000)
        }
    }

    val channels = guide.orEmpty()
    val channelIndex = channels.indexOfFirst { it.channel.id == channelId }.coerceAtLeast(0)
    val channel = channels.getOrNull(channelIndex)?.channel

    // ask the server what the channel shows now: when tuning in, when a
    // programme ends, and when coming back to the app
    LaunchedEffect(channel?.id, tick) {
        val id = channel?.id ?: return@LaunchedEffect
        val now = runCatching { app.repo.tvNow(id) }.getOrNull()
        if (now == null) {
            empty = true
            tuned = null
            player.stop()
            return@LaunchedEffect
        }
        empty = false
        liveBase = null
        val t = Tuned(now, System.currentTimeMillis())
        tuned = t
        showInfo = true
        val stream = now.programme.scene.paths.stream ?: return@LaunchedEffect
        val p = now.programme
        val item = MediaItem.Builder()
            .setUri(stream)
            .setClippingConfiguration(
                MediaItem.ClippingConfiguration.Builder()
                    .setStartPositionMs((p.fileStart * 1000).toLong())
                    .setEndPositionMs((p.fileEnd * 1000).toLong())
                    .build()
            )
            .build()
        player.setMediaItem(item, ((t.fileTime() - p.fileStart) * 1000).toLong().coerceAtLeast(0))
        player.prepare()
        player.playWhenReady = true
    }

    // the programme is over: on to whatever the channel shows now; if the
    // phone cannot play the file, the converted stream
    DisposableEffect(player) {
        val listener = object : Player.Listener {
            override fun onPlaybackStateChanged(state: Int) {
                if (state == Player.STATE_ENDED) tick++
            }

            override fun onPlayerError(error: PlaybackException) {
                val t = tuned ?: return
                val stream = t.now.programme.scene.paths.stream ?: return
                if (liveBase != null) {
                    // already converted: skip to what's next
                    scope.launch { delay(1500); tick++ }
                    return
                }
                val start = t.fileTime()
                liveBase = start
                val left = t.now.programme.fileEnd - start
                player.setMediaItem(
                    MediaItem.Builder()
                        .setUri(liveUrl(stream, start))
                        .setClippingConfiguration(
                            MediaItem.ClippingConfiguration.Builder()
                                .setEndPositionMs((maxOf(1.0, left) * 1000).toLong())
                                .build()
                        )
                        .build()
                )
                player.prepare()
                player.playWhenReady = true
            }
        }
        player.addListener(listener)
        onDispose { player.removeListener(listener) }
    }

    // the info over the picture fades after a while
    LaunchedEffect(showInfo, tuned) {
        if (showInfo) {
            delay(6000)
            showInfo = false
        }
    }

    fun change(step: Int) {
        if (channels.isEmpty()) return
        channelId = channels[(channelIndex + step + channels.size) % channels.size].channel.id
    }

    Column(Modifier.fillMaxSize().background(if (full) Color.Black else Brand.Background)) {
        if (!full) {
            Row(
                Modifier.fillMaxWidth().statusBarsPadding().padding(horizontal = 18.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                GradientText("TV", modifier = Modifier.weight(1f))
            }
        }
        when {
            guide == null -> LoadingBox()
            channels.isEmpty() -> Box(Modifier.fillMaxSize().padding(24.dp), contentAlignment = Alignment.Center) {
                Text("No channels have anything to show yet.", color = Brand.TextMuted)
            }
            else -> {
                // the picture
                Box(
                    (if (full) Modifier.fillMaxSize() else Modifier.fillMaxWidth().aspectRatio(16f / 9f))
                        .background(Color.Black)
                        .clickable { showInfo = !showInfo }
                        .pointerInput(channels.size) {
                            var drag = 0f
                            detectVerticalDragGestures(
                                onDragStart = { drag = 0f },
                                onDragEnd = {
                                    if (drag < -80) change(1) else if (drag > 80) change(-1)
                                },
                            ) { _, amount -> drag += amount }
                        },
                ) {
                    AndroidView(
                        factory = { ctx ->
                            PlayerView(ctx).apply {
                                useController = false
                                resizeMode = AspectRatioFrameLayout.RESIZE_MODE_FIT
                                layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
                                this.player = player
                            }
                        },
                        modifier = Modifier.fillMaxSize(),
                    )
                    if (empty) {
                        Text(
                            "Nothing to show on this channel right now.",
                            color = Color.White.copy(alpha = 0.75f),
                            modifier = Modifier.align(Alignment.Center),
                        )
                    }
                    if (showInfo) {
                        TvOverlay(
                            channelName = channel?.name.orEmpty(),
                            tuned = tuned,
                            muted = muted,
                            full = full,
                            onUp = { change(-1) },
                            onDown = { change(1) },
                            onMute = { muted = !muted },
                            onFull = { full = !full },
                            onOpen = {
                                tuned?.let { t ->
                                    val p = t.now.programme
                                    player.pause()
                                    nav.play(p.scene.id, (t.fileTime() - p.fileStart) + p.start)
                                }
                            },
                        )
                    }
                }
                if (!full) {
                    TvGuide(
                        guide = channels,
                        guideAt = guideAt,
                        current = channelIndex,
                        onPick = { channelId = channels[it].channel.id },
                    )
                }
            }
        }
    }
}

@Composable
private fun TvOverlay(
    channelName: String,
    tuned: Tuned?,
    muted: Boolean,
    full: Boolean,
    onUp: () -> Unit,
    onDown: () -> Unit,
    onMute: () -> Unit,
    onFull: () -> Unit,
    onOpen: () -> Unit,
) {
    Box(Modifier.fillMaxSize()) {
        Row(
            Modifier
                .fillMaxWidth()
                .background(Brush.verticalGradient(listOf(Color.Black.copy(alpha = 0.7f), Color.Transparent)))
                .padding(12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                "● LIVE",
                color = Color.White,
                fontSize = 11.sp,
                fontWeight = FontWeight.Bold,
                modifier = Modifier.clip(RoundedCornerShape(4.dp)).background(Color(0xFFE11D48)).padding(horizontal = 6.dp, vertical = 2.dp),
            )
            Spacer(Modifier.width(10.dp))
            Text(channelName, color = Color.White, fontWeight = FontWeight.Bold, fontSize = 16.sp, maxLines = 1)
        }
        Row(
            Modifier
                .align(Alignment.BottomStart)
                .fillMaxWidth()
                .background(Brush.verticalGradient(listOf(Color.Transparent, Color.Black.copy(alpha = 0.85f))))
                .padding(start = 12.dp, end = 4.dp, top = 28.dp, bottom = 6.dp),
            verticalAlignment = Alignment.Bottom,
        ) {
            Column(Modifier.weight(1f)) {
                tuned?.now?.let { now ->
                    Text(now.programme.displayTitle, color = Color.White, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    val meta = listOfNotNull(
                        now.programme.scene.studio?.name,
                        now.programme.scene.performers.take(3).joinToString { it.name }.ifBlank { null },
                    ).joinToString(" · ")
                    if (meta.isNotBlank()) Text(meta, color = Color.White.copy(alpha = 0.8f), fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    now.next.firstOrNull()?.let {
                        Text("Up next: ${it.displayTitle}", color = Color.White.copy(alpha = 0.7f), fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                }
            }
            IconButton(onClick = onUp) { Icon(Icons.Rounded.KeyboardArrowUp, "Channel up", tint = Color.White) }
            IconButton(onClick = onDown) { Icon(Icons.Rounded.KeyboardArrowDown, "Channel down", tint = Color.White) }
            IconButton(onClick = onMute) {
                Icon(if (muted) Icons.AutoMirrored.Rounded.VolumeOff else Icons.AutoMirrored.Rounded.VolumeUp, if (muted) "Sound on" else "Mute", tint = Color.White)
            }
            IconButton(onClick = onOpen) { Icon(Icons.Rounded.PlayArrow, "Open scene", tint = Color.White) }
            IconButton(onClick = onFull) {
                Icon(if (full) Icons.Rounded.FullscreenExit else Icons.Rounded.Fullscreen, "Full screen", tint = Color.White)
            }
        }
    }
}

@Composable
private fun TvGuide(guide: List<TvNow>, guideAt: Long, current: Int, onPick: (Int) -> Unit) {
    // progress bars move along
    var now by remember { mutableLongStateOf(System.currentTimeMillis()) }
    LaunchedEffect(Unit) {
        while (true) {
            delay(5000)
            now = System.currentTimeMillis()
        }
    }
    val elapsed = (now - guideAt) / 1000.0
    LazyColumn(
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 14.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        itemsIndexed(guide, key = { _, g -> g.channel.id }) { i, g ->
            val p: TvProgramme = g.programme
            val len = maxOf(1.0, p.length)
            val done = ((g.offset + elapsed) / len).coerceIn(0.0, 1.0)
            val on = i == current
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(if (on) Brand.SurfaceHigh else Brand.Surface)
                    .then(if (on) Modifier.border(2.dp, Brand.Pink, RoundedCornerShape(12.dp)) else Modifier)
                    .clickable { onPick(i) }
                    .padding(8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(Modifier.width(128.dp).aspectRatio(16f / 9f).clip(RoundedCornerShape(8.dp)).background(Color.Black)) {
                    AsyncImage(
                        model = p.scene.paths.screenshot,
                        contentDescription = null,
                        contentScale = ContentScale.Crop,
                        modifier = Modifier.fillMaxSize(),
                    )
                    Box(Modifier.align(Alignment.BottomStart).fillMaxWidth().height(3.dp).background(Color.White.copy(alpha = 0.25f))) {
                        Box(Modifier.fillMaxHeight().fillMaxWidth(done.toFloat()).background(Color(0xFFE11D48)))
                    }
                }
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(Icons.Rounded.LiveTv, null, tint = Brand.Pink, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("${i + 1}  ${g.channel.name}", color = Brand.Text, fontWeight = FontWeight.Bold, maxLines = 1)
                    }
                    Text(p.displayTitle, color = Brand.TextMuted, fontSize = 13.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Text("${clock(len - minOf(len, g.offset + elapsed))} left", color = Brand.TextMuted, fontSize = 12.sp)
                }
            }
        }
    }
}
