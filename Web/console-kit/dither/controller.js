import {createDitherRenderer} from './renderer.js';
/** Browser lifecycle adapter. Pauses when hidden/offscreen; reacts to reduced motion. */
export function mountDither(canvas,options={}){
 let renderer=createDitherRenderer(canvas,options),time=0,last=0,frame=0,paused=false,visible=true,dead=false,lost=false;let compare=false;let config={...options};const reduced=matchMedia('(prefers-reduced-motion: reduce)');
 function draw(){if(!lost)renderer.render(time)}
 function allowed(){return !dead&&!lost&&!paused&&!reduced.matches&&!document.hidden&&visible&&renderer.getOptions().speed>0}
 function tick(now){frame=0;if(!allowed())return;if(last&&now-last<32){frame=requestAnimationFrame(tick);return}time+=last?Math.min((now-last)/1000,.1)*(renderer.getOptions().speed):0;last=now;draw();frame=requestAnimationFrame(tick)}
 function sync(){cancelAnimationFrame(frame);last=0;draw();if(allowed())frame=requestAnimationFrame(tick)}
 function resize(){const r=canvas.getBoundingClientRect();renderer.resize(r.width,r.height,devicePixelRatio);draw()}
 const ro=new ResizeObserver(resize);ro.observe(canvas);const io=new IntersectionObserver(entries=>{visible=entries[0].isIntersecting;sync()});io.observe(canvas);
 const visibility=()=>sync();document.addEventListener('visibilitychange',visibility);reduced.addEventListener('change',visibility);
 const onLost=e=>{e.preventDefault();lost=true;cancelAnimationFrame(frame);canvas.dataset.context='lost'};
 const onRestored=()=>{renderer.destroy();renderer=createDitherRenderer(canvas,config);renderer.setComparison(compare);lost=false;delete canvas.dataset.context;resize();sync()};canvas.addEventListener('webglcontextlost',onLost);canvas.addEventListener('webglcontextrestored',onRestored);resize();sync();
 return{setOptions(next){const oldSpeed=renderer.getOptions().speed;renderer.setOptions(next);config={...config,...renderer.getOptions()};if(oldSpeed!==renderer.getOptions().speed)sync();else draw()},setPaused(value){paused=!!value;sync()},setComparison(value){compare=!!value;renderer.setComparison(compare);draw()},seek(seconds){time=Math.max(0,Number(seconds)||0);draw()},getTime(){return time},getOptions(){return renderer.getOptions()},exportPNG(){draw();return canvas.toDataURL('image/png')},destroy(){dead=true;cancelAnimationFrame(frame);ro.disconnect();io.disconnect();document.removeEventListener('visibilitychange',visibility);reduced.removeEventListener('change',visibility);canvas.removeEventListener('webglcontextlost',onLost);canvas.removeEventListener('webglcontextrestored',onRestored);renderer.destroy();canvas.getContext("webgl")?.getExtension("WEBGL_lose_context")?.loseContext()}};
}
