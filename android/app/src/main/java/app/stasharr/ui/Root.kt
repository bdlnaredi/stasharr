package app.stasharr.ui

import app.stasharr.update.AppUpdate
import app.stasharr.ui.components.UpdateDialog
import app.stasharr.alerts.FavoriteAlertsState
import app.stasharr.ui.screens.AdminScreen
import app.stasharr.ui.screens.AlertsScreen
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import android.content.Context
import android.net.Uri
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.PlaylistPlay
import androidx.compose.material.icons.rounded.Home
import androidx.compose.material.icons.rounded.Person
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.SmartDisplay
import androidx.compose.material3.Icon
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.navigation.NavGraph.Companion.findStartDestination
import androidx.navigation.NavHostController
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import app.stasharr.app
import app.stasharr.player.PlayerActivity
import app.stasharr.ui.components.AppActions
import app.stasharr.ui.components.LocalAppActions
import app.stasharr.ui.components.LocalOpenDownloads
import app.stasharr.ui.components.rememberLoad
import app.stasharr.ui.screens.BrowseScreen
import app.stasharr.ui.screens.DownloadsScreen
import app.stasharr.ui.screens.HomeScreen
import app.stasharr.ui.screens.TvScreen
import app.stasharr.ui.screens.SupercutScreen
import app.stasharr.ui.screens.LoginScreen
import app.stasharr.ui.screens.PerformerScreen
import app.stasharr.ui.screens.PlaylistScreen
import app.stasharr.ui.screens.PlaylistsScreen
import app.stasharr.ui.screens.ProfileScreen
import app.stasharr.ui.screens.ReelsScreen
import app.stasharr.ui.screens.SceneListKind
import app.stasharr.ui.screens.SceneListScreen
import app.stasharr.ui.screens.SceneScreen
import app.stasharr.ui.screens.StudioScreen
import app.stasharr.ui.screens.TagScreen
import app.stasharr.ui.screens.GalleryScreen
import app.stasharr.ui.screens.MovieScreen
import app.stasharr.ui.screens.MoviesScreen
import app.stasharr.ui.screens.PhotosScreen
import app.stasharr.ui.theme.Brand
import app.stasharr.player.AutoPreview
import app.stasharr.ui.store.AgeGate
import app.stasharr.ui.store.StoreHome
import app.stasharr.ui.store.StoreModel
import app.stasharr.ui.store.StoreCategories
import app.stasharr.ui.store.StoreChannels
import app.stasharr.ui.store.StoreModels
import app.stasharr.ui.store.StoreMyList
import app.stasharr.ui.store.StoreScenes
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.Star
import androidx.compose.material.icons.rounded.VideoLibrary

/** Moves between screens. */
class Navigator(private val nav: NavHostController, private val context: Context) {
    fun scene(id: String) = nav.navigate("scene/$id")
    fun performer(id: String) = nav.navigate(if (SiteMode.storefront) "model/$id" else "performer/$id")
    fun studio(id: String) = nav.navigate("studio/$id")
    fun tag(id: String, name: String) = nav.navigate("tag/$id/${Uri.encode(name)}")
    fun playlist(id: String) = nav.navigate("playlist/$id")
    fun list(kind: SceneListKind) = nav.navigate("list/${kind.name}")
    fun downloads() = nav.navigate("downloads")
    fun alerts() = nav.navigate("alerts")
    fun categories() = nav.navigate("categories")
    fun channels() = nav.navigate("channels")
    fun movie(id: String) = nav.navigate("movie/$id")
    fun movies() = nav.navigate("movies")
    fun tv() = nav.navigate("tv")
    fun supercut(id: String, name: String) = nav.navigate("supercut/$id?name=${android.net.Uri.encode(name)}")
    fun gallery(id: String) = nav.navigate("gallery/$id")
    fun photos() = nav.navigate("photos")
    fun admin() = nav.navigate("admin")
    fun back() = nav.popBackStack()

    /** Opens a website address such as /site/model/12 in the app. */
    fun siteLink(link: String) {
        val l = link.trim()
        if (l.startsWith("http://") || l.startsWith("https://")) {
            runCatching { context.startActivity(android.content.Intent(android.content.Intent.ACTION_VIEW, Uri.parse(l))) }
            return
        }
        val parts = l.substringBefore('?').trim('/').split('/')
        if (parts.firstOrNull() != "site") return
        val id = parts.getOrNull(2).orEmpty()
        when (parts.getOrNull(1)) {
            "scene" -> if (id.isNotBlank()) scene(id)
            "model" -> if (id.isNotBlank()) performer(id)
            "studio" -> if (id.isNotBlank()) studio(id)
            "category" -> if (id.isNotBlank()) tag(id, "")
            "movie" -> if (id.isNotBlank()) movie(id)
            "gallery" -> if (id.isNotBlank()) gallery(id)
            "movies" -> movies()
            "photos" -> photos()
            "scenes", "search", "categories", "channels" -> tab("scenes")
            "models" -> tab("models")
            "reels" -> tab("reels")
            "my-list" -> tab("mylist")
        }
    }

