// Endings modify only the existing speaker path. No decoding, capture,
// analysis, media requests or new access to provider streams is required.
const AutoMix = (() => {
  const modes = new Set(['automatic','reverb','hit','tape','echo','filter']);
  const has = (mode) => modes.has(mode);
  const clip = x => Math.max(0, Math.min(1, x));
  const smooth = x => (x=clip(x), x*x*(3-2*x));
  const wet = mode => ['reverb','echo','filter'].includes(mode);
  // A deterministic length-based selector, not beat matching or a learned model.
  function choose(mode, sec, dsp) {
    if (!has(mode)) return '';
    if (mode!=='automatic') return wet(mode) && !dsp ? '' : mode;
    if (sec<120) return 'hit';
    if (!dsp) return 'tape';
    return sec<210 ? 'echo' : sec<300 ? 'filter' : 'reverb';
  }
  // The accent is a short return of the outgoing signal after a deliberate
  // rhythmic break, not an added sample. Tape has no synthesized overlay.
  function shape(mode, p) {
    p=clip(p);
    if(mode==='hit') return {gain:p<.53?1: p<.58?1-smooth((p-.53)/.05):p<.78?0:p<.80?smooth((p-.78)/.02):1-smooth((p-.80)/.17),rate:1};
    if(mode==='tape') return {gain:1-smooth((p-.36)/.64), rate:1-.49*smooth(p)};
    return {gain:1,rate:1};
  }
  // A short generated room impulse. The only buffer this code reads/writes
  // is generated noise, independent of all program audio.
  const impulses = new WeakMap();
  function impulse(ctx) {
    if (impulses.has(ctx)) return impulses.get(ctx);
    const n=Math.floor(ctx.sampleRate*.65), b=ctx.createBuffer(2,n,ctx.sampleRate);
    let seed=728913;
    for(let c=0;c<2;c++) {const y=b.getChannelData(c); for(let i=0;i<n;i++) {
      seed=(Math.imul(seed,1664525)+1013904223)>>>0;
      y[i]=((seed/2147483648)-1)*Math.exp(-5*i/n);
    }}
    impulses.set(ctx,b); return b;
  }
  // input is an existing, accessible output node. Connect all effect nodes
  // before replacing dry routing, and restore the original dry path on cancel.
  function graph(ctx,input,dest,mode,alreadyDry=true) {
    if(!wet(mode)) return null;
    const nodes=[];
    const make=fn=>{const n=fn();nodes.push(n);return n};
    let entry, dry, send, filter, master;
    const disconnect=()=>{try{input.disconnect(entry)}catch{}; nodes.forEach(n=>{try{n.disconnect()}catch{}})};
    try {
      entry=make(()=>ctx.createGain()); master=make(()=>ctx.createGain()); master.connect(dest);
      dry=make(()=>ctx.createGain()); entry.connect(dry); dry.connect(master);
      send=make(()=>ctx.createGain()); send.gain.value=0; entry.connect(send);
      if(mode==='filter'){
        filter=make(()=>ctx.createBiquadFilter());filter.type='lowpass';filter.Q.value=.707;
        filter.frequency.value=Math.min(18000,ctx.sampleRate*.43);send.connect(filter);filter.connect(master);
      }else if(mode==='echo'){
        const delay=make(()=>ctx.createDelay(1)), feedback=make(()=>ctx.createGain());
        delay.delayTime.value=.17;feedback.gain.value=.35;
        send.connect(delay);delay.connect(feedback);feedback.connect(delay);delay.connect(master);
      }else{
        const conv=make(()=>ctx.createConvolver());conv.buffer=impulse(ctx);send.connect(conv);conv.connect(master);
      }
      input.connect(entry);
      if(alreadyDry)input.disconnect(dest);
    }catch{disconnect();return null}
    return {
      update(p) {
        const now=ctx.currentTime, s=smooth(p), fade=1-smooth((p-.74)/.26);
        const set=(param,v)=>param.setTargetAtTime(v,now,.012);
        if(mode==='filter') {
          set(dry.gain,1-smooth(p/.12));set(send.gain,smooth(p/.12));
          set(filter.frequency,Math.min(18000,ctx.sampleRate*.43)*Math.pow(.011,s));
        }else{
          set(dry.gain,1-smooth((p-.12)/.5));
          set(send.gain,(mode==='echo'?.65:.86)*smooth(p/.2)*(1-smooth((p-.47)/.22)));
        }
        set(master.gain,fade);
      },
      close(){disconnect();if(alreadyDry){try{input.connect(dest)}catch{}}}
    };
  }
  return {has,wet,choose,shape,graph};
})();
