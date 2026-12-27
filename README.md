<p align="center">
  <img src="docs/vynero-readme/banner.svg" width="900" alt="Vynero. A desktop player built around your music.">
</p>

<h1 align="center">Vynero</h1>

<p align="center">An independent Spotify desktop player with expressive lyrics, album-art visualizers, and a Windows taskbar player.</p>

<p align="center">
  <strong><a href="https://github.com/3mr-ops/Vynero/releases/download/v1.3.12/Vynero-1.3.12-windows-x64.zip">Download Windows x64</a></strong>
  ┬╖ <a href="https://3mr-ops.github.io/Vynero/">Product tour</a>
  ┬╖ <a href="https://3mr-ops.github.io/Vynero/ar.html" lang="ar">╪º┘ä╪╣╪▒╪¿┘è╪⌐</a>
  ┬╖ <a href="https://github.com/3mr-ops/Vynero/releases/tag/v1.3.12">Release notes</a>
</p>

## Find your way around

| Space | What you can do |
| --- | --- |
| **Home & library** | Rearrange Home sections and widgets, pin playlist folders, switch between list and grid views, and use search suggestions. |
| **Lyrics & artwork** | Switch between Lyrics, Stage, and List. Try Focused lyrics, translation, desktop lyrics, or artwork modes such as turntable, cassette, CD, and Spectrum Cover. |
| **Appearance & players** | Change themes, icons, and colors. Use the compact mini player or choose from 20 Windows taskbar appearances. |
| **Playback & queue** | Search and reorder the queue, undo changes, set a sleep timer, use shortcuts, and review optional local listening stats. |
| **Lyric Quote Studio** | Select lines, style the text and artwork, and copy or save the quote as a PNG. The app supports English and Arabic RTL. |

### 1.3.5 performance results

On the shared renderer candidate, all 16 synthetic visualizer resource runs and 16 timing runs were valid on a Ryzen 5 3600, RTX 2070 SUPER, 1920├ù1080 at 180 Hz.

| Metric | Measurement |
| --- | ---: |
| Steady process CPU | 0.99ΓÇô4.68% |
| Sampled private working set | 49.6ΓÇô95.7 MiB |
| Peak total working set | 178.3 MiB |
| CD Case / Cover Carousel CPU | 1.43% / 1.49% |
| Active frame-log completions | 94.6ΓÇô123.6/s |

These are short synthetic process-only measurements, not guaranteed instantaneous CPU or physical-display FPS. Some individual intervals exceed the 90 Hz frame budget. These historical figures were measured for 1.3.5, not 1.3.12. Full historical validation is in the [1.3.5 release notes](https://github.com/3mr-ops/Vynero/releases/tag/v1.3.5).

### A closer look

<p>
  <a href="https://3mr-ops.github.io/Vynero/#features"><img src="https://3mr-ops.github.io/Vynero/vynero/editorial/queue-mcr-505-en.webp" width="530" alt="Now Playing List with artwork and the upcoming queue"></a>
  <a href="https://3mr-ops.github.io/Vynero/#features"><img src="https://3mr-ops.github.io/Vynero/vynero/editorial/quote-505-compact-en.webp" width="264" alt="Lyric Quote Studio with type choices and a PNG preview"></a>
</p>

*Actual Vynero 1.3.6 renderer output using a demo queue with genuine Arctic Monkeys and My Chemical Romance album artwork. [Artwork credits](https://3mr-ops.github.io/Vynero/vynero/editorial/feature-captures-provenance.json).*

[Compare all 20 taskbar appearances](https://3mr-ops.github.io/Vynero/#player-showcase) ┬╖ [Explore themes and visualizers](https://3mr-ops.github.io/Vynero/#themes)

## Run the Windows release

1. Download the [Windows x64 ZIP](https://github.com/3mr-ops/Vynero/releases/download/v1.3.12/Vynero-1.3.12-windows-x64.zip) and extract it to a new folder.
2. Close the regular app and run `Vynero.exe`. Windows WebView2 is required. The release uses the normal profile. Existing Windows Preview users may run `Vynero.exe --reuse-preview-profile` to reuse their current isolated settings and sign-in state without copying data.
3. Sign in to Spotify to use account features. Lyrics, translation, and timing depend on the track and provider. Optional offline translation requires a separate model and runtime download and additional disk space.

The official Windows portable executable is not Authenticode-signed. The ZIP is independently authenticated for Vynero in-app updates with its pinned Ed25519 public key. The [release notes](https://github.com/3mr-ops/Vynero/releases/tag/v1.3.12) document the test coverage and remaining limits. A macOS package is unavailable for this release. Real-display 90 FPS and sample-accurate gapless playback were not independently verified.

## Source, setup, and credits

- [Exact released source](https://github.com/3mr-ops/Vynero/tree/v1.3.12) ┬╖ [Matching source ZIP](https://github.com/3mr-ops/Vynero/archive/refs/tags/v1.3.12.zip) ┬╖ [SHA-256 in release notes](https://github.com/3mr-ops/Vynero/releases/tag/v1.3.12)
- [Development setup](https://github.com/3mr-ops/Vynero/blob/v1.3.12/DEVELOPMENT.en.md) ┬╖ [Source provenance and profile compatibility](https://github.com/3mr-ops/Vynero/blob/v1.3.12/SOURCE-PROVENANCE.md) ┬╖ [Previous SpotVerse setup](https://github.com/3mr-ops/Vynero/blob/fa7dfb7e0e15c052cabe4b9693f1764448355e02/README.md)
- Vynero continues the work of [MySpotify](https://github.com/margbug01/MySpotify) and its contributors. SpotVerse credits include Discord `0amr`. Spotify is unaffiliated with Vynero.
- [AGPL-3.0 license](https://github.com/3mr-ops/Vynero/blob/v1.3.12/LICENSE) ┬╖ [Third-party notices](https://github.com/3mr-ops/Vynero/tree/v1.3.12/licenses)
