"""Offline-only manual regression: real Chromium AudioNodes and a synthetic local media element.
Usage: python3 internal/player/web/automix.browser.py /path/to/chrome-headless-shell
No Spotify, media catalogue, external fetch or signed-in profile.
"""
import io, json, math, struct, sys, wave
from pathlib import Path
from playwright.sync_api import sync_playwright
base=Path(__file__).parent
sample=io.BytesIO()
with wave.open(sample,"wb") as w:
    w.setparams((1,2,16000,0,"NONE","not compressed"))
    w.writeframes(b"".join(struct.pack("<h",int(2400*math.sin(2*math.pi*220*i/16000))) for i in range(16000*6)))
with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path=sys.argv[1],args=['--mute-audio','--autoplay-policy=no-user-gesture-required'])
    context=browser.new_context()
    page=context.new_page()
    def route(r):
        from urllib.parse import urlparse
        u=urlparse(r.request.url)
        assert u.hostname=="127.0.0.1",u
        if u.path=="/": return r.fulfill(content_type="text/html",body=(base/"player.html").read_bytes())
        if u.path=="/automix.js":return r.fulfill(content_type="text/javascript",body=(base/"automix.js").read_bytes())
        if u.path=="/hls.js":return r.fulfill(content_type="text/javascript",body='class Hls { static Events={ERROR:"error"}; static ErrorTypes={} }')
        if u.path=="/event":return r.fulfill(body="ok")
        if u.path=="/m/9/0":return r.fulfill(content_type="audio/wav",body=sample.getvalue())
        raise RuntimeError(u)
    context.route("**/*",route)
    page.goto("http://127.0.0.1/")
    # Render a short synthetic pulse through each real effects graph at its
    # midpoint. Echo must contain a distinct delayed copy, reverb must have
    # dispersed energy, and a low-pass must attenuate highs more than lows.
    report=page.evaluate("""async() => {
      async function render(mode,hz=2600){
        const rate=24000,n=rate*.8, ctx=new OfflineAudioContext(1,n,rate), buffer=ctx.createBuffer(1,n,rate), a=buffer.getChannelData(0);
        for(let i=rate*.10;i<rate*.125;i++)a[i]=.5*Math.sin(i*2*Math.PI*hz/rate);
        const src=ctx.createBufferSource();src.buffer=buffer;src.connect(ctx.destination);
        const g=AutoMix.graph(ctx,src,ctx.destination,mode);if(!g)throw Error('missing graph '+mode);
        g.update(.43);src.start();const y=(await ctx.startRendering()).getChannelData(0);
        const rms=(s,e)=>Math.sqrt(y.slice(s*rate,e*rate).reduce((a,v)=>a+v*v,0)/((e-s)*rate));
        return [rms(.10,.125),rms(.135,.25),rms(.27,.295),rms(.45,.7)];
      }
      const echo=await render('echo'), reverb=await render('reverb'), low=await render('filter',130), high=await render('filter',9000);
      if(!(echo[2]>.08 && echo[1]<.002 && reverb[1]>.0001 && reverb[2]<echo[2] && low[0]>high[0]*2))
        throw Error(JSON.stringify({echo,reverb,low,high}));
      return {echo,reverb,lowFilterRMS:low[0],highFilterRMS:high[0]}
    }""")
    # Use the actual playback page, issued the same commands as the Go bridge.
    page.evaluate("vinyl.load(9,'file');vinyl.play(9,1)")
    page.wait_for_function("cur.heard && cur.a.currentTime>.05")
    for mode in ["reverb","echo","filter","tape","hit","automatic"]:
        page.evaluate("() => {vinyl.mix(9,'');vinyl.seek(9,4.55);vinyl.play(9,1)}")
        page.wait_for_function("cur.a.currentTime>4.5 && !cur.a.seeking && cur.heard")
        page.evaluate("(mode)=>vinyl.mix(9,mode)",mode)
        page.wait_for_function("!!cur.mixRun")
        page.wait_for_timeout(140)
        info=page.evaluate("() => [cur.mixRun.mode,!!cur.mixRun.graph,cur.a.playbackRate,cur.mixGain]")
        if mode in ["reverb","echo","filter"]:assert info[1],info
        if mode=="tape":assert info[2]<1,info
        if mode=="automatic":assert info[0]=="hit",info
        page.evaluate("vinyl.pause(9,2)")
        assert page.evaluate("cur.mixRun===null && cur.mixGain===1 && cur.a.playbackRate===1 && cur.a.paused")
    page.evaluate("vinyl.unload(9);vinyl.mixPreview('echo',.5)")
    page.wait_for_function("audition!==null")
    page.wait_for_function("audition===null",timeout=6000)
    print(json.dumps(report),flush=True)
    print("PASS: real Chromium renders all five endings; seek/pause cleanup; original generated audition finishes.",flush=True)
    browser.close()
