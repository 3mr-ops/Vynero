"""Offline-only Chromium regression: synthetic silence on the real media elements."""
from pathlib import Path
from urllib.parse import urlparse
import io, json, sys, wave
from playwright.sync_api import sync_playwright

base = Path(__file__).parent
sample = io.BytesIO()
with wave.open(sample, "wb") as w:
    w.setparams((1, 2, 16000, 0, "NONE", "not compressed"))
    w.writeframes(bytes(2 * 16000 * 12))
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=sys.argv[1],
        args=["--mute-audio", "--autoplay-policy=no-user-gesture-required"])
    context = browser.new_context()
    events = []
    def route(r):
        u = urlparse(r.request.url)
        assert u.hostname == "127.0.0.1"
        files = {"/": "player.html", "/cap/": "local_deck.html", "/automix.js": "automix.js",
                 "/cap/automix.js": "automix.js"}
        if u.path in files:
            path = base / files[u.path]
            return r.fulfill(content_type="text/html" if path.suffix==".html" else "text/javascript", body=path.read_bytes())
        if u.path == "/hls.js":
            return r.fulfill(content_type="text/javascript", body="class Hls { static Events={ERROR:'error'}; static ErrorTypes={} }")
        if u.path in ["/event", "/cap/event"]:
            events.append(json.loads(r.request.post_data)); return r.fulfill(body="ok")
        if u.path in ["/m/9/0", "/cap/audio/1"]:
            return r.fulfill(content_type="audio/wav", body=sample.getvalue())
        raise RuntimeError(u)
    context.route("**/*",route)
    stream, local = context.new_page(), context.new_page()
    stream.goto("http://127.0.0.1/"); local.goto("http://127.0.0.1/cap/")
    stream.evaluate("vinyl.load(9,'file');vinyl.play(9,1)")
    stream.wait_for_function("cur && !cur.a.paused && cur.a.currentTime > .1")
    with stream.expect_request(lambda r:r.url.endswith('/event') and json.loads(r.post_data).get('type')=='local-pause-ready') as req:
        stream.evaluate("vinyl.pause(9,2);vinyl.yieldToLocal('one')")
    assert json.loads(req.value.post_data)["msg"] == "one"
    assert stream.evaluate("cur.a.paused")
    t = stream.evaluate("cur.a.currentTime")
    local.evaluate("localDeck.load(1,1,0,true)")
    local.wait_for_function("base && !base.paused && base.currentTime > .15")
    assert stream.evaluate("cur.a.paused && !cur.want")
    assert abs(stream.evaluate("cur.a.currentTime") - t) < .02
    print(f"PASS: synthetic stream paused at {t:.3f}s before local deck started; provider position retained")
    browser.close()
