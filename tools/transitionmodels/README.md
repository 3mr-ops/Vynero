# Optional Vynero model worker (private candidate)

Go-native Windows x64 process with Microsoft ONNX Runtime CPU and a Linux x64 developer-test target. No Python or ONNX model is bundled. Starting Vynero does not load the DLL, run any inference, or require the packs. Never captures a player's audio, requests a stream, intercepts audio, scans a library, or uses third-party credentials. Karaoke weights arrive only after an explicit Install. When local Adaptive Transition is enabled (the default), its missing verified model pack may be downloaded in the background; cancel setup or disable Adaptive Transition in Settings to opt out. No models are bundled, and all inference applies only to authorized local files.

| Optional download | Pinned artifact | Bytes |
|---|---|---:|
| AutoMix: beat/downbeat | Beat This! final0 Q8 | 23,138,816 |
| AutoMix: estimate vocal overlap | Open-Unmix UMX-HQ vocals int8 (not UMX-L) | 9,054,206 |
| Karaoke: four stems | SCNet Q8 | 26,844,182 |
| Shared first-use runtime | Microsoft ONNX Runtime 1.23.2 Windows CPU files inside the PyPI release archive | 13,468,349 |

All three networks plus the shared runtime download once: **72,505,553 bytes**. The official runtime release ZIP is larger due to debug symbols. We use Microsoft's identical-version PyPI artifact; only its native CPU DLLs (~15.73 MB) and notices are extracted; no Python or wheel installation. The files are pinned by size and SHA-256 in `store.go`, including every extracted DLL. Install does not execute any downloaded file. Microsoft VC++ x64 2015–2022 runtime may be required if absent; we do not fetch or silently install it.

