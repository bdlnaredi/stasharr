package app.stasharr.ui.screens

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.rememberTransformableState
import androidx.compose.foundation.gestures.transformable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.staggeredgrid.LazyVerticalStaggeredGrid
import androidx.compose.foundation.lazy.staggeredgrid.StaggeredGridCells
import androidx.compose.foundation.lazy.staggeredgrid.StaggeredGridItemSpan
import androidx.compose.foundation.lazy.staggeredgrid.itemsIndexed
import androidx.compose.foundation.lazy.staggeredgrid.rememberLazyStaggeredGridState
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.PhotoLibrary
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import app.stasharr.app
import app.stasharr.data.Gallery
import app.stasharr.data.Movie
import app.stasharr.data.Photo
import app.stasharr.data.SortState
import app.stasharr.data.Sorts
import app.stasharr.ui.AppLayouts
import app.stasharr.ui.LocalNav
import app.stasharr.ui.components.Chip
import app.stasharr.ui.components.ChipRow
import app.stasharr.ui.components.GlassButton
import app.stasharr.ui.components.GradientText
import app.stasharr.ui.components.PagedGrid
import app.stasharr.ui.components.PagedState
import app.stasharr.ui.components.PerformerBubble
import app.stasharr.ui.components.SectionHeader
import app.stasharr.ui.components.layoutFrame
import app.stasharr.ui.components.rememberLoad
import app.stasharr.ui.components.rememberPaged
import app.stasharr.ui.theme.Brand
import coil.compose.AsyncImage
import kotlinx.coroutines.flow.distinctUntilChanged

// Stasharr: movies (Stash groups) and photos (galleries and images).

// ---------------------------------------------------------------- tiles

/** A movie as its box cover, with the year and how many scenes it has. */
@Composable
fun MovieTile(movie: Movie, onClick: () -> Unit, modifier: Modifier = Modifier, width: Dp? = 130.dp) {
    val corner = RoundedCornerShape(AppLayouts.current.corner)
    Column((if (width != null) modifier.width(width) else modifier.fillMaxWidth()).clickable(onClick = onClick)) {
        Box(
            Modifier
                .fillMaxWidth()
                .aspectRatio(2f / 3f)
                .layoutFrame()
                .clip(corner)
                .background(Brush.linearGradient(listOf(Brand.SurfaceHigh, Brand.Surface)))
                .border(1.dp, Brand.Outline, corner),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                movie.name,
                style = MaterialTheme.typography.titleSmall,
                color = Brand.TextMuted,
                maxLines = 4,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.padding(10.dp),
            )
            if (movie.hasCover) {
                AsyncImage(
                    model = movie.cover,
                    contentDescription = movie.name,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier.fillMaxSize(),
                )
            }
        }
        Spacer(Modifier.height(6.dp))
        Text(movie.name, style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Text(
            listOfNotNull(movie.year, "${movie.sceneCount} scenes").joinToString(" · "),
            style = MaterialTheme.typography.bodySmall,
            color = Brand.TextMuted,
            maxLines = 1,
        )
    }
}

