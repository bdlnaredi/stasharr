# Changelog

What changed in Stasharr, newest first. Server versions are the `v…` tags
of the Docker image `ghcr.io/bdlnaredi/stasharr`; Android versions are the
`android-v…` releases. Everything that is not listed here works as in
[Stash](https://github.com/stashapp/stash).

## Next release (not tagged yet)

### Best of: performer supercuts
- Every performer page (on the website, in the admin pages and in the
  Android app) has a **Best of** button: the best moments of all their
  scenes, played one after another, straight away. Nothing is copied or
  converted to play it.
- Moments come from the scenes' markers; a scene without markers gives the
  part its reels were made from. Better scenes (rating, O count, plays)
  come first, and the scenes take turns, at most three moments each.
  Choose 5, 10, 20 or 30 minutes.
- Skip between moments, see which scene each one is from, and open the
  scene right at that moment.
- **Make a video** turns the best of into one MP4 to download (720p, with
  short sound fades at the joins), made in the background and kept for a
  day; it needs downloads allowed for the account. Admins can also add it
  as a TV channel with one click.
- Everyone gets only the scenes their tier allows.

### Featured banner
- Site settings has a new **Featured scenes** setting: how many scenes the
  featured banner goes through (1 to 30, 10 by default; it was 6).
- Each featured scene now stays until its whole preview has played, then
  the next one comes on, in every layout. A scene without a preview (or
  one whose preview can't play) stays 8 seconds. Pointing at the banner
  keeps the current scene and plays its preview again.
- Orbit: the ring is much wider on computers, holds all the featured
  scenes, and turns on one fixed path: the scenes going round the back are
  seen from behind, mirrored, like a real carousel.

### New website layout: Orbit
- The featured scenes stand round a slowly turning 3D ring at the top of
  the home page. The scene at the front plays its live preview, with its
  title and details below; the others go round behind it showing their
  pictures, always facing you.
- It turns on its own every few seconds and stops while you point at it.
  Drag or swipe it, use the arrows or the arrow keys, or click a scene to
  bring it to the front; click the front one to open it.
- Choose it in Site settings like the other layouts (viewers can pick it
  too, where allowed). The Android app shows its cover-flow for Orbit.

### Download all of a studio's previews
- A new download button next to a studio's name packs the generated
  previews of all its scenes into one ZIP: thumbnail sheets, video
  previews (MP4), GIFs and animated previews (WebP), each in its own
  folder, named after the scenes. Tick what you want and whether to
  include sub-studios.
- It is packed in the background (it shows in Tasks), so a big studio
  doesn't hold up the page; GIFs not made yet are made as it goes. When it
  is ready, a Download ZIP button appears, and the ZIP is kept for a day.
- Scenes whose previews haven't been generated yet are listed in a file in
  the ZIP. Only accounts whose tier allows downloads see the button, and
  each account gets only the scenes it may see.

### Fix
- Downloading a scene's previews failed with "Could not download (405)":
  the server refused the check made before each download. It answers it
  now, and the button downloads anyway if a proxy refuses the check.

### Download a scene's previews
- A new download button on the scene page (next to the playlist buttons)
  downloads the scene's generated files: the video preview (MP4), the
  preview as a GIF, the animated preview (WebP), the thumbnail sheet and
  the cover. Files are named after the scene.
- The GIF is made from the video preview the first time it is asked for
  (480 pixels wide, 12 frames a second) and kept until the preview is made
  again.
- Only accounts whose tier allows downloads see the button. If a file has
  not been generated yet, it says so instead of downloading.

### TV
- New **TV** page on the website (in the menu) and in the Android app
  (on the home screen and the You page): endless channels that are on
  whether anyone watches. Tune in and it plays from wherever the channel
  is now, then keeps going, like real TV. The order is shuffled each day.
- Built-in channels: Everything, Best moments (short clips around
  markers), New this month, and My favourites (scenes with each viewer's
  favourite models). Admins add their own with **Manage channels**: whole
  scenes or moments, from any tags, performers, studios and movies, with
  how long each moment plays.
- A channel guide shows what each channel is showing, with a progress bar
  and the time left. Change channel with the ▲ ▼ buttons, the arrow keys
  or, on the phone, a swipe up or down on the picture. "Open scene" plays
  the scene from where TV was.
- Everyone sees only what their tier allows; channels with nothing for a
  viewer are left out. Videos the browser or phone cannot play are
  converted on the fly. Parts of longer files play only their part.
### Find the scenes in a long video
- In a video's **Parts** tab, **Find the scenes for me** looks through it
  and fills in where each scene starts and ends. It reads only the key
  frames and the sound, so even a long movie takes a minute or two.
- It looks for a change of picture (room, lighting, people) that stands out
  from the usual camera cuts, and for the black screens and silence that
  usually come between scenes. Breaks it is less sure of are marked
  "Maybe", so you know which to check. Nothing is made until you check them
  and press **Make parts**.

### Several scenes inside one file
- A long video (a compilation, or a full movie) can now be split into
  parts: open the scene, go to the new **Parts** tab, and mark where each
  scene starts and ends ("Now" takes the player's position, or make one
  part per marker). Each part becomes a scene of its own, with its own
  title, cover, preview, thumbnails, markers, rating and watch history.
  The parts share the original file: nothing is copied or converted.
- Parts can get the video's studio, performers, tags, date and movies
  (numbered in order), and the markers that fall inside them.
- A part plays only its own stretch on the website and in the Android app
  (casting starts at the part), and shows its own length everywhere. A part can be moved
  later, or made the whole video again. The whole video keeps its own scene.
- Offline downloads of a part are cut out of the file (in original quality
  without converting, where the format allows).
- Parts share their file's fingerprints, so they are kept out of
  fingerprint matching (identify, the daily metadata sync), out of
  fingerprint submissions to ThePornDB and StashDB, and out of the
  duplicate checker and duplicate clean-up. The renamer leaves a part's
  file alone, and deleting a part never deletes the file another scene
  uses. Reels, AI markers and frame search skip parts for now.

### Login page
- With "live previews" chosen for the login page, every tile on screen now
  plays its preview, not just one or two. Previews start as a tile slides
  into view and stop as it slides out, so the page stays light.
- The login page now picks scenes that have a preview made first, and only
  fills the remaining tiles with pictures.

### Website fix
- Scene previews play again when you point at a scene. They stopped with
  the move to Stash 0.32, whose newer React started the video before the
  preview was loaded into it.

### ThePornDB request limits
- ThePornDB now allows 120 requests a minute per account and 20 every 10
  seconds. Everything in Stasharr that talks to it (identify, auto-import,
  the metadata sync, movie search, the tagger) now shares one limit: 90 a
  minute, evenly spaced, so at most 15 in any 10 seconds, leaving room for
  other apps on the same account. You can set your own number in Settings →
  Metadata Providers → ThePornDB → Max requests per minute; it is never
  allowed above 110.
- When ThePornDB still answers "too many requests", Stasharr pauses all of
  its requests for as long as it asks (a minute if it doesn't say, longer
  if it keeps refusing) and then tries again, instead of failing.
- StashDB and other databases also get one shared limit each, from their
  own setting; before, every task kept its own count, so several running
  together could go over.

### Security and fixes
- Accounts whose tier limits what they see can no longer list every file
  and folder path in the library (the folder filter stays empty for them).
- Sign-in and invite limits behind a reverse proxy now count each
  visitor on their own, using the address the proxy saw. Addresses a
  visitor makes up in `X-Forwarded-For` are ignored, so the limits cannot
  be dodged and one visitor cannot lock everyone else out.
- Viewers can again add comments, count reel views, prepare offline
  downloads and clear new-scene alerts; the permission check had blocked
  them. Each still checks the account can see that scene.
- Stopping the metadata sync part way no longer marks the items it had
  not reached yet as done for a month.
- Android: the saved password and trusted-device token are now encrypted
  with a key in the Android Keystore (existing ones are encrypted on first
  start). Wrong app-lock PINs are remembered when the app is closed, so the
  wait after five wrong tries cannot be skipped.

### Metadata from ThePornDB and StashDB
- Every day Stasharr fills in missing metadata from ThePornDB first, then
  StashDB (Settings → Auto-import → Keep metadata filled in). Nothing you
  set is replaced, and lists (aliases, links, performers, tags) only gain
  entries. Each item is looked at again monthly, as both keep adding.
  - **Scenes**: identified again with each database on its own, so StashDB
    now fills what ThePornDB left empty (identify used to stop at the
    first database that matched).
  - **Performers and studios**: linked to a database only when it lists
    them in one of your matched scenes (a name alone is not enough), then
    missing details, photos, aliases and links filled in.
  - **Tags**: linked by their exact name; empty descriptions and aliases
    filled in. Never renamed or moved.
  - **Markers**: ThePornDB's markers added to scenes matched there,
    skipping ones you already have near the same time.
  - **Movies**: ThePornDB movies get their missing cover, date, director,
    description and studio, with their monthly scene listing check.
  - **Possible duplicates**: two performers, studios or tags linked to the
    same database entry are listed to merge or dismiss; nothing is merged
    on its own.
  - **Sync now** looks at everything again (in batches) right away.

### Stash 0.32
- Stasharr now has everything in Stash v0.32.0 (see "Stash v0.32.0" in
  the changelog list), including:
  - React 18 for the web interface
  - sorting scenes and images by file size uses all their files
  - the "From File" image button working in Firefox
  - queues skipping scenes that have no file
  - updated translations

### App lock (Android)
- Under You → **App lock**: the app asks for your fingerprint (or face) or
  a 4–8 digit PIN when it opens, and again after it was away for the time
  you choose (at once, 1, 5 or 15 minutes). Covers the player too.
- While on, Stasharr shows blank in recent apps and blocks screenshots and
  screen recording (can be turned off).
- The PIN is kept only on the phone, as a salted hash. After 5 wrong PINs
  you wait 30 seconds, doubling each time. Works with a TV remote.
- Forgot the PIN? The lock screen can sign you out; sign in again with
  your Stasharr password and set a new PIN.
- Fingerprint needs Android 9 or newer; older phones use the PIN.

### Photos
- The website has a **Photos** section: galleries (newest, most photos or
  A–Z), every photo, and a page for each gallery with its models, tags and
  a link to its scene. Photos open full screen: arrow keys or swipe to move
  between them. Model pages show their photos, and scene pages the photos
  from that scene.
- The Android app has photos too: a Photos tab in Browse, Photos on the
  storefront home, galleries on performer pages, and a full screen viewer
  (swipe between photos, pinch or double-tap to zoom).

### Movies in the Android app
- Browse has a Movies tab, the storefront home a Movies row, and each movie
  a page with its cover, details and scenes in the movie's order (Play all
  plays them in order). A scene shows "Part of" with the movie and which
  scene it is.
- Users whose tier limits what they can watch only see movies with at least
  one scene they may watch.

### Search
- Website search also finds movies, channels and galleries, in the quick
  results under the search box and on the results page.

### Faster video and better scrapers
- The Docker image has Intel and AMD video drivers. Pass `/dev/dri` to the
  container (on Unraid: Extra Parameters `--device=/dev/dri`) and turn on
  hardware acceleration under Settings → System → Transcoding, so
  converting video uses the graphics chip instead of the processor.
- The Docker image includes Chromium. Scrapers that need a real browser
  (`useCDP`, and the `useSurf` ones) now use it on their own, with no
  Chrome path to set.

### Stash updates
- New Stash releases come in automatically. Every Monday a GitHub workflow
  checks for one, copies Stash's changes onto a branch, runs the build,
  tests and lint, and when all pass merges it and builds the Docker image.
- When a change clashes with Stasharr's own, or a check fails, nothing is
  merged: a pull request or issue says what needs doing.
- The changelog page now keeps Stasharr's entry apart from Stash's list,
  so Stash's own changelog edits no longer clash.

### Movies
- Fewer wrong movies. A scene need not be part of any movie, a movie's
  listing need not show all its scenes, and a scene can be in several:
  - Sources are asked in this order, stopping at the first that is sure:
    1. ThePornDB: the scene's listing, then ThePornDB's movie search by
       the name in the title or file (confirmed by the movie's cast or
       studio)
    2. the studio's own page of the scene
    3. Adult DVD Empire: the scene's page there, then its movie search
       (needs the AdultEmpire scraper)
    4. then movies you have, other movie scrapers and names alone
  - Every movie that source names is linked, so a scene can get several
    movies (compilations).
  - Only firm evidence links on its own: ThePornDB listing the scene in
    the movie, the scraper of the scene's own page naming it, or a name in
    the title or file that matches a movie sharing the scene's studio or a
    performer (checked against the movie's cast for scraper finds).
  - Anything less is a **suggestion** to approve or reject under Settings
    → Auto-import → Movie suggestions, with the reason. A movie is never
    added from a name alone.
  - Automatic links can be undone there; a movie Stasharr added that is
    left with no scenes is deleted. Rejected and undone ones never come
    back.
  - Two movies with the same name from different studios are kept apart.
  - Scenes where nothing was found are tried after a week, a month and
    three months, then twice a year, as ThePornDB often adds a scene's
    movie months later (Find movies now tries them all again). Linked
    scenes are looked at twice a year for further movies.
  - ThePornDB often lists a movie without its scenes, or adds them late.
    A missing listing proves nothing, so the cast and studio still
    decide; but when a ThePornDB movie does list a scene of yours, that
    scene is linked. Each ThePornDB movie in the library is re-read once
    a month, and the scenes of yours it has since listed are linked.
  - Movies added from a name alone by the previous version are listed
    under Linked automatically, to check and undo.
- Finds many more movies:
  - Scenes without a ThePornDB ID or a link are looked up too.
  - The movie's name is read from the scene's title, file name or folder
    ("Big Movie 3 - Scene 2", "Big.Movie.3.2019.Scene.02.mp4", or a
    folder like "Big Movie 3 (2019)" holding several scenes), with the
    scene number. Folders named after a studio or performer are skipped.
  - That name is matched to a movie you already have, or searched with
    the movie scrapers you have installed that can search by name
    (AdultEmpire, Hotmovies, Dorcel Vision), which give the cover, date
    and studio.
  - Movies a scraper only named get their details from their own page.
  - Matching ignores case, punctuation, "The", "&"/"and" and
    "Vol."/"Volume", and checks aliases, so the same movie is not added
    twice.
  - Each daily run looks at up to 500 scenes.
  - Turn the name reading off under Settings → Auto-import → "Also use
    titles, file and folder names".
- The website now has movies: a **Movies** page in the menu (newest, most
  scenes or A–Z, with box covers), and a page for each movie with its
  cover, studio, date, length, director, description and its scenes in
  order. A scene's page shows the movie it is part of and which scene of
  it this is, and lists more scenes from the same movie.
- Scenes are now linked to the movie (group) they are part of. Identify
  never set it, so after auto-import identifies new scenes, Stasharr looks
  the movie up on ThePornDB and with the scrapers that read the scene's
  links (data18, Adult Empire and studio scrapers, for example). A movie
  already in the library is linked by name; a new one is added with its
  date, studio, director, description, links and cover.
- Scenes still without a movie are tried again every day at the
  maintenance hour, so scenes imported before this, or whose movie was
  added to the sources later, get linked too. A scene where nothing was
  found is retried after a week.
- Turn it on or off, or run it now, under Settings → Auto-import → Link
  scenes to their movie. It is on by default.

### Scrapers
- Script scrapers work again: the Docker image now has Python with the
  libraries community scrapers use (requests, lxml, cloudscraper,
  stashapp-tools and others). Without it scrapers such as Reptyle stopped
  with "error running scraper script".
- The few scrapers that asked to look like a Chrome browser (`useSurf`)
  now send a normal request with a Chrome user agent. The library that
  did this can no longer be downloaded, which stopped Stasharr from
  building. With the Chromium now in the image they use a real browser
  instead.

### Player
- The back 10 / forward 10 buttons beside the play button on the website
  player are back: Stasharr now draws its own, so they always show and
  skip 10 seconds. On touch screens the big buttons in the middle of the
  picture do the same.
- On the website, the player's previous / next and other icon buttons showed
  empty squares: the site's font was replacing the player's icon font. Fixed.

### Layouts in the Android app
- The storefront in the app now follows the site's layout too: Bento tiles,
  the Mosaic wall, Spotlight's big scene with a numbered top 10, Showcase's
  3D cover-flow, Immersive's full-screen scene, Editorial's magazine cover
  and "In this issue", Brutal's blocks and marquee, and Swipe's deck (drag
  right to like, left to skip).
- Scene lists, cards, headings and portraits change with it: masonry in
  Mosaic, numbered lists in Spotlight, serif and black-and-white in
  Editorial, outlined boxes that press in for Brutal, and more.
- **You → Layout** picks a layout for this phone only; "Site default" follows
  the site. It works on every account, admins included, even with the
  storefront off.

### Profiles, mini-player, discreet mode and monthly recap
- **Profiles**: up to 5 Netflix-style profiles under one account, each with
  its own history, likes, My list and recap. "Who's watching?" shows once per
  browser session; switch any time from the account menu. Profiles can have
  a PIN, and so can the main profile (do set one, or anyone on a profile can
  switch to it). Only the main profile adds, renames or deletes profiles.
  Profiles get the main account's tier and are never more than viewers.
- **Mini-player**: leave a scene while it plays and it keeps going in a small
  window you can drag to any corner; ⤢ goes back to the scene at the same
  moment. It can be turned off on the Account page.
- **Discreet mode** (Account page, this browser only): press Esc twice (or `)
  to jump to a harmless page you choose, with the site's tab left out of the
  back button; a plain tab title and icon; pictures blurred until pointed
  at; and a PIN to get back in after hiding or being away.
- **Monthly recap** (account menu): time watched, plays, days and streaks,
  your top pornstars, categories and channels, the most replayed scene, and
  when you watch. Watch time is counted from this update on.
- Viewers can now turn on two-step sign in and ask for another tier
  themselves; before, the site refused them.

### Site layouts
- The site can now look completely different, not just in colour. Pick a
  layout in **Settings → Site → Layout**; every layout works with every style.
  - **Classic**: the original. Menu across the top, big banner, rows.
  - **Bento**: a floating glass menu bar and a home page of mixed-size tiles
    (featured scene, trending #1, top rated, star of the week, categories,
    just added).
  - **Mosaic**: a wide search bar, sticky category chips and a masonry wall
    of scene and model cards that play when you point at them.
  - **Spotlight**: a split screen. The chosen scene plays big on the left
    while a numbered top-10 list (Trending, New, Top rated, Most viewed,
    Picked for you) scrolls on the right.
  - **Showcase**: a 3D cover-flow of the featured scenes over a soft glow of
    the picture; swipe or use the arrows.
  - **Immersive**: the featured scene fills the screen, the rows sit on a
    frosted sheet over it, and the menu is a floating dock at the bottom.
- The layouts change every page, not only the home page:
  - **Bento**: rounded cards with the words inside, model names on the
    photo, a wide tile in every row of categories, and the scene page's
    details, cast and tags in tiles.
  - **Mosaic**: scenes, models, categories and channels all become masonry
    walls that play when pointed at; the sort buttons stick to the top as chips.
  - **Spotlight**: scenes become a numbered list whose pictures play when
    pointed at; models and categories become ranked lists; the scene page
    keeps "You may also like" in a list beside it, and a model's photo stays
    on the left while her scenes scroll.
  - **Showcase**: cards lean towards the pointer with a shine, models get
    round photos with a glowing ring, and the scene page glows with the
    scene's colours like ambient light.
  - **Immersive**: frosted glass everywhere, a play button on the card you
    point at, wide cinematic category cards, and the scene's picture blurred
    behind the whole scene page.
- Three more layouts:
  - **Editorial**: a glossy magazine. A masthead with the menu under it, a
    cover story, "In this issue", features, serif headlines, categories as an
    index of names, articles with a drop capital, and black-and-white
    portraits that turn colour when pointed at.
  - **Brutal**: bold and loud. Thick borders, hard shadows, giant capitals,
    stickers and a scrolling marquee; cards jump when pointed at and press in
    when clicked.
  - **Swipe**: a deck of scenes on the home page. Drag right (or ♥) to like,
    left (or ✕) to skip, or use the arrow keys. Soft rounded cards everywhere
    and a floating Like / My list bar on every scene.
- **Preview** opens the site in a layout without changing it for anyone.
- Viewers can pick their own layout from their account menu on the site;
  **Site default** goes back to yours.

### Fixed
- Signing in failed after updating to v3.5 until the database was migrated,
  and the login page said the password was wrong. Sign in now works before
  the migration, so you can sign in and press Migrate.
- The login page shows the real problem when the server has one, instead of
  "wrong username or password".

## v3.5 (2026-11-17)

### Smoother streaming
- A new **Auto** stream for every scene lists all its sizes (240p up to the
  original), with segments that line up, so the player moves to a smaller
  size when the connection slows down and back up when it recovers,
  instead of stalling.
- **Android app:** Player → Playback → "Start scenes with": Original, **Auto
  on mobile data** (the new default: the original file on Wi-Fi, Auto on
  mobile data) or Always auto. Auto is also in the quality list. Auto needs
  the server to convert, which takes some processor.

### Recommendations by taste
- "Recommended for you" now also learns what each person likes to look at,
  not just which performers, tags and studios: scenes that look like the
  ones they played, rated or liked rank higher. It uses the search index
  made by the Stasharr Tagger (Settings → AI markers → Search by
  description), so it gets better as more scenes are indexed.

### Health page
- **Settings → Health:** free space on every disk Stasharr uses (library,
  generated files, database, backups), the last backup and Google Drive
  copy, auto-import, the tagger, notifications and tasks that failed, with
  a list of problems at the top.
- A notification (new event: Low disk space and other problems) when a disk
  has less free space than you set (20 GB by default) or under 5%, at most
  every 12 hours.

### Cleanup suggestions
- **Settings → Cleanup suggestions:** scenes not watched for 3, 6, 12 or 24
  months, never watched, or rated two stars or less, biggest first, with the
  total space they take. Pick scenes and remove them; with the trash bin on
  they go there first and can be restored.

### Invites and tier upgrades
- **Settings → Users → Invites:** make a link that lets someone create their
  own account, in the tier and role (viewer or editor) you choose, for a
  number of accounts and days. The link opens a sign-up form on the login
  page, and the new account is signed in straight away. You get a
  notification for each new account (new event: New accounts and upgrade
  requests).
- **Upgrade requests:** people pick another tier on their Account page
  (site and admin interface) with an optional note; you approve or decline
  under Settings → Users, and approving moves them to that tier.

### Safer sign in
- **Wrong passwords are limited:** after 5 wrong passwords or codes for an
  account from one address (or 20 from one address) in 15 minutes, sign in
  from there is refused for 15 minutes.
- **Two-step sign in:** on the Account page, scan a QR code with an
  authenticator app (Google Authenticator, Microsoft Authenticator, Aegis…)
  and sign in with its 6-digit code after the password. You get 8 one-time
  recovery codes. A device signed in with a code is remembered for 90 days;
  "Forget devices" signs them out of that. Admins can turn it off for
  someone who lost their phone (Settings → Users → Reset 2-step). Works on
  the login page and in the Android app.

### Shared playlists and Staff picks
- Every playlist can be **Only me**, **Everyone with an account**, or (for
  admins) a **Staff pick on the site**. Shared playlists show under
  "Shared by others" in Playlists, on the site's My list page and in the
  Android app; people only see the scenes their tier allows.
- **Staff picks** is a new home row for the site (on by default): one rail
  per playlist you put on the site, each with its own page.

## v3.4 (2026-11-12)

### Reels picked by AI
- With the Stasharr Tagger running, it picks each reel's moments: it looks
  at a frame every few seconds and scores how much is happening (your AI
  marker labels) and how good the picture is. Talking, title cards, dark or
  blurry shots and empty rooms score low, and each reel of a scene shows a
  different act where the scene has them. Loudness, motion and markers
  still help to choose between equally good moments.
- When AI markers look at a scene, its reels are remade with these moments,
  so reels improve as the tagger works through the library. **Remake all**
  under Auto-import → Reels redoes every reel now.
- Switch: **Let the AI tagger pick the moments** (Auto-import → Reels, and
  under Settings → AI markers → Generated features). Reels picked this way
  say "picked by AI".

### "New" means new
- The **New** badge on the site and in the app is only on scenes released
  in the last week (or, without a release date, added in the last week).
  Older videos that were just imported no longer show as new.
- The red Trans, Lesbian and Bi labels also show under scene titles on
  cards, on the site and in the app.

### More accurate AI markers
- **It learns from your reviews.** Every suggestion you keep or throw away
  is remembered for its label, and frames that look like ones you threw
  away score lower next time (higher for ones you kept). Throwing away
  wrong cumshots makes them rarer. The label list shows how many it learned
  from, and **Forget what it learned** starts over. Suggestions made before
  this update also teach it when the scene is in the search index.
- **Several descriptions per label**, split by `|`, are averaged, which
  describes a label far better than one sentence.
- **When** limits a label to the start or the end of a scene, and **Sure**
  asks for more confidence for one label.
- **Cumshot** now uses four descriptions, is only looked for in the last
  30% of a scene and needs 50% confidence. New helper labels (face and body
  close-ups, which were mistaken for cumshots most) soak up those frames.
  Saved label lists get the new wording unless the wording was changed.
- **Look at every scene again** re-checks the whole library with the new
  labels; suggestions waiting for review are replaced, markers already
  kept stay.
- Needs the updated tagger image (`ghcr.io/bdlnaredi/stasharr-tagger`);
  an older one still works without learning.

### Switches for generated features
- **Settings → AI markers → Generated features:** turn Reels, AI markers,
  Tag clips, Search by description and the scene ribbons on or off for the
  whole server. Off stops making new ones and hides them on the site, in
  the admin interface and in the Android app; what was made is kept.

### Trans, lesbian and bisexual ribbons
- Scene pictures get a deep red ribbon with gold edges and white lettering
  across the corner:
  **Trans** when a performer is trans or the scene has a tag like Trans,
  Transsexual, TS or Shemale; **Lesbian** for a Lesbian tag, or two or more
  women and no men (unless a tag says a man is there, such as Blowjob or
  FFM); **Bi** for a Bisexual tag. On the site, in the admin interface and
  in the Android app, with a matching label next to the title on scene
  pages.

### Android app: TV, auto-download, widgets and admin tools
- **Android TV:** the same app installs on Android TV and shows in the TV's
  app row. The sections are down the left side, whatever the remote is on
  gets a pink outline, and in the player OK pauses, left and right skip 10
  seconds (fast-forward and rewind buttons too), and up or down shows the
  controls; Back hides them.
- **Auto-download:** Downloads → "Download new scenes from favourites".
  New scenes with pornstars you follow download by themselves (checked
  about every 30 minutes), optionally only on Wi-Fi, in 480p, 720p, 1080p or
  the original file. Keep the newest 3, 5, 10 or 20; older automatic
  downloads are deleted. Downloads you start yourself are never touched.
- **Home screen widgets:** "Continue watching" and "New from favourites",
  with pictures; tap a scene to open it. They refresh after you watch
  something and with each check for new scenes.
- **Admin tools** (You → Admin tools, admins only):
  - AI markers: review the tagger's suggestions with a picture of each
    moment, play it, keep or throw away one or a whole scene.
  - Auto-import: whether it is running, the last check, Check now and
    Identify again, and the scenes that still have no studio or performers.
  - Tasks: what the server is doing, with progress, and Stop.
  - Statistics: plays, who is watching, most watched scenes, performers and
    tags, and storage, for 7, 30 or 90 days or a year.

## v3.3 (2026-11-09)

### Backups to Google Drive
- **Settings → Maintenance → Google Drive:** connect your own Google Drive
  and every daily backup is uploaded after it is made, into a folder called
  "Stasharr backups". Choose how many to keep there (older ones are
  deleted), upload the newest backup by hand, and copy a backup from Drive
  back to the server to restore it.
- Uses your own Google Cloud OAuth client ("TVs and Limited Input
  devices"); the settings page walks through making one. You sign in with
  a code on google.com/device, and Stasharr can only see the files it put
  on your Drive.

### Cast from the site
- The site's video player has a **Chromecast** button (in Chrome and Edge).
  Casting needs the site to be opened over HTTPS, for example through a
  reverse proxy; on plain http the browser hides the button. The admin
  interface keeps its own switch under Settings → Interface.

### Android app: categories and channels
- **Tag clips play in the app:** category tiles on the home screen, the
  Categories page and Browse → Tags now play their clips side by side
  (up to four at once) while they are on screen, instead of one at a time.
  Previews off under You shows the still picture only.
- **View all** on the Categories and Channels home rows opens a page with
  every category or channel, a search box and sort options: most scenes,
  name, recently added, most performers or latest scene, rating, and
  random.
### Android app tells you about updates
- The app checks GitHub for a newer version when it opens (at most every 12
  hours) and shows what's new; **Download** opens the new version in your
  browser, and you tap the download to install it over the old one (your
  login is kept). **Later** waits for the next version. **You → Check for
  updates** checks straight away.
- 1.0.44 installed updates by itself, which needs the permission to install
  apps; Play Protect flags unknown apps with that permission as harmful.
  From 1.0.45 the app no longer has it, and installing is done by Android
  from the download, as with the first install.
- Each Android release now says what's new.

## v3.2 (2026-11-09)

### Reels on or off
- **Settings → Auto-import → Reels** has a switch for the whole server. Off
  hides reels everywhere (the menu, scene pages, the site's Reels page and
  home row, the Android app's Reels tab) and stops making new ones. Reels
  already made are kept, so switching back on brings them back.

## v3.1 (2026-11-09)

### Settings list scrolls
- Settings: the list of sections on the left scrolls on its own when it is
  taller than the window, so everything down to Troubleshooting mode can
  be reached.

## v3.0 (2026-11-09)

### Menus fit on one line
- Admin menu bar: Audio, Playlists, Reels and Describe are under **More**
  on wide screens (phones and tablets still list them all), and on screens
  up to 1600 pixels wide the menu shows icons only, with the name when
  pointing at one.
- Site header: a tighter menu on laptops, and the ☰ menu below 1340 pixels,
  so it stays on one line in every language.

## v2.9 (2026-11-09)

### Android app
- **Comments in the app:** under every scene, and on reels through a new
  comment button that opens them over the reel while it keeps playing.
  Write, read and delete your own (admins can delete any).
### Statistics
- The **Statistics** page (chart icon) has a new part for admins: plays per
  day, most watched scenes, performers, tags and reels, who is watching
  (plays, last played, last signed in per account), recently played, scenes
  added per month, picture quality, and storage used by video files and by
  each generated folder. Pick 7 days, 30 days, 90 days or a year.
### New from your favourite pornstars
- **Alerts** when a pornstar you follow has a new scene: a bell with the
  number of new scenes in the site's header, and a list of them; opening it
  marks them seen. For the owner account, performers marked favourite in the
  library count too.
- **Android:** a phone notification for new scenes (tap to open the scene),
  checked about every 30 minutes; a badge on My list (site look) or You, and
  a "New from your favourites" list. Turn notifications off under You or on
  the alerts list.
### Search by description
- Type what you want to see, such as "blonde in red lingerie on a couch",
  and get the scenes and the moment in each that looks most like it, with
  a picture of that moment. On the site it appears as **Matching moments**
  on the search results page; in the admin interface under **Describe** in
  the menu. Clicking a result plays from that moment.
- Needs the Stasharr Tagger (update its image: it has two new functions).
  Settings → AI markers → Search by description shows progress and indexes
  the rest; new scenes are added after auto-import. The tagger looks at one
  frame every 10 seconds of each scene once.

### Tag clips
- **Every tag gets its own moving picture:** a 4-second silent loop cut from
  the tag's best scene (highest rated, most played), starting at a marker
  for the tag when there is one, so "Cowgirl" shows that moment. Without a
  marker it uses the scene's reel moment or its busiest part.
- Clips play on the site's category tiles and at the top of each category
  page, on tag cards in the admin interface, and in the Android app. They
  only load while on screen. A still picture from the clip shows for people
  who prefer less motion.
- **Each tag gets a different clip.** Tags without a marker no longer share
  the same scene and moment: scenes another tag already uses come last,
  and clips from the same scene start at least 20 seconds apart. With the
  Stasharr Tagger running, the clip starts at the frame that looks most
  like the tag (for example a close-up for a body tag, or the hair colour
  for Blonde).
- Viewers only see a clip when their tier lets them see the scene it came
  from. Tags with a picture you set keep it.
- **Settings → AI markers → Tag clips:** progress, Make clips and Remake
  all. Each tag's page has **Make new clip**. New tags get clips after
  auto-import.

## v2.8 (2026-11-02)

### AI markers and the Stasharr Tagger
- **AI markers.** Stasharr can look through scenes and suggest markers
  (Kissing, Blowjob, Cowgirl, Doggy Style…). It takes a small key frame
  every few seconds, asks the Stasharr Tagger what each frame shows, and
  turns confident stretches into markers with a tag of the same name.
- **Stasharr Tagger**, a new add-on container:
  `ghcr.io/bdlnaredi/stasharr-tagger:latest` for the CPU and `:cuda` for
  NVIDIA graphics cards. It uses an OpenCLIP model, downloaded on first
  start.
- **Settings → AI markers:** tagger address and status (shows the NVIDIA
  card in use), progress, frame spacing, confidence, shortest marker,
  look at new scenes automatically, and an editable list of labels and
  their descriptions.
- **Review list:** play the suggested moment, then keep or throw away each
  suggestion or a whole scene at once. Review can be turned off to save
  markers straight away.
- **Unraid templates** for the tagger on the CPU and on an NVIDIA card
  (`--runtime=nvidia`, `NVIDIA_VISIBLE_DEVICES`), and an optional tagger
  block in `docker-compose.yml` with the graphics card section ready to
  uncomment.

### Views and comments
- **Reel views** are counted (after two seconds of play, once per browser
  every 30 minutes) on the site, the Reels page and the Android app, and
  shown on reel cards and in the player.
- **Scene views:** how many times a scene was played by everyone, on scene
  pages and scene cards on the site.
- **Comments** on scenes: under the scene on the site, and in a comments
  panel on every reel (reel comments are marked "on a reel"). People can
  delete their own comments; admins can delete any.

### Reels
- Every reel has **its own picture**, taken from the reel itself, instead
  of the scene's wide screenshot. Older reels get one the first time they
  are shown.
- The reels player on the site and in the app plays reels in a **new random
  order on every visit**; a reel picked from a row still plays first.

### Site
- **Languages:** English, हिन्दी (Hindi), Français, Русский and Español,
  picked from the globe button in the header. The first visit follows the
  browser's language. Counts use each language's plural forms and dates
  follow the chosen language.
- **New login page:** library pictures or moving previews drift behind a
  frosted sign-in box in the top right corner. Choose moving previews,
  pictures or plain under Site → Login page, optionally only scenes with
  one tag.
- Fixed the model banner sitting against the right edge on phones.

### Android app (android-v1.0.28 to android-v1.0.34)
- **Storefront mode:** site users (or admins who switch on Site layout
  under You) get the website's storefront in the app: featured banner,
  just-added ticker, promo banner, the admin's home rows, Scenes with sort
  tabs and filters, Pornstars A–Z, pornstar pages, My list, likes,
  everyone's rating and the age check.
- **Previews play by themselves** once scrolling stops (switch under You;
  press and hold still works).
- Reels show the video as soon as it plays instead of a screenshot, start
  when swiped to, use the reel's own picture, play in random order, count
  views and show views and comments.

## v2.7 (2026-10-31)

### Site
- **Live search:** results appear while typing.
- The featured banner fits long titles, also on phones held sideways.
- **Likes, favourite pornstars and ratings** per user; the average of
  everyone's ratings on scene pages.
- **Richer pornstar pages:** cover picture, facts, most popular scenes,
  frequently seen with, all scenes.
- **Scene pages:** chapters from markers, Up next with a countdown, theatre
  mode, More of her and You may also like.
- **Filters** for category, length, quality and channel; sort by latest,
  trending, most viewed, top rated, release date, longest or random.
- **Home layout:** the admin arranges, renames and hides home rows, and can
  add rows for any tag.
- **Promo banner**, **age check**, **logo upload** and **accent colour**.
- **Reels** on the site: a home row and a swipe-through player.
- **Same look in the Android app** for site users.

## v2.6 (2026-10-31)
- Site: long titles in the featured banner stay readable.

## v2.5 (2026-10-31)

### Site front end
- A **storefront-style site** for viewers instead of the library interface:
  a big featured banner, a just-added ticker, top pornstars, trending and
  top rated scenes, categories and channels. Five styles to choose from
  (Velvet, Neon, Crimson, Blush, Onyx), for viewers or for viewers and
  editors. Admins keep the normal interface and can open the site from the
  menu.

### Server
- **Smart playlists** that fill themselves from a filter.
- **Notifications** to Discord, Telegram, ntfy, Gotify or any webhook for
  new scenes, scenes that could not be identified, failed tasks, backups
  and metadata refreshes.
- **Scheduled backups** with restore, and **automatic metadata refresh**
  from StashDB, ThePornDB and other stash-boxes.

### Android app
- **Chromecast:** cast a scene to the TV from where you are; MP4/H.264
  plays directly, everything else through the server.
- **Offline downloads:** original file or a 1080p, 720p or 480p copy.
- **New player** with gestures (hold for 2×, double-tap to skip, swipe to
  scrub, brightness and volume), speed, zoom, screen shape, quality, audio
  and subtitle tracks, chapters, lock, and a choice of decoder.
- Picture-in-picture keeps playing and has skip buttons.
- Previews on scene pages and the banner, and sort and filter options on
  every Browse tab.
- Release builds are signed with a private key.

## v1.0.4 (2026-10-25)
- **Native Android app:** a Plex-style home screen with a featured banner
  and shelves, browse and search, scene, performer, studio and tag pages,
  playlists, reels, and a full screen player with resume,
  picture-in-picture and play queues.

## v0.1.7 (2026-10-24)
- **Recommendations:** a Similar tab on scene pages and a per-user
  Recommended for you row on the home page.
- **Install as an app** on phones, with one-tap Reels and Playlists.
- **Audio files** are imported as scenes, with album art or waveform covers.

## v0.1.6 (2026-10-24)
- **Reels** are one continuous clip each (15 seconds by default) and every
  scene gets several (3 by default) from different high points. Markers
  favour the part after them. Reels per scene setting and Remake all.

## v0.1.3 (2026-10-21)
- **Trash bin**, **duplicate cleanup**, **playlists, Watch later and
  Continue watching**, and a **file renamer**.
- Auto-import creates missing studios, performers and tags, and has an
  Identify again button.

## v0.1.1 (2026-10-21)
- First release of the fork: **multi-user logins** with roles and
  **tiers**, per-user history, ratings and resume, **auto-import** (scan and
  identify new files with ThePornDB, StashDB and other stash-boxes) and
  automatic **reels**.
- Auto-import picks up files that were moved or copied into the library,
  shows when it last checked, and has a Check now button.