Sources: [BitChord v1.12](https://github.com/TeamBitChord/BitChord/releases/tag/v1.12), [Beat This!](https://github.com/CPJKU/beat_this#license), [UMX-HQ weights (Zenodo)](https://doi.org/10.5281/zenodo.3370489), [SCNet author on checkpoint license](https://github.com/starrytong/SCNet/issues/35), [SCNet CPU export](https://github.com/demixr/scnet-executorch/releases/tag/v0.1.2), [Microsoft runtime](https://pypi.org/project/onnxruntime/1.23.2/). Original checkpoint publishers license these three under MIT. This code is independently written; no BitChord Kotlin, Android native library, or song is bundled. See `MODEL-NOTICES.txt`.

## CLI and app contract

Signed Windows releases start the same installed `Vynero.exe --vynero-local-model-worker <command>` as an isolated child; no additional executable is put in the portable installation. Private test builds still use `vynero-models.exe` beside the app. Calls are one-shot, return a single JSON object to stdout; nonzero exit means failure. Bundled worker needs no network to check status or use installed models.

```text
vynero-models.exe status
vynero-models.exe install automix
vynero-models.exe install karaoke
vynero-models.exe test automix
vynero-models.exe test karaoke
vynero-models.exe analyze <selected-authorized-local-audio>
vynero-models.exe mix-preview <outgoing-local-audio> <incoming-local-audio> <new-WAV>
vynero-models.exe mix-segment <outgoing-local-audio> <incoming-local-audio> <new-WAV>
vynero-models.exe karaoke-preview <selected-authorized-local-audio> [vocals] <new-WAV>
vynero-models.exe karaoke-full <selected-authorized-local-audio> <new-quad-WAV>
```

All file examples require full local disk paths; no URL/UNC input. Choose a mono/stereo WAV (PCM 8–32 bits or float), MP3, or native FLAC between 8 and 192 kHz, fully present on a local disk. The worker refuses links and online-only placeholders, checks metadata and file-size bounds (512 MiB) and duration (60 minutes), reads at most 20-second windows, and resamples to 44.1 kHz with an antialias filter. Output remains a new PCM16 WAV. MP3 encoder delay/padding can affect a cue slightly. The mixer analyzes up to the outgoing last 20 seconds and incoming first 20; selects one or two shared pulse phrases with downbeat preference, requires observed beat events to stay locked across the blend, and scores competing vocal activity. It handles half/double-tempo detections without doubling a track's speed. Matching tempos within ±10% use bounded varispeed (pitch follows speed; **no key lock**), exchanged low frequencies on a shared beat, separately timed high-passed entry and outgoing air release, and vocal-activity-driven midrange ducking. The linked lookahead limiter affects only the overlap. Incompatible reliable grids use a short phrase-aware filtered blend; weak grids use a bounded smooth fallback. Both retain original tempo, independently fade the bass and mid/air bands, and never claim shared beat matching. Only a genuinely beat-aligned transition is marked beatMatched. The output is a short preview, not full-song rendering. Karaoke independently reconstructs vocals and an instrumental (sum of drums, bass, other), and writes only the first 7.8 s as a newly created WAV. Source files are never overwritten. Full-song Karaoke prepares only one selected local track of known duration from one second to 20 minutes: sequential decoder reads and 7.8-second SCNet windows overlap for one second with a raised-cosine blend. A temporary four-channel WAVE_FORMAT_EXTENSIBLE PCM file contains original stereo and instrumental stereo; it is an internal synchronized playback asset, not a stereo export. Vocals are estimated by the original minus the instrumental; gain headroom is retained for isolated vocals. A single Web Audio media element routes independent vocal and accompaniment controls. Both sliders at 100% return the decoded/resampled original mix. No streaming inference, provider audio access, or vocal-isolation quality guarantee. Playback remains on the original while preparation runs; preparation can be cancelled and output is discarded on exit or changing songs.

Cache defaults to `%LOCALAPPDATA%\Vynero\ModelPacks\v1`, independent of the app profile; `VYNERO_MODEL_DIR` can set an absolute private cache directory for tests. Per-file writes preserve the last valid file on corruption/interruption; the full pack reports ready only when all components verify. Interrupted installs can be rerun and skip verified pieces. Process exit releases native memory. Never run multiple karaoke jobs simultaneously. These are small downloads, **not small resident models**: cloud Linux x64, two inference threads, generated pulses only, native worker peak ~262 MiB for AutoMix / ~972 MiB for SCNet. Not Windows/audio quality benchmarks. Scope of synthetic tests is execution, plausible grid and nonzero reconstructed samples; no licensed song corpus was used.

## Rebuild and verify

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags '-s -w' -o vynero-models.exe ./tools/transitionmodels
go test ./tools/transitionmodels/...
# Optional real-network-off smoke, with exact separately downloaded weights and CPU runtime staged locally
VYNERO_TEST_MODEL_DIR=/absolute/fixture VYNERO_TEST_RUNTIME_ARCHIVE=/absolute/microsoft-wheel.whl go test -count=1 -v ./tools/transitionmodels/...
```

The test directory on Linux must contain the pinned Intel/x64 Microsoft `libonnxruntime.so.1.23.2` and the three pinned BitChord model filenames. For Windows use the installed runtime DLLs plus accompanying license files. No system-installed ONNX runtime, custom providers, unreviewed DLL paths, or unknown graph format is accepted. MP3/FLAC use the project’s existing MyGo adapters with pin-verified codec dependencies, and their original licenses are in the root licenses folder. The library lookup uses an absolute file path; Windows resolves dependencies through System32. The ABI is the immutable v23 C vtable, with offsets derived from Microsoft's officially released headers. Developer tests validate archive extraction, corrupted downloads, absent packs, forbidden network inputs, output collision safety, cue selection, model output shape and actual synthetic inference.


## Model queue splice contract, planVersion 2

The \`mix-segment\` command (also \`queue-transition\`) returns only the transition WAV,
including any smooth return of incoming speed to 1 after the overlap. \`mix-preview\`
adds up to three seconds of dry surrounding audio on both ends. All offsets are
absolute seconds in the input files, not relative to the 20-second windows.

* \`modeId\`: beat-blend, phrase-blend, smooth-fallback. \`beatMatched\` is true only for the
  grid-validated blend. \`confidence\` is an uncalibrated 0..1 grid-fit heuristic,
  not the probability of a successful mix. Normal local play remains fallback.
* \`clipStartOutgoingSeconds\`, \`clipResumeIncomingSeconds\`: exact source seek
  points before and after the output WAV. For segment, lead and tail are zero.
* \`outgoingStartSeconds\` / \`outgoingEndSeconds\`, \`incomingStartSeconds\` /
  \`incomingEndSeconds\`: source windows consumed by the transition itself.
* \`overlapSeconds\`, \`transitionSeconds\`, \`tempoReleaseSeconds\`, \`bassSwapSeconds\`,
  \`vocalSwapSeconds\`: transition-relative times. \`transitionSeconds\` includes the
  smooth rate return; output WAV length is sample-quantized at 44.1 kHz.
* \`incomingSpeed\`, \`endSpeed\` (always 1), \`pitchMode\` (unaltered or varispeed),
  \`tempoOctave\`, \`previewLeadSeconds\`, \`previewTailSeconds\`, \`secondsRendered\`.

Splice only into an explicitly authorized local queue if the plan is valid and
fits both tracks. Never use the helper to access protected provider playback.
