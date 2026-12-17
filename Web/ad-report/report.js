(()=>{
 const $=q=>document.querySelector(q),token=location.hash.slice(1);
 const fmt=n=>n.toLocaleString("zh-CN"),ratio=(n,d)=>d?(100*n/d).toFixed(2)+"%":"—";
 const day=ms=>new Date(ms+28800000).toISOString().slice(0,10);
 const buttons=document.querySelectorAll("[data-days]");
 let request=0;
 async function load(n){
  const seq=++request,now=Date.now();
  $("article").hidden=true;
  $('[role=status]').textContent="正在读取投放数据…";
  for(const b of buttons)b.setAttribute("aria-pressed",String(+b.dataset.days===n));
  try{
   if(!/^[\w-]{1,120}\.[\w-]{43}$/.test(token))throw Error("无效链接");
   const res=await fetch("/v1/sponsors/report?start="+day(now-(n-1)*86400000)+"&end="+day(now),{
    credentials:"omit",cache:"no-store",headers:{Authorization:"Bearer "+token}});
   if(res.status===403)throw Error("无效链接");
   if(!res.ok)throw Error();
   const {days,daily,name,total:t,audience:a,since,until}=await res.json();
   if(seq!==request)return;
   $("h1").textContent=name;
   $('[role=status]').textContent=days[0]+" 至 "+days.at(-1)+" · 北京时间　只读链接有效至 "+day(until);
   const facts=[["曝光次数",fmt(t.Views)],["曝光访客",fmt(t.Viewers)],["点击次数",fmt(t.Clicks)],["点击访客",fmt(t.Clickers)],
    ["点击率",ratio(t.Clicks,t.Views)],["访客点击率",ratio(t.Clickers,t.Viewers)],
    ["平均可见时长",a.Timed?(a.VisibleMS/a.Timed/1000).toFixed(1)+" 秒":"—"],["独立 IP",a.Timed?fmt(a.IPs):"—"]];
   $("dl").innerHTML=facts.map(([label,value])=>'<div><dt>'+label+'</dt><dd>'+value+'</dd></div>').join("");
   const values=days.map(d=>daily[d]||{Views:0,Clicks:0,Viewers:0,Clickers:0});
   const step=900/n,scale=178/Math.max(1,...values.flatMap(v=>[v.Views,v.Clicks]));
   $("svg").innerHTML=values.map(({Views:v,Clicks:c},i)=>
    `<rect x="${step*(i+.17)}" width="${step*.66}" y="${184-scale*v}" height="${v*scale}"/>`+
    (c?`<circle cx="${step*(i+.5)}" cy="${184-scale*c}" r="4"/>`:"")).join("");
   $(".axis").innerHTML="<span>"+days[0]+"</span><span>"+days.at(-1)+"</span>";
   $("tbody").innerHTML=values.map((s,i)=>"<tr>"+[days[i],fmt(s.Views),fmt(s.Viewers),fmt(s.Clicks),fmt(s.Clickers),ratio(s.Clicks,s.Views)].map(v=>"<td>"+v+"</td>").join("")+"</tr>").reverse().join("");
   $("#sample").textContent=since?"时长、独立 IP 和设备分布从 "+day(since)+" 起采集。移动端曝光占比 "+ratio(a.Mobile,a.Mobile+a.Desktop)+"，电脑端 "+ratio(a.Desktop,a.Mobile+a.Desktop)+"，不含未知设备。":"暂无设备与可见时长样本。";
   $("article").hidden=false;
  }catch(e){if(seq===request)$('[role=status]').textContent=e.message==="无效链接"?"链接无效、已撤销或过期，请联系投放方。":"暂时无法读取，请稍后再试。"}
 }
 for(const b of buttons)b.onclick=()=>load(+b.dataset.days);
 window.addEventListener("hashchange",()=>location.reload());
 load(7);
})();
