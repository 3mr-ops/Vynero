"""Actual local HTMLMediaElement test using only generated model fixtures.
Pass the Chrome binary and directory containing a.wav, b.wav, mix.wav, plan.json.
The local capability path and all audio requests are handled inside the test.
"""
import json,sys
from pathlib import Path
from playwright.sync_api import sync_playwright
here=Path(__file__).parent
d=Path(sys.argv[2]);plan=json.loads((d/"plan.json").read_text())["results"]
files={1:(d/"a.wav").read_bytes(),2:(d/"b.wav").read_bytes(),3:(d/"mix.wav").read_bytes()}
events=[]
with sync_playwright() as pw:
 browser=pw.chromium.launch(executable_path=sys.argv[1],args=['--mute-audio','--autoplay-policy=no-user-gesture-required'])
 context=browser.new_context()
 page=context.new_page()
 def route(r):
  from urllib.parse import urlparse
  u=urlparse(r.request.url)
  assert u.hostname=="127.0.0.1" and u.path.startswith("/cap/"),u
  if u.path=="/cap/":return r.fulfill(content_type="text/html",body=(here/"local_deck.html").read_bytes())
  if u.path=="/cap/automix.js":return r.fulfill(content_type="text/javascript",body=(here/"automix.js").read_bytes())
  if u.path=="/cap/event":events.append(json.loads(r.request.post_data));return r.fulfill(status=204,body="")
  if u.path.startswith("/cap/audio/"):
   b=files[int(u.path.rsplit("/",1)[1])]
   rng=r.request.headers.get("range")
   if rng:
    start,end=rng.split("=")[1].split("-");start=int(start);end=min(len(b)-1,int(end) if end else len(b)-1)
    return r.fulfill(status=206,body=b[start:end+1],headers={"Content-Type":"audio/wav","Accept-Ranges":"bytes","Content-Range":f"bytes {start}-{end}/{len(b)}"})
   return r.fulfill(body=b,headers={"Content-Type":"audio/wav","Accept-Ranges":"bytes"})
  raise RuntimeError(u)
 context.route("**/*",route)
 page.goto("http://127.0.0.1/cap/")
 start,resume,duration=(plan[k] for k in ["clipStartOutgoingSeconds","clipResumeIncomingSeconds","transitionSeconds"])
 page.evaluate("()=>localDeck.load(1,1,0,true)")
 page.wait_for_function("base && !base.paused && base.currentTime>.05 && base.duration>20")
 page.evaluate("t=>localDeck.seek(1,t)",start-2)
 page.wait_for_function("(t)=>!base.seeking && base.currentTime>t",arg=start-2.1)
 page.evaluate("([s,r,d])=>localDeck.prepare(1,1,2,3,s,r,d)",[start,resume,duration])
 page.wait_for_function("plan&&plan.clip.readyState>=2&&plan.next.readyState>=2&&!plan.next.seeking")
 page.wait_for_function("mixing===true",timeout=10000)
 snap=page.evaluate("()=>({outgoing:base.currentTime,clip:plan.clip.currentTime,oldPaused:base.paused})")
 assert snap["oldPaused"] and start<=snap["outgoing"]<=start+.4,snap
 assert abs(snap["outgoing"]-start-snap["clip"])<.2,snap
 page.evaluate("localDeck.pause(1)")
 assert page.evaluate("!want && plan.clip.paused")
 page.evaluate("localDeck.play(1)")
 page.wait_for_function("id===2 && !mixing && base.currentTime>=5",timeout=12000)
 at=page.evaluate("base.currentTime")
 assert resume-.06<=at<=resume+.45,(resume,at)
 assert any(e["kind"]=="advanced" and e["id"]==2 for e in events),events[-6:]
 page.evaluate("localDeck.pause(1)")
 assert page.evaluate("base.paused && !want")
 page.evaluate("localDeck.seek(1,10)")
 page.wait_for_function("!base.seeking && Math.abs(base.currentTime-10)<.1")
 page.evaluate("localDeck.stop(1)")
 assert page.evaluate("base===null && !want && plan===null")
 print(f"PASS: genuine model segment start {start:.3f}s, first outgoing boundary {snap['outgoing']:.3f}s, resume target {resume:.3f}s / actual {at:.3f}s; paused/resumed mix, seek, stop")
 browser.close()
