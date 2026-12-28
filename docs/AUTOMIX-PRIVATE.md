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
