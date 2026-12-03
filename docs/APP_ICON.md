# NetSight MR app icon

![NetSight MR app icon](../web/public/icons/app-192.png)

NetSight first shipped this mark in v0.1.0. The v0.2.0 launcher and its release banner use the same cyan framing corners, amber ring and white diamond on a dark radar grid. The flat 1024 × 1024 artwork has SHA-256 `5670c65fe9714ea427b04a1cf6290333a7da985ddd69f2ce5907bf6e83f89abe`. [Original launcher artwork](https://github.com/Boulea7/netsight-mr/blob/016d25ee1ff55ec6cad6fd4f92f2da2dbc482c94/android/app/src/main/res/mipmap-xxxhdpi/ic_spatial_launcher.png) · [Released v0.2.0 APK and banner](https://github.com/Boulea7/netsight-mr/releases/tag/v0.2.0)

| Surface | Artwork |
| --- | --- |
| Android and PICO flat launcher | The manifest's icon and round icon both resolve to `ic_spatial_launcher`. The original PNG is the static fallback and the Vibe Lab submission asset. |
| Android adaptive launcher | The grid from layer 0 fills the background. The released corner artwork and central diamond from layers 1 and 2 form the foreground. A 15% inset on each side keeps the corners inside the central safe area. The themed icon uses the same foreground alpha. |
| PICO spatial launcher | The manifest's `icon.3d.list` points to colour layers 2, 1, 0, front to back. Its `icon.sdf.list` uses the matching signed-distance fields in the same order. All six 1024 × 1024 images come from the original release. |
| Web installation | The 192 px and 512 px images in `web/public/icons/` are downsampled from the flat artwork. The 512 px maskable variant keeps the grid edge to edge and centres the foreground at 904/1024 of its original width. |
| Browser tabs and panel headers | The favicon is the compact SVG from v0.1.0. The Android and web headers use small raster copies of the flat mark. |

The tagged APK contains the same decoded pixels as both checked-in legacy launcher PNGs and all six PICO images. Android builds can re-encode PNGs. To check a package, map the named resources with `aapt2 dump resources` and compare decoded RGBA rather than PNG byte hashes.
