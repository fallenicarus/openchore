# Wall photos

The wallpaper style of the wall display (`/ambient`, Manage → Settings → Wall display) changes its picture on a timer, drifts each one slowly, and picks pictures that suit the time of day. The classic wall is not affected.

## What the wall does

- **Rotation:** a 2 second crossfade every N minutes (default 10, set under Manage → Settings → Wall photos). The next picture is loaded in the background first. A picture that cannot be loaded leaves the one on screen.
- **Drift:** a slow zoom (5% to 10%) and slide (at most 2%) over the time the picture is on screen, in a different direction each time. Off with the setting, and off on devices set to reduce motion.
- **Time of day:** morning, day, evening, night, starting at 05:00, 10:00, 17:00 and 21:00 by default (editable, in that order). It uses the wall device's own clock, like wall sleep. Each stretch starts a fresh shuffle of its pictures, and every wall on the network shows the same picture at the same time.
- **Sleep:** while the wall is black for the night the pictures stop changing and drifting.

Which pictures are in the pool (`internal/api/wallpapers.go`, `pool`): the Bing set if chosen, Unsplash pictures if a key is saved, the photo folder if switched on. If all of that is empty (nothing set up, or nothing fetched yet), the six bundled pictures stand in, so the wall always has one. Pictures from Unsplash belong to one or more times of day; Bing, the folder and the bundled set suit every time of day. If no picture suits a time of day, the whole pool is used.

## Unsplash

Free landscape pictures per time of day. Make a developer key at unsplash.com/developers and paste it under Settings → Wall photos. The demo key allows 50 requests an hour; the server makes 4 every 4 hours (and 4 more a few seconds after you change the key or the search words).

- The server fetches 30 landscape pictures per time of day (`content_filter=high`) from the search words in Settings (suggested words are shown as placeholders; empty means the suggestion) and keeps the list in `data/wallpapers/unsplash/index.json`. The wall display never calls the Unsplash API; it loads the picture addresses from `images.unsplash.com` (hotlinked, as Unsplash asks) and shows "Photo by NAME on Unsplash" under the chores.
- The key is write-only: it can be saved and removed but never read back, it is not in `GET /api/wallpapers`, the status, the reply to saving it, a config export or any log, and it is only sent as the `Authorization` header to `api.unsplash.com`.
- If a fetch fails, each set keeps its last good list and the Settings page shows the last problem (the key is never in it). After a rate-limit answer the server stops asking for an hour.
- Requests only go to public addresses (`internal/netguard`), redirects are refused, and picture addresses that are not on Unsplash's image host are dropped.
- Not done: Unsplash's "download" ping when a picture is shown (the demo key is for a private home wall).

## Your own photo folder

One plain folder, mounted into the API container read-only at `/photos` (or the path in `WALL_PHOTOS_DIR`), for example `/volume1/photo/Wall:/photos:ro` (see `compose.portainer.yaml`). Switch it on under Settings → Wall photos. Its pictures join every time of day.

- JPEG, PNG and WebP, up to 80 MB and 40 megapixels, at least 30 KB (so thumbnails and icons are skipped), up to 4 folders deep, at most 3000 pictures. Hidden folders, Synology's `@eaDir` and `#recycle`, and symbolic links are skipped. HEIC is not read.
- Rescanned every 10 minutes and when the switch changes. A picture that cannot be read is left out until the file changes. Switching the folder off forgets it and deletes the shrunk copies.
- **Privacy:** the wall page needs no sign-in, so while the folder is on, anyone who can reach the app (your home network, or Tailscale) can see and download its pictures, as they can see the rest of the wall. Don't point it at a folder with photos you wouldn't put on the wall. The server tells shared caches not to keep them (`Cache-Control: private`).
- A picture is served as `/api/wallpapers/nas-<16 hex digits>`, an ID made from its path, size and date. Clients never send a path, the title and credit are empty, and file names are not shown or sent anywhere. Before a file is opened its real path must be inside the folder.
- Each picture is shrunk to 1920 pixels on its long side, turned upright using its EXIF orientation, and kept as JPEG in `data/wallpapers/folder` (copies of pictures that go away are removed). Files that cannot be decoded are skipped.

## Settings

All plain settings (no migration): `wall_photos_interval` (1–120 minutes), `wall_photos_pan`, `wall_photos_morning` / `_day` / `_evening` / `_night` (`HH:MM`; out of order means the defaults are used), `wall_unsplash_key` (write-only), `wall_unsplash_morning` / `_day` / `_evening` / `_night` (search words, up to 120 characters), `wall_folder`. `GET /api/wallpapers` (public) carries `photos` (interval, pan, hours) and each picture's `sets`; `GET /api/admin/wall-photos` (parents) says whether a key is saved, how many pictures each set holds, the last Unsplash problem, and whether the folder was found and how many pictures it has. MCP: `get_wall_photos_status`, and `set_setting` for the keys.