    fun tab(route: String) = nav.navigate(route) {
        popUpTo(nav.graph.findStartDestination().id) { saveState = true }
        launchSingleTop = true
        restoreState = true
    }

    /** Plays a scene full screen. queue plays on after it. */
    fun play(id: String, startAt: Double = 0.0, queue: List<String> = emptyList()) {
        context.startActivity(PlayerActivity.intent(context, id, startAt, queue))
    }
}

val LocalNav = staticCompositionLocalOf<Navigator> { error("no navigator") }

@Composable
fun StasharrRoot() {
    var signedIn by remember { mutableStateOf(app.session.isSetUp && !app.session.loggedOut) }
    val actions = remember {
        AppActions(signOut = {
            SiteMode.clear(app)
            val server = app.session.serverUrl
            app.session.clear()
            app.session.serverUrl = server
            app.session.loggedOut = true
            signedIn = false
        })
    }
    CompositionLocalProvider(LocalAppActions provides actions) {
        if (!signedIn) {
            LoginScreen(onDone = {
                app.session.loggedOut = false
                signedIn = true
            })
        } else {
            MainScaffold()
        }
    }
}

private data class Tab(val route: String, val label: String, val icon: ImageVector)

@Composable
private fun MainScaffold() {
    val nav = rememberNavController()
    val context = LocalContext.current
    val navigator = remember(nav) { Navigator(nav, context) }
    val me = rememberLoad(Unit) { app.repo.me() }
    // the site's look, for users the site front end is set up for
    androidx.compose.runtime.LaunchedEffect(Unit) {
        runCatching { app.repo.siteLook() }.onSuccess { SiteMode.apply(context, it) }
    }
    val canViewReels = me.value?.canViewReels ?: true
    val store = SiteMode.storefront

    val tabs = buildList {
        if (store) {
            add(Tab("home", "Home", Icons.Rounded.Home))
            add(Tab("scenes", "Scenes", Icons.Rounded.VideoLibrary))
            add(Tab("models", if (SiteMode.look?.femaleOnly != false) "Pornstars" else "Models", Icons.Rounded.Star))
            if (canViewReels) add(Tab("reels", "Reels", Icons.Rounded.SmartDisplay))
            add(Tab("mylist", "My list", Icons.Rounded.Favorite))
        } else {
            add(Tab("home", "Home", Icons.Rounded.Home))
            add(Tab("browse", "Browse", Icons.Rounded.Search))
            if (canViewReels) add(Tab("reels", "Reels", Icons.Rounded.SmartDisplay))
            add(Tab("playlists", "Playlists", Icons.AutoMirrored.Rounded.PlaylistPlay))
            add(Tab("profile", "You", Icons.Rounded.Person))
        }
    }

    // the age check, when the admin turned it on
    if (store && SiteMode.look?.ageGate == true && !SiteMode.adultOk) {
        AgeGate(onEnter = { SiteMode.confirmAdult(context) })
        return
    }

    val backStack by nav.currentBackStackEntryAsState()
    val current = backStack?.destination?.route

    // alerts for new scenes from favourites: the badge count, a scene a
    // notification asked to open, and asking once to allow notifications
    androidx.compose.runtime.LaunchedEffect(Unit) {
        while (true) {
            FavoriteAlertsState.refresh(app)
            kotlinx.coroutines.delay(10 * 60 * 1000L)
        }
    }
    val opening = FavoriteAlertsState.openScene
    androidx.compose.runtime.LaunchedEffect(opening) {
        if (opening != null) {
            navigator.scene(opening)
            FavoriteAlertsState.openScene = null
        }
    }
    val askNotify = androidx.activity.compose.rememberLauncherForActivityResult(
        androidx.activity.result.contract.ActivityResultContracts.RequestPermission()
    ) { }
    androidx.compose.runtime.LaunchedEffect(Unit) {
        val prefs = context.getSharedPreferences("alerts", Context.MODE_PRIVATE)
        if (android.os.Build.VERSION.SDK_INT >= 33 && !FavoriteAlertsState.canPost(context) && !prefs.getBoolean("asked", false)) {
            prefs.edit().putBoolean("asked", true).apply()
            askNotify.launch(android.Manifest.permission.POST_NOTIFICATIONS)
        }
    }
    val alertsTab = if (store) "mylist" else "profile"

    // a newer app from GitHub: checked on opening, at most every 12 hours
    androidx.compose.runtime.LaunchedEffect(Unit) { AppUpdate.check(context, auto = true) }
    UpdateDialog()

    AutoPreview.Controller()
    CompositionLocalProvider(LocalNav provides navigator, LocalOpenDownloads provides { navigator.downloads() }) {
        Scaffold(
            containerColor = Brand.Background,
            contentWindowInsets = WindowInsets(0),
            bottomBar = {
                if (!Tv.isTv) NavigationBar(containerColor = Brand.Background.copy(alpha = 0.97f), tonalElevation = 0.dp) {
                    tabs.forEach { t ->
                        val selected = current == t.route
                        NavigationBarItem(
                            selected = selected,
                            onClick = { navigator.tab(t.route) },
                            icon = {
                                val n = FavoriteAlertsState.count
                                if (t.route == alertsTab && n > 0) {
                                    BadgedBox(badge = { Badge(containerColor = Brand.Pink) { Text(if (n > 9) "9+" else "$n") } }) {
                                        Icon(t.icon, contentDescription = t.label)
                                    }
                                } else {
                                    Icon(t.icon, contentDescription = t.label)
                                }
                            },
                            label = { Text(t.label) },
                            colors = NavigationBarItemDefaults.colors(
                                selectedIconColor = Color.White,
                                selectedTextColor = Color.White,
                                indicatorColor = Brand.Pink.copy(alpha = 0.85f),
                                unselectedIconColor = Brand.TextMuted,
                                unselectedTextColor = Brand.TextMuted,
                            ),
                        )
                    }
                }
            },
        ) { inner ->
            androidx.compose.foundation.layout.Row(Modifier.fillMaxSize()) {
            // on a TV the sections are down the left side, for the remote
            if (Tv.isTv) {
                androidx.compose.material3.NavigationRail(containerColor = Brand.Background) {
                    androidx.compose.foundation.layout.Spacer(Modifier.padding(top = 12.dp))
                    tabs.forEach { t ->
                        androidx.compose.material3.NavigationRailItem(
                            selected = current == t.route,
                            onClick = { navigator.tab(t.route) },
                            icon = { Icon(t.icon, contentDescription = t.label) },
                            label = { Text(t.label) },
                            colors = androidx.compose.material3.NavigationRailItemDefaults.colors(
                                selectedIconColor = Color.White,
                                selectedTextColor = Color.White,
                                indicatorColor = Brand.Pink.copy(alpha = 0.85f),
                                unselectedIconColor = Brand.TextMuted,
                                unselectedTextColor = Brand.TextMuted,
                            ),
                        )
                    }
                    if (tabs.none { it.route == "profile" }) {
                        androidx.compose.material3.NavigationRailItem(
                            selected = current == "profile",
                            onClick = { navigator.tab("profile") },
                            icon = { Icon(Icons.Rounded.Person, contentDescription = "You") },
                            label = { Text("You") },
                        )
                    }
                }
            }
            Box(Modifier.weight(1f).fillMaxSize().padding(bottom = inner.calculateBottomPadding())) {
                NavHost(
                    navController = nav,
                    startDestination = "home",
                    enterTransition = { fadeIn() },
                    exitTransition = { fadeOut() },
                ) {
                    composable("home") { if (store) StoreHome() else HomeScreen() }
                    composable("scenes") { StoreScenes() }
                    composable("models") { StoreModels() }
                    composable("mylist") { StoreMyList() }
                    composable("model/{id}") { StoreModel(it.arguments?.getString("id").orEmpty()) }
                    composable("browse") { BrowseScreen() }
                    composable("reels") { ReelsScreen() }
                    composable("playlists") { PlaylistsScreen() }
                    composable("profile") { ProfileScreen(me.value) }
                    composable("scene/{id}") { SceneScreen(it.arguments?.getString("id").orEmpty()) }
                    composable("performer/{id}") { PerformerScreen(it.arguments?.getString("id").orEmpty()) }
                    composable("studio/{id}") { StudioScreen(it.arguments?.getString("id").orEmpty()) }
                    composable("tag/{id}/{name}") {
                        TagScreen(it.arguments?.getString("id").orEmpty(), it.arguments?.getString("name").orEmpty())
                    }
                    composable("downloads") { DownloadsScreen() }
                    composable("alerts") { AlertsScreen() }
                    composable("categories") { StoreCategories() }
                    composable("channels") { StoreChannels() }
                    composable("movies") { MoviesScreen() }
                    composable("tv") { TvScreen() }
                    composable("supercut/{id}?name={name}") {
                        SupercutScreen(it.arguments?.getString("id").orEmpty(), it.arguments?.getString("name").orEmpty())
                    }
                    composable("photos") { PhotosScreen() }
                    composable("movie/{id}") { MovieScreen(it.arguments?.getString("id").orEmpty()) }
                    composable("gallery/{id}") { GalleryScreen(it.arguments?.getString("id").orEmpty()) }
                    composable("admin") { AdminScreen() }
                    composable("playlist/{id}") { PlaylistScreen(it.arguments?.getString("id").orEmpty()) }
                    composable("list/{kind}") {
                        val kind = runCatching { SceneListKind.valueOf(it.arguments?.getString("kind").orEmpty()) }
                            .getOrDefault(SceneListKind.Recent)
                        SceneListScreen(kind)
                    }
                }
            }
            }
        }
    }
}