/** A gallery's cover with how many photos it has. */
@Composable
fun GalleryTile(gallery: Gallery, onClick: () -> Unit, modifier: Modifier = Modifier, width: Dp? = 150.dp) {
    val corner = RoundedCornerShape(AppLayouts.current.corner)
    val who = gallery.performers.filter { !it.isMale }.take(2).joinToString(", ") { it.name }
    Column((if (width != null) modifier.width(width) else modifier.fillMaxWidth()).clickable(onClick = onClick)) {
        Box(
            Modifier
                .fillMaxWidth()
                .aspectRatio(4f / 5f)
                .layoutFrame()
                .clip(corner)
                .background(Brand.Surface)
                .border(1.dp, Brand.Outline, corner),
        ) {
            Icon(
                Icons.Rounded.PhotoLibrary,
                null,
                tint = Brand.TextMuted,
                modifier = Modifier.align(Alignment.Center).size(36.dp),
            )
            gallery.paths.cover?.let {
                AsyncImage(model = it, contentDescription = gallery.name, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
            }
            Text(
                "▦ ${gallery.imageCount}",
                color = Color.White,
                style = MaterialTheme.typography.labelMedium,
                fontWeight = FontWeight.Bold,
                modifier = Modifier
                    .align(Alignment.BottomEnd)
                    .padding(6.dp)
                    .clip(RoundedCornerShape(4.dp))
                    .background(Color.Black.copy(alpha = 0.7f))
                    .padding(horizontal = 6.dp, vertical = 2.dp),
            )
        }
        Spacer(Modifier.height(6.dp))
        Text(gallery.name, style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
        val sub = listOf(who, gallery.studio?.name.orEmpty()).filter { it.isNotBlank() }.joinToString(" · ")
        if (sub.isNotBlank()) {
            Text(sub, style = MaterialTheme.typography.bodySmall, color = Brand.TextMuted, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

// ---------------------------------------------------------------- lists

/** Every movie, for the Browse tab and the storefront's Movies page. */
@Composable
fun MovieGrid(sort: SortState, q: String) {
    val nav = LocalNav.current
    val state = rememberPaged(q, sort) { page -> app.repo.findMovies(sort, page, 40, q) }
    PagedGrid(state, key = { it.id }, minCell = 118.dp, empty = "No movies yet") { m ->
        MovieTile(m, onClick = { nav.movie(m.id) }, width = null)
    }
}

/** Every gallery, for the Browse tab and the storefront's Photos page. */
@Composable
fun GalleryGrid(sort: SortState, q: String) {
    val nav = LocalNav.current
    val state = rememberPaged(q, sort) { page -> app.repo.findGalleries(sort, page, 40, q) }
    PagedGrid(state, key = { it.id }, minCell = 150.dp, empty = "No photos yet") { g ->
        GalleryTile(g, onClick = { nav.gallery(g.id) }, width = null)
    }
}

@Composable
private fun TitleBar(title: String) {
    val nav = LocalNav.current
    Row(
        Modifier.fillMaxWidth().statusBarsPadding().padding(horizontal = 4.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        IconButton(onClick = { nav.back() }) { Icon(Icons.AutoMirrored.Rounded.ArrowBack, "Back") }
        Text(title, style = MaterialTheme.typography.titleLarge, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}

/** The Movies page: newest first, or by most scenes or name. */
@Composable
fun MoviesScreen() {
    var sort by remember { mutableStateOf(SortState(Sorts.movies.first())) }
    Column(Modifier.fillMaxSize()) {
        TitleBar("Movies")
        ChipRow {
            Sorts.movies.take(3).forEach { o -> Chip(o.label, selected = sort.option == o) { sort = SortState(o) } }
        }
        MovieGrid(sort, "")
    }
}

/** The Photos page: galleries, or every photo. */
@Composable
fun PhotosScreen() {
    var all by rememberSaveable { mutableStateOf(false) }
    var sort by remember { mutableStateOf(SortState(Sorts.galleries.first())) }
    Column(Modifier.fillMaxSize()) {
        TitleBar("Photos")
        ChipRow {
            Chip("Galleries", selected = !all) { all = false }
            Chip("All photos", selected = all) { all = true }
            if (!all) {
                Spacer(Modifier.width(10.dp))
                Sorts.galleries.take(3).forEach { o -> Chip(o.label, selected = sort.option == o) { sort = SortState(o) } }
            }
        }
        if (all) PhotoWall(galleryId = null) else GalleryGrid(sort, "")
    }
}

// ---------------------------------------------------------------- a gallery

@Composable
fun GalleryScreen(id: String) {
    val nav = LocalNav.current
    val g = rememberLoad(id) { app.repo.gallery(id) }.value
    PhotoWall(galleryId = id) {
        Column {
            TitleBar(g?.name ?: "")
            if (g != null) {
                val meta = listOfNotNull(g.studio?.name, g.date, "${g.imageCount} photos", g.photographer?.let { "Photos by $it" })
                Text(
                    meta.joinToString(" · "),
                    color = Brand.TextMuted,
                    style = MaterialTheme.typography.bodyMedium,
                    modifier = Modifier.padding(horizontal = 16.dp),
                )
                if (!g.details.isNullOrBlank()) {
                    Text(
                        g.details,
                        style = MaterialTheme.typography.bodySmall,
                        color = Brand.Text.copy(alpha = 0.8f),
                        maxLines = 4,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp),
                    )
                }
                if (g.performers.isNotEmpty()) {
                    LazyRow(
                        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        items(g.performers, key = { it.id }) { p ->
                            PerformerBubble(p, onClick = { nav.performer(p.id) }, size = 64.dp)
                        }
                    }
                }
                if (g.scenes.isNotEmpty()) {
                    GlassButton(
                        "Watch the scene",
                        onClick = { nav.scene(g.scenes.first().id) },
                        icon = Icons.Rounded.PlayArrow,
                        height = 40.dp,
                        modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp),
                    )
                }
            }
            Spacer(Modifier.height(8.dp))
        }
    }
}

/**
 * Photos in rows of two or more columns that keep their shapes; a tap
 * opens them full screen. Without a gallery: every photo, newest first.
 */
@Composable
fun PhotoWall(galleryId: String?, header: (@Composable () -> Unit)? = null) {
    val state = rememberPaged(galleryId) { page -> app.repo.photos(galleryId, page, 60) }
    var open by remember { mutableStateOf<Int?>(null) }
    val grid = rememberLazyStaggeredGridState()

    LaunchedEffect(grid, state) {
        snapshotFlow {
            val last = grid.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: 0
            val total = grid.layoutInfo.totalItemsCount
            (last >= total - 12) to total
        }.distinctUntilChanged().collect { (nearEnd, _) -> if (nearEnd) state.loadMore() }
    }

    LazyVerticalStaggeredGrid(
        columns = StaggeredGridCells.Adaptive(120.dp),
        state = grid,
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 8.dp, end = 8.dp, bottom = 24.dp),
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalItemSpacing = 6.dp,
    ) {
        if (header != null) {
            item(key = "header", span = StaggeredGridItemSpan.FullLine) { header() }
        }
        itemsIndexed(state.items, key = { _, p -> p.id }) { i, p ->
            AsyncImage(
                model = p.paths.thumbnail,
                contentDescription = p.title,
                contentScale = ContentScale.Crop,
                modifier = Modifier
                    .fillMaxWidth()
                    .aspectRatio(p.ratio.coerceIn(0.4f, 2.5f))
                    .clip(RoundedCornerShape(6.dp))
                    .background(Brand.Surface)
                    .clickable { open = i },
            )
        }
        item(key = "footer", span = StaggeredGridItemSpan.FullLine) {
            Box(Modifier.fillMaxWidth().padding(16.dp), contentAlignment = Alignment.Center) {
                when {
                    state.loading -> CircularProgressIndicator(color = Brand.Pink, modifier = Modifier.size(28.dp))
                    state.end && state.items.isEmpty() -> Text("No photos yet", color = Brand.TextMuted)
                }
            }
        }
    }

    open?.let { start -> PhotoViewer(state, start, onClose = { open = null }) }
}

/** Full screen photos: swipe between them, pinch or double-tap to zoom. */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun PhotoViewer(state: PagedState<Photo>, start: Int, onClose: () -> Unit) {
    Dialog(onDismissRequest = onClose, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        val pager = rememberPagerState(initialPage = start) { state.items.size }
        // near the end of what is loaded: load more
        LaunchedEffect(pager.currentPage) {
            if (pager.currentPage >= state.items.size - 5) state.loadMore()
        }
        Box(Modifier.fillMaxSize().background(Color.Black)) {
            HorizontalPager(state = pager, modifier = Modifier.fillMaxSize(), key = { state.items.getOrNull(it)?.id ?: it }) { i ->
                val p = state.items.getOrNull(i) ?: return@HorizontalPager
                ZoomableImage(p, active = pager.currentPage == i)
            }
            Row(
                Modifier.fillMaxWidth().statusBarsPadding().padding(8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    "${pager.currentPage + 1} / ${state.items.size}",
                    color = Color.White,
                    style = MaterialTheme.typography.labelLarge,
                    modifier = Modifier
                        .clip(RoundedCornerShape(50))
                        .background(Color.Black.copy(alpha = 0.5f))
                        .padding(horizontal = 12.dp, vertical = 6.dp),
                )
                Spacer(Modifier.weight(1f))
                IconButton(onClick = onClose) {
                    Icon(Icons.Rounded.Close, "Close", tint = Color.White)
                }
            }
        }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun ZoomableImage(p: Photo, active: Boolean) {
    var scale by remember { mutableFloatStateOf(1f) }
    var offsetX by remember { mutableFloatStateOf(0f) }
    var offsetY by remember { mutableFloatStateOf(0f) }
    // back to normal size when swiped away
    LaunchedEffect(active) {
        if (!active) {
            scale = 1f; offsetX = 0f; offsetY = 0f
        }
    }
    val transform = rememberTransformableState { zoom, pan, _ ->
        scale = (scale * zoom).coerceIn(1f, 5f)
        if (scale > 1f) {
            offsetX += pan.x
            offsetY += pan.y
        } else {
            offsetX = 0f; offsetY = 0f
        }
    }
    Box(
        Modifier
            .fillMaxSize()
            .pointerInput(Unit) {
                detectTapGestures(onDoubleTap = {
                    if (scale > 1f) {
                        scale = 1f; offsetX = 0f; offsetY = 0f
                    } else {
                        scale = 2.5f
                    }
                })
            }
            // only zoomed photos take drags, so swiping still changes photo
            .transformable(transform, canPan = { scale > 1f }),
        contentAlignment = Alignment.Center,
    ) {
        AsyncImage(
            model = p.paths.image ?: p.paths.thumbnail,
            contentDescription = p.title,
            contentScale = ContentScale.Fit,
            modifier = Modifier
                .fillMaxSize()
                .graphicsLayer {
                    scaleX = scale
                    scaleY = scale
                    translationX = offsetX
                    translationY = offsetY
                },
        )
    }
}

// ---------------------------------------------------------------- rows on other pages

/** A row of galleries, eg on a performer's page; nothing when there are none. */
@Composable
fun GalleriesRow(title: String, filter: kotlinx.serialization.json.JsonObject) {
    val nav = LocalNav.current
    val list = rememberLoad(filter) {
        app.repo.findGalleries(SortState(Sorts.galleries[1]), 1, 16, null, filter).items
    }.value.orEmpty()
    if (list.isEmpty()) return
    SectionHeader(title)
    LazyRow(contentPadding = PaddingValues(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        items(list, key = { it.id }) { g -> GalleryTile(g, onClick = { nav.gallery(g.id) }) }
    }
}

/** The big heading of a movie's page. */
@Composable
fun MovieHeader(m: Movie?) {
    val nav = LocalNav.current
    Box(Modifier.fillMaxWidth()) {
        if (m?.hasCover == true) {
            AsyncImage(
                model = m.cover,
                contentDescription = null,
                contentScale = ContentScale.Crop,
                modifier = Modifier.matchParentSize().graphicsLayer { alpha = 0.25f },
            )
        }
        Box(
            Modifier.matchParentSize().background(
                Brush.verticalGradient(listOf(Brand.Background.copy(alpha = 0.4f), Brand.Background))
            )
        )
        Column(Modifier.fillMaxWidth()) {
            IconButton(onClick = { nav.back() }, modifier = Modifier.statusBarsPadding().padding(4.dp)) {
                Icon(Icons.AutoMirrored.Rounded.ArrowBack, "Back", tint = Color.White)
            }
            Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp), verticalAlignment = Alignment.Bottom) {
                Box(
                    Modifier
                        .width(120.dp)
                        .aspectRatio(2f / 3f)
                        .clip(RoundedCornerShape(12.dp))
                        .background(Brand.SurfaceHigh),
                    contentAlignment = Alignment.Center,
                ) {
                    if (m?.hasCover == true) {
                        AsyncImage(model = m.cover, contentDescription = m.name, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
                    }
                }
                Spacer(Modifier.width(14.dp))
                Column(Modifier.weight(1f)) {
                    m?.studio?.let { st ->
                        Text(
                            st.name.uppercase(),
                            color = Brand.Pink,
                            style = MaterialTheme.typography.labelMedium,
                            fontWeight = FontWeight.Bold,
                            modifier = Modifier.clickable { nav.studio(st.id) },
                        )
                    }
                    GradientText(m?.name ?: "", fontSize = 22.sp, maxLines = 3)
                    val dur = m?.duration?.takeIf { it > 0 }?.let { "${it / 3600}h ${(it % 3600) / 60}m" }
                    Text(
                        listOfNotNull(m?.date, dur, m?.let { "${it.sceneCount} scenes" }).joinToString(" · "),
                        color = Brand.TextMuted,
                        style = MaterialTheme.typography.bodySmall,
                    )
                    m?.director?.takeIf { it.isNotBlank() }?.let {
                        Text("Directed by $it", color = Brand.TextMuted, style = MaterialTheme.typography.bodySmall)
                    }
                }
            }
            m?.synopsis?.takeIf { it.isNotBlank() }?.let {
                var expanded by remember { mutableStateOf(false) }
                Text(
                    it,
                    style = MaterialTheme.typography.bodySmall,
                    color = Brand.Text.copy(alpha = 0.85f),
                    maxLines = if (expanded) Int.MAX_VALUE else 4,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(16.dp).clickable { expanded = !expanded },
                )
            } ?: Spacer(Modifier.height(12.dp))
        }
    }
}
