// Deterministic scheduler-state regression (not native audio measurements).
// node internal/player/tests/adaptive_scheduler_test.js
const assert=require("node:assert/strict"),fs=require("node:fs"),vm=require("node:vm"),path=require("node:path");
const source=fs.readFileSync(path.join(__dirname,"../web/local_deck.html"),"utf8").split("<script>")[1].split("</script>")[0];
let now=0;
const media=[],nodes=[],events=[];
class Param{
 constructor(v=1){this.value=v;this.calls=[]}
 cancelScheduledValues(t){this.calls.push(["cancel",t])}
 setValueAtTime(v,t){this.calls.push(["set",v,t]);this.value=v}
 linearRampToValueAtTime(v,t){this.calls.push(["ramp",v,t]);this.value=v}
}
class Node {
 constructor(){this.gain=new Param();this.connections=[]}
 connect(...args){this.connections.push(args)}
 disconnect(){this.connections=[]}
}
class Source extends Node{
 constructor(){super();nodes.push(this)}
 start(t,offset){this.t=t;this.offset=offset;this.end=t+this.buffer.duration-offset}
 stop(){this.stopped=true}
}
class Context {
 constructor(){this.state="running";this.destination=new Node()}
 get currentTime(){return now}
 resume(){return Promise.resolve()}
 createGain(){return new Node()}
 createMediaElementSource(){return new Node()}
 createBufferSource(){return new Source()}
 decodeAudioData(){return Promise.resolve({duration:2.4})}
}
class Media{
 constructor(){this.currentTime=0;this.duration=12;this.readyState=4;this.seeking=false;this.paused=true;this.playbackRate=1;this.listeners={};this.plays=0;this.pauses=0;media.push(this)}
 addEventListener(ev,fn){(this.listeners[ev]||=[]).push(fn)}
 play(){this.paused=false;this.plays++;return Promise.resolve()}
 pause(){this.paused=true;this.pauses++}
 removeAttribute(){}
 load(){}
}
const sandbox={Audio:Media,AudioContext:Context,AbortController,console,Math,setInterval(){},setTimeout(){},navigator:{},AutoMix:{has(){return false},choose(){return ""},wet(){return false}},fetch(url,opt){if(url.endsWith("/event")||url==="./event"){events.push(JSON.parse(opt.body));return Promise.resolve({ok:true})}return Promise.resolve({ok:true,arrayBuffer:()=>Promise.resolve(new ArrayBuffer(64))})}};
sandbox.window=sandbox;vm.createContext(sandbox);vm.runInContext(source,sandbox);
const state=code=>vm.runInContext(code,sandbox);
async function settle(){for(let i=0;i<2;i++)await new Promise(setImmediate)}
function advance(dt=.012){
 now+=dt;
 for(const a of media)if(!a.paused)a.currentTime+=dt*a.playbackRate;
 for(const n of nodes)if(n.end!==undefined&&!n.stopped&&!n.ended&&now>=n.end){n.ended=true;n.onended?.()}
 state("tickPlan()");
}
function until(fn,max=1000){for(let i=0;i<max;i++){if(fn())return;advance()}throw Error("condition timed out")}
async function load(g){
 state(`localDeck.load(${g},1,0,true);localDeck.prepare(${g},1,2,3,2.7,3.8,2.4)`);
 await settle();state("tickPlan()");assert.equal(state("plan.ready"),true);
}
(async()=>{
 await load(1);
 until(()=>state("plan.armed"));
 assert.equal(state("mixing"),false,"clip wasn't armed before audible cue");
 const p=state("plan"),original=state("base");
 assert(p.when>now,"source start scheduled ahead");
 until(()=>state("mixing"));
 assert.equal(p.source.t,p.when);
 until(()=>p.nextStarted);
 assert.equal(p.next._deckGain.gain.calls.filter(x=>x[0]==="ramp").length,0,"incoming audible before splice");
 const played=p.next.plays;
 until(()=>state("id===2"));
 assert.equal(state("base"),p.next);
 assert.equal(p.next.plays,played,"incoming play restarted at end");
 assert.equal(p.endArmed,true,"no audio-clock ramp at incoming edge");
 let ramp=p.next._deckGain.gain.calls.find(x=>x[0]==="ramp");
 assert.equal(ramp[2],p.endAt,"incoming gain ramp should finish at clip end");
 assert(Math.abs(p.spliceError)<.09,"pre-roll wasn't aligned");
 assert(original.paused,"original kept playing after splice");
 assert(!state("mixing"));
 console.log("natural start/end scheduler, muted pre-roll, no incoming restart: PASS");

 await load(2);
 state("localDeck.seek(2,3.2,true)");
 until(()=>state("mixing && clipPosition(plan)>.54"));
 state("localDeck.pause(2)");
 const paused=state("clipPosition(plan)");
 for(let i=0;i<30;i++)advance();
 assert.equal(state("clipPosition(plan)"),paused,"paused clip advanced");
 assert.equal(state("plan.source"),null);
 state("localDeck.play(2)");await settle();
 until(()=>state("mixing && clipPosition(plan)>"+(paused+.1)));
 assert(Math.abs(state("plan.offset")-paused)<1e-6);
 state("localDeck.seek(2,1.3,false)");
 assert.equal(state("plan"),null);assert.equal(state("mixing"),false);assert.equal(state("base.currentTime"),1.3);assert.equal(state("base.paused"),false);
 console.log("seek into cue, pause/resume exact offset, seek out to original: PASS");

 await load(3);
 state("localDeck.clearPlan(3)");
 for(let i=0;i<320;i++)advance();
 assert.equal(state("id"),1);assert.equal(state("mixing"),false);assert.equal(state("base.paused"),false);
 console.log("cancelled plan cannot enter or advance: PASS");
})().catch(err=>{console.error(err);process.exitCode=1});
