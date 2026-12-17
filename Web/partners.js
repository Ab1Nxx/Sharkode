(() => {
  const slot = document.querySelector("#sponsor");
  const template = slot?.querySelector("template");
  const items = new Map();
  const measure = navigator.globalPrivacyControl !== true && navigator.doNotTrack !== "1";
  let visitor, busy = false, visitedDay;
  function visitorID() {
    if (visitor) return visitor;
    const key = "sharkode.sponsor.visitor";
    try {
      const saved = JSON.parse(localStorage.getItem(key));
      if (saved?.expires > Date.now() && /^[a-f0-9]{32}$/.test(saved.id)) return visitor = saved.id;
    } catch {}
    visitor = Array.from(crypto.getRandomValues(new Uint8Array(16)), n => n.toString(16).padStart(2,"0")).join("");
    try { localStorage.setItem(key, JSON.stringify({id:visitor, expires:Date.now()+90*86400000})); } catch {}
    return visitor;
  }

  function report(data) {
    if (!measure) return;
    const body=JSON.stringify({...data,Visitor:visitorID()});
    fetch("/v1/sponsors/event",{method:"POST",keepalive:true,credentials:"omit",
      headers:{"Content-Type":"application/json"},body}).catch(()=>{});
  }
  function observe(link,ID,Page,Proof) {
    let seen=false,clicks=0,timer,visible=false,start=null,elapsed=0,last=-Infinity,sent=-1;
    function send(Click=0,Timer=false){
      const VisibleMS=Math.min(1800000,Math.floor(elapsed+(start===null?0:performance.now()-start)));
      if(Timer && VisibleMS<=sent)return;
      sent=VisibleMS;
      report({ID,Page,Proof,Click,Timer,VisibleMS,Sampled:true});
    }
    function checkpoint(){
      if(start===null||document.hidden||!link.isConnected)return;
      send(0,seen);
      seen=true;
      if(sent<1800000)timer=setTimeout(checkpoint,15000);
    }
    function pause(){
      clearTimeout(timer);
      if(start===null)return;
      elapsed+=performance.now()-start;
      start=null;
      if(seen)send(0,true);
    }
    function update(){
      if(!visible||document.hidden||!link.isConnected)return pause();
      if(start!==null)return;
      start=performance.now();
      timer=setTimeout(checkpoint,seen?15000:1000);
    }
    const observer=new IntersectionObserver(entries=>{
      for(const entry of entries){visible=entry.intersectionRatio>=.5;update()}
    },{threshold:.5});
    observer.observe(link);
    function click(e){
      if(!e.isTrusted||(e.type==="auxclick"&&e.button!==1)||performance.now()-last<700)return;
      last=performance.now();
      seen=true;
      if(clicks<64)send(++clicks);
    }
    link.addEventListener("click",click);
    link.addEventListener("auxclick",click);
    document.addEventListener("visibilitychange",update);
    window.addEventListener("pagehide",pause);
    window.addEventListener("pageshow",update);
    return ()=>{
      pause();
      observer.disconnect();
      document.removeEventListener("visibilitychange",update);
      window.removeEventListener("pagehide",pause);
      window.removeEventListener("pageshow",update);
      link.removeEventListener("click",click);
      link.removeEventListener("auxclick",click);
    };
  }

  function remove(id) {
    const item=items.get(id);
    if (!item) return;
    clearTimeout(item.expiry);
    item.stop?.();
    item.link.remove();
    items.delete(id);
    slot.hidden = !items.size;
  }
  function populate(link, ad) {
    link.href = ad.URL;
    const name = link.querySelector(".sponsor-name");
    name.textContent = ad.Name;
    name.classList.toggle("sponsor-logo", ad.Logo === "/media/sample-sponsor.webp");
    if (ad.Logo) {
      const img = new Image();
      img.alt = ad.Name;
      img.onerror = () => { if (img.isConnected) name.textContent = ad.Name; };
      img.src = ad.Logo;
      name.replaceChildren(img);
    }
    const copy = link.querySelector(".sponsor-copy");
    copy.firstElementChild.textContent = ad.Intro;
    copy.lastElementChild.textContent = ad.Offer;
    copy.lastElementChild.hidden = !ad.Offer;
  }

  async function refresh() {
    if (busy || document.hidden || (!slot && (!measure || visitedDay===Math.floor((Date.now()/1000+28800)/86400)))) return;
    busy = true;
    try {
      const res = await fetch(slot?"/v1/sponsors?lang="+encodeURIComponent(document.documentElement.lang):"/v1/sponsors?visit=1",
        {cache:"no-store",credentials:"omit",signal:window.AbortSignal?.timeout?.(8000)});
      if (!res.ok) return;
      const {cards,page,proofs,now,siteProof}=await res.json();
      const day=Math.floor((now+28800)/86400);
      if(measure&&siteProof&&!document.hidden&&day!==visitedDay){
        report({ID:"",Page:page,Proof:siteProof,Home:!!slot});
        visitedDay=day;
      }
      if(!slot)return;
      const active=new Set(cards.map(a=>a.ID));
      for (const id of items.keys()) if (!active.has(id)) remove(id);
      let previous = template;
      for (const ad of cards) {
        let item = items.get(ad.ID);
        if (!item) {
          const link=template.content.firstElementChild.cloneNode(true);
          item={link};
          items.set(ad.ID,item);
        }
        const {link}=item;
        const signature=JSON.stringify(ad);
        if (item.signature!==signature) {populate(link,ad);item.signature=signature;}
        if (previous.nextElementSibling!==link) previous.after(link);
        previous=link;
        if (measure && "IntersectionObserver" in window && (!item.stop || now-item.created>82800)) {
          item.stop?.();
          item.stop=observe(link,ad.ID,page,proofs[ad.ID]);
          item.created=now;
        }
        clearTimeout(item.expiry);
        if (ad.End && ad.End-now<86400) item.expiry=setTimeout(()=>remove(ad.ID),(ad.End-now)*1000);
      }
      const first = slot.hidden && items.size;
      slot.hidden = !items.size;
      if (first && location.hash==="#sponsor") slot.scrollIntoView({behavior:"instant"});
    } catch { /* A sponsor outage must not prevent downloads or product controls. */ }
    finally {busy=false;}
  }
  refresh();
  if(slot)setInterval(refresh,60000);
  document.addEventListener("visibilitychange",refresh);
  window.addEventListener("pageshow",e=>{if(e.persisted)refresh()});
})();
