"""Offline real-browser integration: only generated tones, no user/provider audio.
Run: python3 internal/player/tests/karaoke_graph_test.py
Requires Playwright and local Chromium (override CHROMIUM if needed).
"""
import http.server, math, os, struct, threading, wave, re
from pathlib import Path
from playwright.sync_api import sync_playwright

RATE, SECONDS = 44100, 12
WEB = Path(__file__).resolve().parents[1] / "web"
def fixtures():
    stereo, quad = bytearray(),bytearray()
    for i in range(RATE * SECONDS):
        v = int(4500*math.sin(2*math.pi*440*i/RATE))
        b = int(4500*math.sin(2*math.pi*880*i/RATE))
        stereo += struct.pack("<hh",v+b,v+b)
        quad += struct.pack("<hhhh",v+b,v+b,b,b)
    def header(data,n):
        if n==2:
            fmt=struct.pack("<HHIIHH",1,n,RATE,RATE*4,4,16)
        else:
            fmt=struct.pack("<HHIIHHHHI",0xfffe,4,RATE,RATE*8,8,16,22,16,0x33)+bytes([1,0,0,0,0,0,16,0,128,0,0,170,0,56,155,113])
        body=b"WAVEfmt "+struct.pack("<I",len(fmt))+fmt+b"data"+struct.pack("<I",len(data))+data
        return b"RIFF"+struct.pack("<I",len(body))+body
    return {"/audio/1":header(stereo,2),"/audio/2":header(quad,4)}
assets=fixtures()
class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self,*args):pass
    def do_POST(self):self.rfile.read(int(self.headers.get("Content-Length",0)));self.send_response(204);self.end_headers()
    def do_GET(self):
        if self.path=="/":b,typ=(WEB/"local_deck.html").read_bytes(),"text/html"
        elif self.path=="/automix.js":b,typ=(WEB/"automix.js").read_bytes(),"text/javascript"
        elif self.path in assets:b,typ=assets[self.path],"audio/wav"
        else:self.send_error(404);return
        r=re.fullmatch(r"bytes=(\d+)-(\d*)",self.headers.get("Range",""))
        lo,hi=(int(r[1]),min(len(b)-1,int(r[2]) if r[2] else len(b)-1)) if r else (0,len(b)-1)
        if lo>hi:self.send_error(416);return
        self.send_response(206 if r else 200)
        self.send_header("Content-Type",typ);self.send_header("Accept-Ranges","bytes")
        if r:self.send_header("Content-Range",f"bytes {lo}-{hi}/{len(b)}")
        self.send_header("Content-Length",str(hi-lo+1));self.end_headers()
        try:self.wfile.write(b[lo:hi+1])
        except (BrokenPipeError,ConnectionResetError):pass

def main():
    server=http.server.ThreadingHTTPServer(("127.0.0.1",0),Handler)
    threading.Thread(target=server.serve_forever,daemon=True).start()
    try:
        with sync_playwright() as pw:
            browser=pw.chromium.launch(executable_path=os.environ.get("CHROMIUM","/usr/bin/chromium"),headless=True,args=["--no-sandbox","--autoplay-policy=no-user-gesture-required","--disable-gpu"])
            page=browser.new_page()
            page.goto(f"http://127.0.0.1:{server.server_port}/")
            page.evaluate("localDeck.load(1,1,1,true)")
            page.wait_for_function("base && base.currentTime > 1")
            page.evaluate("localDeck.karaoke(1,1,2,1,1)")
            page.wait_for_function("base && base._karaoke && !base.paused",timeout=12000)
            # Analyse the exact real media-element graph outputs, not a decoded
            # fixture buffer or a simulated JS gain calculation.
            page.evaluate("""() => {
              const ctx=localAudioContext;
              window.__probe=ctx.createAnalyser();
              __probe.fftSize=4096;
              __probe.smoothingTimeConstant=0;
              base._karaoke.original.connect(__probe);
              base._karaoke.instrument.connect(__probe);
              const mute=ctx.createGain();mute.gain.value=0;
              __probe.connect(mute);mute.connect(ctx.destination);
            }""")
            def levels(v,i):
                page.evaluate(f"localDeck.karaokeLevels(1,{v},{i})")
                page.wait_for_timeout(350)
                values=page.evaluate("""() => {
                  const f=new Float32Array(__probe.frequencyBinCount);__probe.getFloatFrequencyData(f);
                  const idx=x=>Math.round(x/localAudioContext.sampleRate*__probe.fftSize);
                  const peak=x=>Math.max(...f.slice(idx(x)-2,idx(x)+3));
                  return [peak(440),peak(880)].map(x=>Number.isFinite(x)?x:-Infinity)
                }""")
                print(v,i,values)
                return [x if x is not None else -200 for x in values]
            a,b=levels(1,1);assert a>-55 and b>-55,(a,b)
            a,b=levels(0,1);assert b>-55 and a<b-30,(a,b)
            a,b=levels(1,0);assert a>-60 and b<a-30,(a,b)
            a,b=levels(0,0);assert max(a,b)<-80,(a,b)
            page.evaluate("localDeck.karaokeLevels(1,1,1);localDeck.pause(1)")
            t=page.evaluate("base.currentTime");page.wait_for_timeout(200)
            assert abs(page.evaluate("base.currentTime")-t)<.02
            page.evaluate("localDeck.seek(1,7)")
            page.wait_for_function("Math.abs(base.currentTime-7)<.1")
            page.evaluate("localDeck.play(1)")
            page.wait_for_function("base.currentTime>7.1")
            page.evaluate("localDeck.karaokeOff(1)")
            page.wait_for_function("base && !base._karaoke && !base.paused && base.currentTime>7.1")
            page.evaluate("localDeck.karaoke(1,1,999,1,1)")
            page.wait_for_function("!karaokePending")
            assert page.evaluate("base && !base._karaoke && want")
            browser.close()
    finally:server.shutdown()

if __name__=="__main__":main()
