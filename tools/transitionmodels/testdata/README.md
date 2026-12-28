# Generated non-musical fixtures

These two audio files are solely original 440 Hz reference sines. No recording
or song was used. Regenerate on a development computer with an existing FFmpeg:

```
ffmpeg -f lavfi -i 'sine=frequency=440:sample_rate=48000:duration=2.4' -af 'volume=0.8' -c:a flac -sample_fmt s32 -bits_per_raw_sample 24 synthetic-tone.flac
ffmpeg -f lavfi -i 'sine=frequency=440:sample_rate=48000:duration=2.4' -af 'volume=0.8' -c:a libmp3lame -b:a 64k synthetic-tone.mp3
```

The regression tests and distributed worker require no FFmpeg installation.
