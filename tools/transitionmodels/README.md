# Optional Vynero model worker (private candidate)

Go-native Windows x64 process with Microsoft ONNX Runtime CPU and a Linux x64 developer-test target. No Python or ONNX model is bundled. Starting Vynero does not load the DLL, run any inference, or require the packs. Never captures a player's audio, requests a stream, intercepts audio, scans a library, or uses third-party credentials. The model weights arrive only after an explicit Install.

| Optional download | Pinned artifact | Bytes |
|---|---|---:|
| AutoMix: beat/downbeat | Beat This! final0 Q8 | 23,138,816 |
| AutoMix: estimate vocal overlap | Open-Unmix UMX-HQ vocals int8 (not UMX-L) | 9,054,206 |
| Karaoke: four stems | SCNet Q8 | 26,844,182 |
| Shared first-use runtime | Microsoft ONNX Runtime 1.23.2 Windows CPU files inside the PyPI release archive | 13,468,349 |

All three networks plus the shared runtime download once: **72,505,553 bytes**. The official runtime release ZIP is larger due to debug symbols. We use Microsoft's identical-version PyPI artifact; only its native CPU DLLs (~15.73 MB) and notices are extracted; no Python or wheel installation. The files are pinned by size and SHA-256 in `store.go`, including every extracted DLL. Install does not execute any downloaded file. Microsoft VC++ x64 2015–2022 runtime may be required if absent; we do not fetch or silently install it.

Sources: [BitChord v1.12](https://github.com/TeamBitChord/BitChord/releases/tag/v1.12), [Beat This!](https://github.com/CPJKU/beat_this#license), [UMX-HQ weights (Zenodo)](https://doi.org/10.5281/zenodo.3370489), [SCNet author on checkpoint license](https://github.com/starrytong/SCNet/issues/35), [SCNet CPU export](https://github.com/demixr/scnet-executorch/releases/tag/v0.1.2), [Microsoft runtime](https://pypi.org/project/onnxruntime/1.23.2/). Original checkpoint publishers license these three under MIT. This code is independently written; no BitChord Kotlin, Android native library, or song is bundled. See `MODEL-NOTICES.txt`.

## CLI and app contract

Place `vynero-models.exe` next to the private Windows app. Calls are one-shot, return a single JSON object to stdout; nonzero exit means failure. Bundled worker needs no network to check status or use installed models.

```text
vynero-models.exe status
vynero-models.exe install automix
vynero-models.exe install karaoke
vynero-models.exe test automix
vynero-models.exe test karaoke
vynero-models.exe analyze <selected-authorized-local-audio>
vynero-models.exe mix-preview <outgoing-local-audio> <incoming-local-audio> <new-WAV>
vynero-models.exe karaoke-preview <selected-authorized-local-audio> <new-WAV>
```

All file examples require full local disk paths; no URL/UNC input. Choose a mono/stereo WAV (PCM 8–32 bits or float), MP3, or native FLAC between 8 and 192 kHz, fully present on a local disk. The worker refuses links and online-only placeholders, checks metadata and file-size bounds (512 MiB) and duration (60 minutes), reads at most 20-second windows, and resamples to 44.1 kHz with an antialias filter. Output remains a new PCM16 WAV. MP3 encoder delay/padding can affect a cue slightly. The mixer analyzes up to the outgoing last 20 seconds and incoming first 20; it uses actual neural beat/downbeat estimates and the neural vocal magnitude ratio to rank candidate overlap cues. Near tempos use bounded varispeed (±6%, pitch follows speed, **no key lock**); insufficient/too-different grids use a labelled equal-power fallback. The output is a short preview, not a full DJ performance render. Karaoke independently reconstructs vocals and an instrumental (sum of drums, bass, other), and writes only the first 7.8 s as a newly created WAV. Source files are never overwritten. There is no streaming inference, provider integration, full-song separation, vocal quality guarantee, or normal-playback ML wiring in this worker.

Cache defaults to `%LOCALAPPDATA%\Vynero\ModelPacks\v1`, independent of the app profile; `VYNERO_MODEL_DIR` can set an absolute private cache directory for tests. Per-file writes preserve the last valid file on corruption/interruption; the full pack reports ready only when all components verify. Interrupted installs can be rerun and skip verified pieces. Process exit releases native memory. Never run multiple karaoke jobs simultaneously. These are small downloads, **not small resident models**: cloud Linux x64, two inference threads, generated pulses only, native worker peak ~262 MiB for AutoMix / ~972 MiB for SCNet. Not Windows/audio quality benchmarks. Scope of synthetic tests is execution, plausible grid and nonzero reconstructed samples; no licensed song corpus was used.

## Rebuild and verify

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags '-s -w' -o vynero-models.exe ./tools/transitionmodels
go test ./tools/transitionmodels
# Optional real-network-off smoke, with exact separately downloaded weights and CPU runtime staged locally
VYNERO_TEST_MODEL_DIR=/absolute/fixture VYNERO_TEST_RUNTIME_ARCHIVE=/absolute/microsoft-wheel.whl go test -count=1 -v ./tools/transitionmodels
```

The test directory on Linux must contain the pinned Intel/x64 Microsoft `libonnxruntime.so.1.23.2` and the three pinned BitChord model filenames. For Windows use the installed runtime DLLs plus accompanying license files. No system-installed ONNX runtime, custom providers, unreviewed DLL paths, or unknown graph format is accepted. MP3/FLAC use the project’s existing MyGo adapters with pin-verified codec dependencies, and their original licenses are in the root licenses folder. The library lookup uses an absolute file path; Windows resolves dependencies through System32. The ABI is the immutable v23 C vtable, with offsets derived from Microsoft's officially released headers. Developer tests validate archive extraction, corrupted downloads, absent packs, forbidden network inputs, output collision safety, cue selection, model output shape and actual synthetic inference.

