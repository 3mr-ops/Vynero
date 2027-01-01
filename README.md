<p align="center">
  <img src="docs/vynero-readme/banner.svg" width="900" alt="Vynero. A desktop player built around your music.">
</p>

<h1 align="center">Vynero</h1>
<p align="center"><a href="https://github.com/3mr-ops/Vynero/releases"><img alt="Windows app downloads from GitHub, including SpotVerse" src="https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2F3mr-ops%2FVynero%2Fvynero-pages%2Fdocs%2Fvynero%2Fdownload-count.json&amp;cacheSeconds=300"></a></p>

<p align="center">An independent Spotify desktop player with expressive lyrics, album-art visualizers, and a Windows taskbar player.</p>

<p align="center">
  <strong><a href="https://github.com/3mr-ops/Vynero/releases/download/v1.3.21/Vynero-1.3.21-windows-x64.zip">Download Windows x64</a></strong>
  · <a href="https://3mr-ops.github.io/Vynero/">Product tour</a>
  · <a href="https://3mr-ops.github.io/Vynero/ar.html" lang="ar">العربية</a>
  · <a href="https://github.com/3mr-ops/Vynero/releases/tag/v1.3.21">Release notes</a>
</p>

## Find your way around

| Space | What you can do |
| --- | --- |
| **Home & library** | Rearrange Home sections and widgets, pin playlist folders, switch between list and grid views, and use search suggestions. Change playlist covers locally in Vynero, or open the official Spotify editor and refresh the cover afterward. |
| **Local files** | Import WAV, MP3 and FLAC files or folders, browse artists and albums, edit track details and featured artists, personalize covers and artist pictures, and organize local playlists in Home folders. |
| **Adaptive Transition** | Dedicated settings, 2/5/8-second presets, manual overlap, advanced playlist controls and album playback bypass. Beat and phrase-matched offline analysis is available for local files; the enabled feature prepares its verified model pack in the background. |
| **Local Karaoke** | Download the optional model pack, prepare a local song, and adjust vocal and instrument levels independently. Processing stays on your device. |
| **Lyrics & artwork** | Switch between Lyrics, Stage, and List. Try smoother Focused lyrics with configurable background colors, translation, animated desktop/taskbar lyrics with English and Arabic fonts, or visualizers such as turntable, cassette, CD, and Spectrum Cover. |
| **Appearance & players** | Change themes, icons and colors with live previews. Customize artist images and transparent titles, browse playlists directly from the taskbar player with grid/list controls, or use the compact Vertical Player with hover controls, always-on-top, and responsive landscape fullscreen. Choose from 20 Windows taskbar appearances. |
| **Playback & queue** | Search and reorder the queue, undo changes, set a sleep timer, use shortcuts, and review optional local listening stats, and queue streaming tracks after local playback. |
| **Lyric Quote Studio** | Select lines, style the text and artwork, and copy or save the quote as a PNG. The app supports English and Arabic RTL. |

### 1.3.5 performance results

On the shared renderer candidate, all 16 synthetic visualizer resource runs and 16 timing runs were valid on a Ryzen 5 3600, RTX 2070 SUPER, 1920×1080 at 180 Hz.

| Metric | Measurement |
| --- | ---: |
| Steady process CPU | 0.99–4.68% |
| Sampled private working set | 49.6–95.7 MiB |
| Peak total working set | 178.3 MiB |
| CD Case / Cover Carousel CPU | 1.43% / 1.49% |
| Active frame-log completions | 94.6–123.6/s |

These are short synthetic process-only measurements, not guaranteed instantaneous CPU or physical-display FPS. Some individual intervals exceed the 90 Hz frame budget. These historical figures were measured for 1.3.5, not the current release. Full historical validation is in the [1.3.5 release notes](https://github.com/3mr-ops/Vynero/releases/tag/v1.3.5).

### A closer look

<p>
  <a href="https://3mr-ops.github.io/Vynero/#features"><img src="https://3mr-ops.github.io/Vynero/vynero/editorial/queue-mcr-505-en.webp" width="530" alt="Now Playing List with artwork and the upcoming queue"></a>
  <a href="https://3mr-ops.github.io/Vynero/#features"><img src="https://3mr-ops.github.io/Vynero/vynero/editorial/quote-505-compact-en.webp" width="264" alt="Lyric Quote Studio with type choices and a PNG preview"></a>
</p>

*Actual Vynero 1.3.6 renderer output using a demo queue with genuine Arctic Monkeys and My Chemical Romance album artwork. [Artwork credits](https://3mr-ops.github.io/Vynero/vynero/editorial/feature-captures-provenance.json).*

[Compare all 20 taskbar appearances](https://3mr-ops.github.io/Vynero/#player-showcase) · [Explore themes and visualizers](https://3mr-ops.github.io/Vynero/#themes)

## Run the Windows release

1. Download the [Windows x64 ZIP](https://github.com/3mr-ops/Vynero/releases/download/v1.3.21/Vynero-1.3.21-windows-x64.zip) and extract it to a new folder.
2. Close the regular app and run `Vynero.exe`. Windows WebView2 is required. The release uses the normal profile. Existing Windows Preview users may run `Vynero.exe --reuse-preview-profile` to reuse their current isolated settings and sign-in state without copying data.
3. Sign in to Spotify to use account features. Lyrics, translation, and timing depend on the track and provider. Optional offline translation requires a separate model and runtime download and additional disk space.

On a trusted, managed 1.3.13 or later installation, use **Settings → About & Updates → Update and restart** to review and install the new version without choosing a destination. New installations can extract the ZIP manually. The official Windows portable executable is not Authenticode-signed. The ZIP is independently authenticated for Vynero in-app updates with its pinned Ed25519 public key. The [release notes](https://github.com/3mr-ops/Vynero/releases/tag/v1.3.21) document the test coverage and remaining limits. A macOS package is unavailable for this release. Real-display 90 FPS and sample-accurate gapless playback were not independently verified.

## Source, setup, and credits

- [Exact released source](https://github.com/3mr-ops/Vynero/tree/v1.3.21) · [Matching source ZIP](https://github.com/3mr-ops/Vynero/archive/refs/tags/v1.3.21.zip) · [SHA-256 in release notes](https://github.com/3mr-ops/Vynero/releases/tag/v1.3.21)
- [Development setup](https://github.com/3mr-ops/Vynero/blob/v1.3.21/DEVELOPMENT.en.md) · [Source provenance and profile compatibility](https://github.com/3mr-ops/Vynero/blob/v1.3.21/SOURCE-PROVENANCE.md) · [Previous SpotVerse setup](https://github.com/3mr-ops/Vynero/blob/fa7dfb7e0e15c052cabe4b9693f1764448355e02/README.md)
- Vynero continues the work of [MySpotify](https://github.com/margbug01/MySpotify) and its contributors. SpotVerse credits include Discord `0amr`. Spotify is unaffiliated with Vynero.
- [AGPL-3.0 license](https://github.com/3mr-ops/Vynero/blob/v1.3.21/LICENSE) · [Third-party notices](https://github.com/3mr-ops/Vynero/tree/v1.3.21/licenses)
