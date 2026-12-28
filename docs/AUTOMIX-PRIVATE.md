# AutoMix (private Windows candidate based on 1.3.12)

Open Settings → Playback & controls → AutoMix ending. Off is the default.
Pause playback and select **Play test sound** to audition a quiet, locally
generated percussive signal. No streaming account, new audio file or download
is used by the audition. Mute/volume applies.

- **Automatic:** chooses an ending by track length and whether an effects graph
  is available. Rule-based; no pretrained model, tempo detection or beat matching.
- **Reverb Tail:** fades the dry signal and lets a short generated room decay in
  the remaining time. **Echo Out:** repeats the outgoing signal in decaying
  170 ms taps. **Filter Out:** sweeps a low-pass filter downward.
- **Stop + Hit:** a brief rhythmic cut then a final accent from the outgoing
  signal. **Tape Stop:** slows the media rate with pitch following and fades.
- Crossfade remains a separate setting. Same-album transitions and repeat-one
  retain the original behavior. A seek, pause, skip, mode change or new session
  clears temporary routing and restores the normal level, tempo and pitch.
- Wet effects use an already-connected regular EQ output or a direct-file
  source. Enabling AutoMix alone never reroutes a protected source into Web
  Audio. Without a local effects path, manual wet effects bypass rather than
  fake a sound; Automatic can choose one of the ordinary transport endings.
  Remote Spotify Connect and video outputs are unchanged. A connected graph
  is not proof every provider/DRM/platform combination will output audio.
- This is not a new local file importer or a provider integration. In stable
  1.3.12 the native direct-file route normally carries externally hosted podcast
  audio. No audio is captured and no other device or provider is accessed.
- Private preview executable uses the project's isolated preview profile, not
  the normal installed app. No stable tag, public update, installer or signing.

## Second private test candidate: timing, model packs and Arabic text
The **Effect starts** slider sets 1–12 seconds before the end of a track
(default 3). On short tracks, a transition cannot consume more than the last
half. The audition follows this lead setting. Existing crossfade stays independent.

**Optional audio models** is a separate Playback & controls section. Checking
status reads only cached files and verifies their hashes. Downloading requires
an explicit click; choose AutoMix or Karaoke separately. AutoMix model weights
transfer about 32.2 MB, karaoke weights about 26.8 MB, and the first pack adds a
shared 13.5 MB runtime download. Indeterminate download/test states and Cancel
reflect actual worker activity; no guessed percentage is displayed.

The sibling vynero-models.exe runs only after a user action, with a CPU-only
runtime. It is not loaded by the primary app during startup, ordinary playback,
or visualizer use. Tests feed generated signals into the genuine models, then
report measured analysis or separated stems. The separate worker has local-WAV
preview commands documented in tools/transitionmodels/README.md. The player
settings in this private build do not yet expose these local export commands,
and the models do not enable AI beat matching or vocal separation on providers.
No provider audio is retrieved, captured, or used in the test. The worker's
shared model directory sits outside the redirected preview settings profile
under the normal LOCALAPPDATA\Vynero\ModelPacks\v1. An explicit
VYNERO_MODEL_DIR override is honored for isolated testing.

Arabic lyric timing now uses one joined glyph ink mask through color changes,
reusing the already positioned glyph masks on warm frames.

## Third private test candidate: local model-powered listening
In Playback & controls, open **Local audio previews**. Choose local WAV, MP3
or FLAC files you have permission to edit (mono/stereo, 8–192 kHz; no URLs,
DRM, provider audio or recording). Open native file choosers to select only
the intended source; nothing is scanned or uploaded.
- AutoMix analyzes the outgoing final 20 seconds and incoming first 20
  seconds, uses the pinned beat/vocal models to select a transition and
  renders a short local preview. If the beat grids are incompatible or
  unreliable it reports that it used an equal-power crossfade.
- Karaoke analyzes up to the first 7.8 seconds and renders accompaniment
  reconstructed from the four-stem separator. It is not complete-song
  streaming karaoke.
- Both generate a PCM16 WAV preview. The worker writes to a private temporary
  path, the app verifies bounded output and then deletes the temp file, keeping
  its short preview bytes in memory until cleared or closed. Listen/Stop
  uses the default Windows audio device at the listener's selected volume
  and never changes the regular playback queue. Save preview WAV opens a
  local destination picker and never overwrites an existing file.
- Pause ordinary playback before generating or auditioning; starting music
  again cancels processing and stops the separate preview. Original files
  and provider playback remain unchanged. Models still load only on explicit
  local generation/test, never normal playback or startup.
