# Stasharr

Stasharr is a fork of [Stash](https://github.com/stashapp/stash) that adds:

- **Multi-user logins** with roles (Admin, Editor, Viewer) and **tiers** that decide which part of the library each user can see
- **Per-user** play history, ratings, resume position, playlists, Watch later and Continue watching
- **Auto-import**: new files are scanned and identified automatically
- **Reels**: automatic 15 second vertical clips with a swipe-through page
- **Trash bin**, **duplicate cleanup** and a **file renamer**
- **Recommendations**, a storefront-style site front end, a phone app and a native Android app

Full guide and changelog: **https://github.com/bdlnaredi/stasharr**

## Quick start

```yaml
services:
  stasharr:
    image: bdlnaredi/stasharr:latest   # same image: ghcr.io/bdlnaredi/stasharr
    container_name: stasharr
    restart: unless-stopped
    ports:
      - "2704:2704"
    environment:
      - STASH_STASH=/data/
      - STASH_GENERATED=/generated/
      - STASH_METADATA=/metadata/
      - STASH_CACHE=/cache/
      - STASH_PORT=2704
      - TZ=Asia/Kolkata
    volumes:
      - ./config:/root/.stash
      - ./data:/data
      - ./metadata:/metadata
      - ./cache:/cache
      - ./blobs:/blobs
      - ./generated:/generated
```

Then open `http://YOUR-SERVER:2704`.

**Moving from Stash:** point `/root/.stash` at your existing Stash config folder and back up `stash-go.sqlite` first. Stasharr adds new tables, and after that upstream Stash can no longer open the database.

An Unraid template is in the repository (`unraid/stasharr.xml`).
