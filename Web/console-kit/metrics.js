import {mountDither} from './dither/controller.js';
const handles = new Map();
function sync() {
  for(const [canvas, handle] of handles) if(!canvas.isConnected){handle.destroy();handles.delete(canvas)}
  document.querySelectorAll('canvas[data-dither]').forEach((canvas,i)=>{
    if(handles.has(canvas)||canvas.hidden)return;
    try{handles.set(canvas,mountDither(canvas,{palette:canvas.dataset.dither,phase:i*3.7,size:1.5,speed:0.45}))}
    catch{canvas.hidden=true}
  });
}
document.addEventListener('sharkode:section',sync);
window.addEventListener('pagehide',()=>{for(const handle of handles.values())handle.destroy();handles.clear()});
window.addEventListener('pageshow',sync);
sync();
