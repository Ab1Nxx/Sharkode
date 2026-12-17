(() => {
  const key='sharkode.console.appearance',media=matchMedia('(prefers-color-scheme: dark)');
  let choice;try{choice=localStorage.getItem(key)}catch{}
  if(!['light','dark','system'].includes(choice))choice='light';
  const apply=()=>{document.documentElement.dataset.theme=choice==='system'?(media.matches?'dark':'light'):choice};
  apply();media.addEventListener('change',apply);
  document.addEventListener('DOMContentLoaded',()=>{
    const select=document.querySelector('#appearance');if(select){select.value=choice;select.onchange=()=>{choice=select.value;apply();try{localStorage.setItem(key,choice)}catch{}}}
    // Starting a drag inside the dialog and releasing outside must not dismiss it.
    for(const dialog of document.querySelectorAll('dialog')){
      let outside=false;
      const onBackdrop=e=>{const r=dialog.getBoundingClientRect();return e.target===dialog&&(e.clientX<r.left||e.clientX>r.right||e.clientY<r.top||e.clientY>r.bottom)};
      dialog.addEventListener('pointerdown',e=>outside=onBackdrop(e));
      dialog.addEventListener('click',e=>{if(outside&&onBackdrop(e)&&!dialog.querySelector('[data-pending]'))dialog.close();outside=false});
      dialog.addEventListener('cancel',e=>{if(dialog.querySelector('[data-pending]'))e.preventDefault()});
    }
  });
})();

// Load the console controls only on pages that use the operator workspace.
document.addEventListener('DOMContentLoaded', () => {
  if (!document.body.matches('.console, .entry')) return;
  const style = document.createElement('link');
  style.rel = 'stylesheet'; style.href = '/console-kit/controls.css?v=50';
  document.head.append(style);
  for (const src of ['/console-kit/vendor/tom-select-2.4.3/tom-select.complete.min.js', '/console-kit/controls.js?v=50']) {
    const script = document.createElement('script'); script.src = src; script.async = false;
    document.head.append(script);
  }
});
