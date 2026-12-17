// All period comparisons use the same number of Beijing reporting days.
let ledgerRecordQuery="",ledgerPeriod=null,ledgerDraft=null;
const dayString=t=>new Date(t).toISOString().slice(0,10);
function lastDays(n){const t=Date.now()+8*3600000;return {start:dayString(t-(n-1)*86400000),end:dayString(t)}}
const ledgerQuery=()=>ledgerPeriod?"overview?"+new URLSearchParams(ledgerPeriod):"overview?days="+span;
const glyph=n=>'<i aria-hidden="true" class="li" style="--glyph:url(/console-kit/ledger/icons/'+n+'.svg)"></i>';
const expl=t=>'<span tabindex="0" class="hint" aria-label="'+esc(t)+'" data-tip="'+esc(t)+'">'+glyph("info")+'</span>';
const pct=r=>r?.viewers && Number.isFinite(r.everDirect)?100*r.everDirect/r.viewers:null;
const attemptRate=r=>r?.attempt?100*r.direct/r.attempt:null;
const bandwidthMbps=3;
const traffic=r=>Number(r?.ws||0)+Number(r?.rpc||0);
const units=[[1e12,'TB'],[1e9,'GB'],[1e6,'MB'],[1e3,'KB'],[1,'B']];
const unit=n=>units.find(([scale])=>n>=scale)||units.at(-1);
const volume=n=>{const [scale,u]=unit(n);return (scale===1?n:(n/scale).toFixed(2))+' '+u};
const percent=n=>n==null?'—':n.toFixed(2)+'%';
function comparison(a,b,days,points=false){
 if(b==null||a==null||(!points&&!b))return '较前 '+days+' 天　<span>暂无可比数据</span>';
 const diff=points?a-b:100*(a-b)/b;
 return '较前 '+days+' 天　<strong>'+(diff>0?'+':'')+diff.toFixed(points?2:1)+(points?' 个百分点':'%')+'</strong> <em class="'+(diff>=0?'up':'down')+'">'+(diff>0?'▲':diff<0?'▼':'')+'</em>';
}
const beijing=t=>new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Shanghai',dateStyle:'short',timeStyle:'medium',hour12:false}).format(new Date(t));
const metricPaths={
 '注册用户':'M15 20v-2a5 5 0 0 0-5-5H7a5 5 0 0 0-5 5v2M12 7a3.5 3.5 0 1 1-7 0 3.5 3.5 0 0 1 7 0M18 6v6m-3-3h6',
 '绑定设备':'M4 4h16q2 0 2 2v9q0 2-2 2H4q-2 0-2-2V6q0-2 2-2M12 17v4m-5 0h10',
 '已绑定用户':'M10 13a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-2 2m3 6a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l2-2',
 '发送过消息的用户':'M3 5q0-2 2-2h14q2 0 2 2v10q0 2-2 2H9l-6 4ZM7 8h10M7 12h6',
 '期间发送用户':'M3 12h4l3-9 4 18 3-9h4',
 'Pro 会员':'M2 6l5 5 5-8 5 8 5-5-3 11H5ZM6 21h12',
 '账号直连率':'M3 8h17l-4-4m5 12H4l4 4',
 '中继流量':'M4 20V10m8 10V4m8 16v-7',
 '等待电脑接单':'M12 3a9 9 0 1 0 .1 0M12 7v5l4 2',
 '等待电脑回复':'M3 10l7-6v5q10 0 11 11-4-6-11-5v4Z',
 '接单前超时':'M3 4h18M3 20h18M6 4q0 6 6 8-6 2-6 8m12-16q0 6-6 8 6 2 6 8',
 '接单后超时':'M12 3a9 9 0 1 0 .1 0M12 7v6m0 3v.1'
};
function statIcon(title){
 return '<svg class="ledger-symbol" viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="'+metricPaths[title]+'"/></svg>';
}
function monitorPanel(){
 return `<section id="live-routes" class="network-watch" aria-label="实时连接与今日流量">
 <header><strong>线路实况</strong><span role="status">正在采样</span>
 </header>
 <div class="watch-grid">
 <div class="links"><div><span>直连账号</span><b data-live="direct">—</b></div><div><span>中转账号</span><b data-live="relay">—</b></div><small>近 16 秒 · 旧版直连仅报首帧</small></div>
 <div class="egress"><span>服务器出站</span><b data-live="speed">—</b><svg viewBox="0 0 124 40" preserveAspectRatio="none" aria-hidden="true"><path fill="none" stroke="currentColor" stroke-width="1.6" vector-effect="non-scaling-stroke"/></svg><small>整机出站 · 含下载</small></div>
 <div><span>今日中转</span><b data-live="traffic">—</b><small data-live="parts">视频与请求</small></div>
 <div><span>带宽参考</span><b data-live="load">—</b><progress data-live="meter" max="100" aria-label="整机出站与固定带宽之比"></progress><small>按 ${bandwidthMbps} Mbps 对照</small></div></div>
 <div class="tier-costs"><span>免费账号 <b data-live="freeUsage">—</b></span><span>有效 Pro <b data-live="proUsage">—</b></span><span data-live="older"></span></div>
 <div class="watch-note"><span data-live="streams">画面采样中</span>
 <details><summary>统计口径</summary><p>近 16 秒按电脑最后一次线路记录统计，账号在每组内去重。画面下行按视频流、截图和其他画面请求的回复分别计量。旧客户端无法区分的回复归入画面请求。传输中按相邻采样间的下行增量判断，最多观测 50 条。整机网卡含其他业务，带宽参考可超过 100%。</p></details></div></section>`;
}
function relayDiagnostics(rows,direct=false,rates=new Map()){
 const list=document.querySelector(direct?'#direct-diagnostics':'#relay-diagnostics');
 if(!list)return;
 if(!Array.isArray(rows)){list.textContent='网关暂未提供明细';return}
 if(!rows.length){list.textContent=direct?'近 16 秒未观测到直连':'近 16 秒未观测到中转';return}
 const labels={gather:'本地候选收集失败',signal:'电脑协商失败',ice:'直连通道未建立',
   ice_answer:'无法应用电脑协商应答',ice_channel:'已选中路径，数据通道未打开',ice_family:'双方没有共同 IP 版本',
   ice_dual6:'双方有公网 IPv6 候选，未选中路径',ice_noMap:'双方均未上报 IPv4 映射',
   ice_phoneMap:'手机未上报 IPv4 映射',ice_hostMap:'电脑未上报 IPv4 映射',ice_bothMap:'双方有 IPv4 映射，未选中路径',media:'未收到可用视频首帧',direct:'曾收到直连首帧',unknown:'已尝试，结果未报'};
 const output=document.createDocumentFragment();
 for(const row of rows){
   const line=document.createElement('div');
   const duration=Math.floor(row.seconds/60)+' 分 '+row.seconds%60+' 秒';
   const cell=(top,sub)=>{
     const el=document.createElement('span'),small=document.createElement('small');
     el.textContent=top;small.textContent=sub;el.append(small);line.append(el)
   };
   cell(row.account||'账号未提供','#'+row.number+' · '+duration);
   cell(row.tier||'权益待核实',row.payment||'支付待核实');
   const encoder={ready:'编码组件已校验',cooldown:'编码异常，等待重试',helper:'编码组件缺失或未通过校验'}[row.encoder];
   cell(row.phone||'手机未上报',(row.computer||'电脑未上报')+(encoder?' · '+encoder:''));
   if(direct){
     cell(row.lastSeen?new Date(row.lastSeen*1000).toLocaleTimeString('zh-CN',{timeZone:'Asia/Shanghai',hour12:false}):'—','北京时间');
     output.append(line);continue
   }
   const rate=rates.get(row.number);
   const streaming=rate>0;
   line.classList.toggle('flowing',streaming);
   cell(streaming?volume(Math.round(rate))+'/s':rate===0?'暂无新增':'采样中',[row.bytes&&'视频 '+volume(row.bytes),row.stillBytes&&'截图 '+volume(row.stillBytes),row.pullBytes&&'画面请求 '+volume(row.pullBytes)].filter(Boolean).join(' · ')||'暂无画面下行');
   const recent=row.attemptAt && Date.now()/1000-row.attemptAt<=row.seconds+2;
   const stage=recent && Object.hasOwn(labels,row.stage)?labels[row.stage]:'暂无本轮结果';
   const previous=row.stage==='unknown' && row.previousAt && Object.hasOwn(labels,row.previous);
   cell(stage,recent?(previous?'上次 · '+labels[row.previous]:'近 60 秒 '+row.attempts+' 次尝试'):'—');
   output.append(line)
 }
 list.replaceChildren(output)
}
function watchNetwork(report){
 // Older gateways return live counts but only expose traffic in the day ledger.
 let cachedDay=report.days.find(row=>row.date===lastDays(1).end);
 let pending=false, next=cachedDay?Date.now()+60000:0;
 const panel=$('#live-routes'), status=panel.querySelector('[role=status]');
 const set=(k,value)=>{panel.querySelector('[data-live="'+k+'"]').textContent=value};
 const filter=panel.parentElement.querySelector('#direct-filter');
 let directRows;
 function renderDirect(){
   const key=filter.value.trim().toLowerCase();
   const rows=key&&Array.isArray(directRows)?directRows.filter(r=>r.account?.toLowerCase().includes(key)):directRows;
   relayDiagnostics(rows,true);
   if(key&&rows?.length===0)document.querySelector('#direct-diagnostics').textContent='没有匹配的直连账号';
 }
 if(filter)filter.oninput=renderDirect;
 const received=row=>(row.bytes||0)+(row.stillBytes||0)+(row.pullBytes||0);
 let samples=[],last=0,priorBytes=new Map();
 async function tick(){
  if(!panel.isConnected)return;
  if(!document.hidden)try{
   const v=await request(document.querySelector('#relay-diagnostics')?'overview/live?details=1':'overview/live');
   if(!panel.isConnected)return;
   const now=Date.now(), today=lastDays(1).end;
   const rates=new Map(), elapsed=(now-last)/1000;
   const rows=Array.isArray(v.relays)?v.relays:[];
   if(last && elapsed>0 && elapsed<=15){
    for(const row of rows){
     const before=priorBytes.get(row.number);
     if(before!=null && received(row)>=before)rates.set(row.number,(received(row)-before)/elapsed);
     else if(row.seconds<elapsed && received(row)>0)rates.set(row.number,received(row)/elapsed);
    }
   }
   priorBytes=new Map(rows.map(row=>[row.number,received(row)]));
   const flows=[...rates.values()].filter(rate=>rate>0);
   set('streams',!Array.isArray(v.relays)?'暂无画面明细':!rows.length?'暂无中转画面':!rates.size?'画面采样中':('中转画面传输中 '+flows.length+' 条 · '+volume(Math.round(flows.reduce((a,b)=>a+b,0)))+'/s'+(rates.size<rows.length?' · 部分采样中':'')));
   relayDiagnostics(v.relays,false,rates);
   if(filter){
     directRows=v.directs;
     renderDirect();
     for(const k of ['direct','relay'])document.querySelector('#'+k+'-count').textContent=num(v[k]||0);
   }
   if(!v.today&&!pending&&now>=next){
    pending=true;next=now+60000;
    request('overview?'+new URLSearchParams({start:today,end:today})).then(report=>{
     cachedDay=report.days.find(row=>row.date===today);
    }).catch(()=>{cachedDay=null}).finally(()=>{pending=false});
   }
   const d=v.today||(cachedDay?.date===today?cachedDay:null);
   if(now-last>15000)samples=[];
   last=now;
   set('direct',Number.isFinite(v.direct)?num(v.direct):'—');set('relay',Number.isFinite(v.relay)?num(v.relay):'—');
   const speed=Number.isFinite(v.egress)?v.egress:null;
   set('speed',speed===null?'采样中':speed.toFixed(2)+' Mbps');
   if(speed===null)samples=[];else samples=samples.concat(speed).slice(-25);
   const peak=Math.max(bandwidthMbps,...samples);
   panel.querySelector('.egress path').setAttribute('d',samples.map((n,i)=>(i?'L':'M')+(124-5*(samples.length-1-i))+','+(37-34*n/peak)).join(' '));
   const valid=d&&[d.ws,d.rpc].every(Number.isFinite);
   const split=valid&&[d.freeBytes,d.proBytes].every(Number.isFinite);
   const usage=volume;
   set('freeUsage',split?usage(d.freeBytes):'—');
   set('proUsage',split?usage(d.proBytes):'—');
   const rest=split?traffic(d)-d.freeBytes-d.proBytes:0;
   set('older',rest>0?'未分类 '+usage(rest):'');
   set('traffic',valid?volume(traffic(d)):'—');
   set('parts',valid?'视频 '+volume(d.ws)+' · 请求 '+volume(d.rpc):'暂无今日数据');
   const meter=panel.querySelector('[data-live=meter]');
   set('load',speed===null?'—':Math.round(100*speed/bandwidthMbps)+'%');
   if(speed===null)meter.removeAttribute('value');else meter.value=100*speed/bandwidthMbps;
   status.textContent=beijing(now).slice(-8)+' 更新'+(v.today?'':' · 用量每分钟更新');
   panel.dataset.state='live';
  }catch{
   priorBytes.clear();set('streams','暂无实时采样');
   for(const key of ['direct','relay','speed','load'])set(key,'—');
   panel.querySelector('[data-live=meter]').removeAttribute('value');
   if(filter){
     directRows=null;
     for(const k of ['direct','relay']){
       document.querySelector('#'+k+'-diagnostics').textContent='暂时无法获取线路，正在重试';
       document.querySelector('#'+k+'-count').textContent='—';
     }
   }
   panel.dataset.state='stale';status.textContent=last?'更新失败 · 上次 '+beijing(last).slice(-8):'暂不可用 · 自动重试中';
  }
  if(panel.isConnected)setTimeout(tick,5000);
 }
 tick();
}
function kpi(title,value,desc,note){return '<section class="ledger-stat"><h2>'+statIcon(title)+title+' '+expl(note)+'</h2><b>'+esc(value)+'</b><footer>'+desc+'</footer></section>'}
const metricNames={accounts:'注册用户',boundDevices:'绑定设备',boundAccounts:'已绑定用户',sendingAccounts:'发送过消息的用户',active:'期间发送用户',members:'Pro 会员',direct:'账号直连率',traffic:'中继流量'};
let selectedMetric='accounts',trendView;
function watchOverviewCounts(){
 const link=document.createElement('a');
 link.href='#routes';link.className='overview-counts';
 link.title='近 16 秒内的账号数，每 5 秒刷新。点击查看路由指标。';
 link.innerHTML='<span>直连账号 <b data-live="direct">—</b></span><span>中转账号 <b data-live="relay">—</b></span>';
 $('#global-search').before(link);
 async function tick(){
   if(!link.isConnected)return;
   if(!document.hidden){
     let counts;
     try{counts=await request('overview/live')}catch{}
     for(const key of ['direct','relay']){
       link.querySelector('[data-live="'+key+'"]').textContent=Number.isFinite(counts?.[key])?num(counts[key]):'—';
     }
   }
   if(link.isConnected)setTimeout(tick,5000);
 }
 tick();
}
function ledgerOverview(s){
 const days=s.days.length,rate=pct(s.routes),bytes=traffic(s.routes);
 $("#view").innerHTML='<div class="ledger-stats">'+
 kpi('注册用户',num(s.accounts),'当前账号总数','当前仍保留的注册账号，含停用账号，不含已注销账号')+
 kpi('绑定设备',num(s.boundDevices),'当前有效绑定','按账号统计绑定设备，已解绑的不计入；同一设备绑定不同账号分别计数')+
 kpi('已绑定用户',num(s.boundAccounts),'至少绑定一台设备','当前有有效设备绑定的账号数，每个账号只计一次')+
 kpi('发送过消息的用户',num(s.sendingAccounts),'累计 · 按账号去重','现存账号中至少有一次已确认发送的用户，不随日期筛选变化')+
 kpi('期间发送用户',num(s.active),comparison(s.active,s.priorActive,days),'所选期间至少有一次已确认发送的独立账号')+
 kpi('Pro 会员',num(s.members),'当前有效会员　<span>实时</span>','当前未停用、权益未暂停且会员尚未到期的账号')+
 kpi('账号直连率',percent(rate),comparison(rate,pct(s.priorRoutes),days,true),'每天至少一次直连出画的账号占比，跨日按人天计算')+
 kpi('中继流量',volume(bytes),comparison(bytes,traffic(s.priorRoutes),days),'实时中继与请求转发的应用数据字节数，不含网络协议开销')+'</div>'+
 '<section class="ledger-box overview-chart" aria-label="指标趋势">正在加载趋势图…</section>'+
 '<section id="growth-report" class="ledger-box growth-box">正在汇总经营数据…</section>'+
 '<div class="ledger-bottom"><section class="ledger-box audit-card"><header><h2>近期账户操作 <small>（近 '+days+' 天）</small></h2><a href="#audit">查看审计日志 '+glyph('chevron-right')+'</a></header><div class="ledger-table-scroll"><table><thead><tr><th>审计时间</th><th>操作人</th><th>对象</th><th colspan="2">动作</th></tr></thead><tbody>'+
 (s.log.slice(0,3).map(l=>'<tr><td>'+esc(beijing(l.At))+'</td><td>'+esc(l.Actor||'系统')+'</td><td>'+esc(l.User||'全局')+'</td><td>'+esc(l.Action)+'</td><td><span class="logged">● 已记录</span></td></tr>').join('')||'<tr><td colspan="5" class="no-audit">所选日期内暂无操作记录</td></tr>')+
 '</tbody></table></div></section><section class="ledger-box ticket-card"><h2>待处理支持</h2><div class="ticket-detail">'+glyph('headset')+'<div><strong><b>'+num(s.pending)+'</b> 条待处理工单</strong><p>其中 '+num(s.overdue)+' 条已超时（&gt; 4 小时）</p></div></div><a class="ledger-primary" href="#support">查看收件箱 '+glyph('chevron-right')+'</a></section></div>';
 watchOverviewCounts();
 const host=$('.overview-chart');
 const growth=loadGrowth(s);
 import('/console-kit/ledger/trends.js?v=1').then(({mountTrends})=>{
   if(!host.isConnected)return;
   trendView=mountTrends(host,s.days,metricNames,selectedMetric);
   growth.then(rows=>{if(host.isConnected)trendView.setGrowth(rows)});
 }).catch(()=>{if(host.isConnected)host.textContent='趋势图暂时无法加载，请刷新页面。'});
 const cards=[...document.querySelectorAll('#view .ledger-stat')];
 for(const [index,metric] of Object.keys(metricNames).entries()){
   const card=cards[index];card.tabIndex=0;card.setAttribute('role','button');
   card.setAttribute('aria-label','查看'+metricNames[metric]+'趋势');
   card.setAttribute('aria-pressed',String(metric===selectedMetric));
   card.onclick=()=>{selectedMetric=metric;cards.forEach(it=>it.setAttribute('aria-pressed',String(it===card)));
     trendView?.select(metric)};
   card.onkeydown=e=>{if(e.target===card && (e.key==='Enter'||e.key===' ')){e.preventDefault();card.click()}};
 }
 setTicketCount(s.pending);
}
let graphSource=null,graphObserver=null;
function drawGraph(s,bar,width,metric=bar?'traffic':'direct'){
 const title=metricNames[metric];
 const display=v=>v==null?'—':bar?volume(v):percent(v);
 graphSource=s;
 const daily=s.days,vs=daily.map(d=>bar?traffic(d):pct(d)),valid=vs.filter(v=>v!=null),top=valid.length?Math.max(...valid):0,low=valid.length?Math.min(...valid):0;
 const [scale,u]=unit(top),w=width||(bar?450:700),h=245,L=bar?43:65,R=12,T=13,B=29,W=w-L-R,H=h-T-B;
 let min=0,max=bar?1:100;
 if(bar&&top>0){const raw=top*1.08/6,power=10**Math.floor(Math.log10(raw));max=6*power*([1,2,2.5,5,10].find(n=>n*power>=raw)||10)}
 const y=v=>T+H*(max-v)/(max-min),x=i=>L+W*(bar||daily.length===1?(i+.5)/daily.length:.045+.91*i/(daily.length-1));
 let grid='',marks='',axis='',hits='',path='',started=false;
 const ticks=bar?6:5;
 for(let i=0;i<=ticks;i++){const v=min+(max-min)*i/ticks,yy=y(v);grid+='<path class="guide" d="M'+L+' '+yy+' H'+(w-R)+'"/><text class="tick" x="'+(L-9)+'" y="'+(yy+4)+'" text-anchor="end">'+(bar?(v/scale).toFixed(scale>1?2:0):v.toFixed(max-min<=5?2:0)+'%')+'</text>'}
 daily.forEach((d,i)=>{const v=vs[i],xx=x(i);
 const stride=Math.max(1,Math.ceil(daily.length/Math.max(2,Math.floor(W/58))));
 if(i===0||i===daily.length-1||(i%stride===0&&daily.length-1-i>=stride))axis+='<text class="tick" x="'+xx+'" y="'+(h-7)+'" text-anchor="middle">'+esc(d.date.slice(5))+'</text>';
 if(v==null){started=false;return}
 const yy=y(v),bw=Math.min(44,W/daily.length*.68);
 if(bar){marks+='<rect class="bar" rx="3" x="'+(xx-bw/2)+'" y="'+yy+'" width="'+bw+'" height="'+(T+H-yy)+'"/>';if(daily.length<=10&&W/daily.length>=48&&v>0)marks+='<text class="bar-label" x="'+xx+'" y="'+(yy-7)+'" text-anchor="middle">'+(v/scale).toFixed(scale===1?0:2)+'</text>'}
 else{path+=(started?'L':'M')+xx+','+yy+' ';started=true;marks+='<circle class="point" cx="'+xx+'" cy="'+yy+'" r="3.2"/>'}
 const label=d.date+' · '+(title+' '+display(v));
 hits+='<rect tabindex="0" role="img" aria-label="'+esc(label)+'" data-day="'+esc(d.date)+'" data-value="'+esc(label.split(' · ')[1])+'" data-left="'+(xx/w*100)+'" data-top="'+(yy/h*100)+'" class="hit" x="'+(xx-W/daily.length/2)+'" y="'+T+'" width="'+(W/daily.length)+'" height="'+H+'"/>';
 });
 const legend=bar?'合计　'+volume(traffic(s.routes))+'　<span>丨</span> 日均　'+volume(Math.round(traffic(s.routes)/daily.length)):'<i class="line-key"></i> 所选时段 '+percent(pct(s.routes))+'　<span>丨</span> 最高 '+percent(valid.length?top:null)+'　<span>丨</span> 最低 '+percent(valid.length?low:null);
 return '<section class="ledger-box graph-box"><header><h2>'+(bar?'中继流量（'+u+'）':title+'趋势')+' '+expl(bar?'按北京时间统计的每日中继应用流量':'每天至少一次直连出画的账号占比，缺少记录的日期留空')+'</h2><small>'+legend+'</small></header><div class="plot" data-metric="'+metric+'"><svg viewBox="0 0 '+w+' '+h+'" preserveAspectRatio="none" aria-label="'+('每日'+title)+'">'+grid+'<path class="axis" d="M'+L+' '+T+' V'+(T+H)+' H'+(w-R)+'"/>'+axis+'<path class="trend-path" d="'+path+'"/>'+marks+hits+'</svg><output hidden></output>'+(!valid.length?'<span class="graph-empty">该时段暂无记录</span>':'')+'</div></section>';
}
function bindGraphs(){graphObserver?.disconnect();const source=graphSource;
 graphObserver=new ResizeObserver(entries=>{for(const {target,contentRect} of entries){if(!target.isConnected||Math.abs((Number(target.dataset.w)||0)-contentRect.width)<1)continue;target.dataset.w=String(contentRect.width);
 const host=document.createElement('div');host.innerHTML=drawGraph(source,target.dataset.metric==='traffic',Math.max(200,contentRect.width),target.dataset.metric);target.querySelector('svg').replaceWith(host.querySelector('svg'))}});
 for(const plot of document.querySelectorAll('.plot')){
 graphObserver.observe(plot);const tip=plot.querySelector('output');const show=el=>{if(!el?.dataset.day)return;tip.innerHTML=esc(el.dataset.day)+'<br><b>'+esc(el.dataset.value)+'</b>';tip.style.left='clamp(74px,'+el.dataset.left+'%,calc(100% - 74px))';tip.style.top='clamp(52px,'+el.dataset.top+'%,92%)';tip.hidden=false};
 plot.onpointerover=e=>show(e.target);plot.onfocusin=e=>show(e.target);plot.onpointerleave=plot.onfocusout=()=>{tip.hidden=true};
}}
// A mostly empty time axis hides the days we can actually compare.
function accountTrend(s){
 const measured=s.days.filter(d=>pct(d)!=null);
 if(measured.length>=4)return drawGraph(s,false);
 const rows=measured.map(d=>{
  const value=pct(d);
  return `<div class="reach-day">
   <time datetime="${esc(d.date)}">${esc(d.date.slice(5))}</time>
   <small>${num(d.everDirect)} / ${num(d.viewers)} 个账号</small>
   <strong>${value.toFixed(1)}%</strong>
   <div aria-hidden="true"><i style="width:${Math.min(100,value)}%"></i></div>
  </div>`;
 }).join('');
 return `<section class="ledger-box reach-chart">
  <h2>每日账号直连率</h2>
  <div class="reach-days">${rows||'<small>所选时段暂无账号记录</small>'}</div>
  <small>${measured.length} / ${s.days.length} 天有记录 · 仅展示有数据的日期</small>
 </section>`;
}
function routeOutcome(s){
 const {viewers:n,firstDirect:first,everDirect:ever}=s.routes;
 const valid=n>0 && first>=0 && first<=ever && ever<=n;
 const bins=valid?[first,ever-first,n-ever]:[0,0,0];
 let offset=0;
 const arcs=bins.map((v,i)=>{
   const length=valid?v*100/n:0;
   const arc=length?`<circle class="seg${i}" pathLength="100" stroke-dasharray="${length} 100" stroke-dashoffset="-${offset}" />`:'';
   offset+=length;
   return arc;
 }).join('');
 const unit=s.days.length>1?'人天':'人';
 return `<section class="route-overview"><div class="ledger-box outcome">
 <h2>至少一次直连成功</h2>
 <div class="route-split"><div class="route-ring">
 <svg viewBox="0 0 110 110" aria-hidden="true"><circle class="seg2"/>${arcs}</svg>
 <strong>${valid?(100*ever/n).toFixed(1)+'%':'—'}</strong>
 <small>${valid?num(ever)+' / '+num(n)+' '+unit:'暂无记录'}</small></div>
 <dl>${['首次成功','重试成功','未见成功'].map((label,i)=>`<div><dt><i class="seg${i}"></i>${label}</dt><dd>${valid?num(bins[i]):'—'}</dd></div>`).join('')}</dl></div>
 <small>每天按账号去重 · ${s.days.length>1?'跨日重复计入':'仅计尝试过直连的账号'}</small>
 </div>${accountTrend(s)}</section>`;
}
function ledgerRoutes(s){
 const r=s.routes, avg=(us,n)=>n?(us/n/1000).toFixed(1)+' ms':'—';
 const stages='<div class="ledger-stats">'+
 kpi('等待电脑接单',avg(r.pickupUs,r.picked),num(r.picked||0)+' 次已接单','手机交互请求进入队列至电脑取走的平均耗时，排除附件')+
 kpi('等待电脑回复',avg(r.replyUs,r.replied),num(r.replied||0)+' 次已回复','电脑取走请求至网关收到回复的平均耗时，包括网络传输')+
 kpi('接单前超时',num(r.pickupTimeout||0),'次请求','网关等待超时前，电脑尚未取走请求，不计客户端主动取消')+
 kpi('接单后超时',num(r.replyTimeout||0),'次请求','电脑已取走请求，但未在原请求期限内回复')+'</div>';
 $("#view").innerHTML=routeOutcome(s)+monitorPanel()+`<section class="relay-detail">
 <div class="policy-tabs" role="group" aria-label="线路类型">
 <button data-policy="relay" aria-pressed="true">中转账号 <span id="relay-count">—</span></button>
 <button data-policy="direct" aria-pressed="false">直连账号 <span id="direct-count">—</span></button>
 </div>
 <div id="direct-pane" hidden>
 <div class="direct-tools"><input id="direct-filter" type="search" placeholder="搜索直连账号" aria-label="搜索直连账号"><p>近 16 秒有直连记录 · 每 5 秒刷新</p></div>
 <div class="relay-scroll"><div class="relay-head"><span>账号 · 观测时长</span><span>权益 · 实付</span><span>手机 · 电脑</span><span>最近上报</span></div>
 <div id="direct-diagnostics">正在采样</div></div>
 <p>账号数已去重，每台电脑单独一行。旧版可能只上报首帧，未列出不代表已断开。直连画面不经过服务器，无法统计其视频流量。</p>
 </div>
 <div id="relay-pane">
 <div class="relay-scroll"><div class="relay-head"><span>账号 · 线路时长</span><span>权益 · 实付</span><span>手机 · 电脑</span><span>画面下行</span><span>本轮直连</span></div>
 <div id="relay-diagnostics">正在采样</div></div>
 <p>按累计画面下行量排序，最多显示 50 条。旧版未分类的截图和协商回复计入画面请求。</p></div></section>`+
 '<details class="route-more"><summary>中转流量与每日明细</summary>'+drawGraph(s,true)+'<section class="ledger-box route-table"><h2>每日路由明细</h2><div class="ledger-table-scroll"><table><thead><tr>'+['日期','尝试直连','收到首帧','按尝试次数成功率','实时中继','请求转发'].map(k=>'<th>'+k+'</th>').join('')+'</tr></thead><tbody>'+s.days.slice().reverse().map(d=>'<tr>'+[d.date,num(d.attempt),num(d.direct),percent(attemptRate(d)),volume(d.ws),volume(d.rpc)].map(v=>'<td>'+esc(v)+'</td>').join('')+'</tr>').join('')+'</tbody></table></div></section></details>'+
 '<details class="route-more"><summary>连接诊断与首帧耗时</summary>'+directSummary(s)+openingSummary(s.days)+stages+'</details>';bindGraphs();setTicketCount(s.pending);
 const tabs=document.querySelectorAll('.relay-detail [data-policy]');
 for(const button of tabs)button.onclick=()=>{
   for(const item of tabs){
     item.setAttribute('aria-pressed',String(item===button));
     document.getElementById(item.dataset.policy+'-pane').hidden=item!==button;
   }
 };
 watchNetwork(s);
}
function setTicketCount(n){$("#ticket-count").textContent=num(n);$("#ticket-count").hidden=!n;$("#notification").classList.toggle('has-tickets',n>0)}
function ledgerSettings(){$("#view").innerHTML='<section class="panel"><h2>当前账户</h2><p>'+esc(identity.Name)+' · '+esc(roleNames[identity.Role])+'</p><p>外观设置保存在当前浏览器。使用顶栏的主题菜单可切换浅色、深色或跟随系统。</p><button id="settings-exit">退出登录</button></section>';$("#settings-exit").onclick=()=>$("#logout").click()}
function ledgerRoute(k){
 trendView?.dispose();trendView=null;
 document.querySelector('.overview-counts')?.remove();
 graphObserver?.disconnect();
 $("#crumb").textContent=nav[k];$("#ledger-tools").hidden=!["routes","overview","sponsors"].includes(k);
 $("#monogram").textContent=(identity.Name||'S').slice(0,1).toUpperCase();$("#notification").hidden=!visibleSections().includes('support');
 $("#operator-menu").hidden=true;$("#profile-trigger").setAttribute("aria-expanded","false");document.body.classList.remove("nav-open");$("#nav-toggle").setAttribute("aria-expanded","false");
 chooseRange(ledgerPeriod||lastDays(span));$("#ledger-span").value=ledgerPeriod?'custom':String(span);
}
function chooseRange(r){ledgerDraft=r;$("#ledger-range span").textContent=r.start+'　至　'+r.end}
function ledgerDialog(title,html){$("#ledger-dialog-title").textContent=title;$("#ledger-dialog-body").innerHTML=html;$("#ledger-dialog").showModal()}
function dateDialog(){
 const r=ledgerDraft||lastDays(7);ledgerDialog("统计日期",'<form id="choose-dates"><label>开始日期<input type="date" name="start" required value="'+r.start+'"></label><label>结束日期<input type="date" name="end" required max="'+lastDays(1).end+'" value="'+r.end+'"></label><p>按北京时间统计，最多可选 90 天。</p><button class="ledger-primary">应用日期</button></form>');
 $("#choose-dates").onsubmit=e=>{e.preventDefault();const f=e.target,a=f.elements.start.value,b=f.elements.end.value,d=(Date.parse(b)-Date.parse(a))/86400000;if(d<0||d>=90){f.querySelector('p').textContent="请选择连续 1 至 90 天，结束日期须晚于或等于开始日期。";return}ledgerPeriod={start:a,end:b};$("#ledger-dialog").close();route()};
}
function openFinder(){
 ledgerDialog("搜索工作台",'<input type="search" id="finder-input" maxlength="60" autocomplete="off" aria-label="搜索工作台" placeholder="输入账号、订单号、设备、工单或页面名称"><div id="finder-results" aria-live="polite"></div>');
 const input=$("#finder-input"),box=$("#finder-results");let version=0,delay;
 const draw=rows=>{box.replaceChildren();for(const [k,title,detail,query] of rows){const b=document.createElement('button');b.innerHTML='<span>'+esc(title)+'</span><small>'+esc(detail)+'</small>';b.onclick=()=>{$("#ledger-dialog").close();if(k==='accounts'){accountQuery=query||'';page=1;filter=''}if(k==='devices'||k==='transactions')ledgerRecordQuery=query||'';if(location.hash==='#'+k)route();else location.hash=k};box.append(b)}if(!rows.length)box.textContent="没有匹配结果"};
 const find=async(term,v)=>{const rows=visibleSections().filter(k=>nav[k].toLowerCase().includes(term.toLowerCase())).map(k=>[k,nav[k],'页面']);
 if(!term){draw(rows);return}
 try{const q=encodeURIComponent(term);const [users,devices,orders,tickets]=await Promise.all([request('accounts?q='+q),request('records/devices?q='+q),request('records/transactions?q='+q),request('support')]);if(v!==version||!input.isConnected)return;
 for(const r of users.Rows.slice(0,4))rows.push(['accounts',r.User,'账户',r.User]);
 for(const [k,res] of [['devices',devices],['transactions',orders]])for(const r of res.rows.slice(0,4))rows.push([k,r.Description||r.ID,nav[k],term]);
 for(const t of tickets.filter(t=>[t.Email,t.ID,t.Message].some(v=>String(v).toLowerCase().includes(term.toLowerCase()))).slice(0,4))rows.push(['support',t.Email||t.ID,'支持工单']);draw(rows)
 }catch(e){if(v===version&&input.isConnected)box.textContent=e.message}};
 input.oninput=()=>{const v=++version;clearTimeout(delay);delay=setTimeout(()=>find(input.value.trim(),v),220)};find('',0);input.focus();
}
document.addEventListener('DOMContentLoaded',()=>{
 const navLink=key=>document.querySelector('#ledger-nav a[href="#'+key+'"]');
 navLink('overview').after(navLink('routes'));
 navLink('phone-announcement').before(navLink('transactions'));
 $("#nav-toggle").onclick=()=>$("#nav-toggle").setAttribute('aria-expanded',String(document.body.classList.toggle('nav-open')));
 $("#ledger-range").onclick=dateDialog;$("#global-search").onclick=openFinder;
 $("#ledger-span").onchange=e=>{if(e.target.value==='custom'){dateDialog();e.target.value=ledgerPeriod?'custom':String(span)}else chooseRange(lastDays(Number(e.target.value)))};
 $("#run-query").onclick=()=>{const v=$("#ledger-span").value;if(v!=='custom'){span=Number(v);ledgerPeriod=null}route()};
 $("#ledger-help").onclick=()=>ledgerDialog('后台使用说明','<p>运营总览、路由指标和广告管理支持按北京时间筛选。选定周期后点击「查询」，点击总览指标切换趋势，悬停或轻触查看当日数值，拖动图底滑块查看区间统计。</p><p>在账户管理中搜索账号后可查看权益和设备。变更操作按团队角色授权，成功提交的变更可在审计日志追溯。</p>');
 $("#notification").onclick=()=>{location.hash='support'};document.querySelectorAll('[data-go]').forEach(b=>b.onclick=()=>location.hash=b.dataset.go);
 const menu=$("#operator-menu"),btn=$("#profile-trigger");btn.onclick=()=>{menu.hidden=!menu.hidden;btn.setAttribute('aria-expanded',String(!menu.hidden))};
 document.addEventListener('click',e=>{if(!menu.contains(e.target)&&!btn.contains(e.target)){menu.hidden=true;btn.setAttribute('aria-expanded','false')}});
 document.addEventListener('keydown',e=>{if(e.key==='Escape'&&!menu.hidden){menu.hidden=true;btn.setAttribute('aria-expanded','false');btn.focus()}});
});

// Aggregated only. Never export the overview's audit log or account details.
function funnelRate(a,b){return b?percent(100*a/b)+' · '+num(a)+' / '+num(b):'—'}
function openingSummary(days){
 const total={}, groups=new Map();
 function merge(obj,row){for(const [key,n] of Object.entries(row))if(Number.isSafeInteger(n)&&n>0)obj[key]=(obj[key]||0)+n}
 let peakUsers=0;
 for(const day of days||[]){
   let today=0;
   for(const [key,row] of Object.entries(day.experience||{})){
     if(!groups.has(key))groups.set(key,{peakUsers:0});
     const group=groups.get(key);
     merge(group,row);merge(total,row);
     // Each account belongs to just its first reported opening of the day.
     if(Number.isSafeInteger(row.users)&&row.users>0){
       group.peakUsers=Math.max(group.peakUsers,row.users);
       today+=row.users;
     }
   }
   peakUsers=Math.max(peakUsers,today);
 }
 const sum=field=>(days||[]).reduce((n,d)=>n+(Number.isSafeInteger(d[field])&&d[field]>0?d[field]:0),0);
 const down=sum('relayDownBytes'), minutes=sum('relayDeliveryUs')/6e7;
 const confirmed=sum('relayShownStarts'), streams=sum('relayStarts'), shownMinutes=sum('relayShownUs')/6e7;
 const shownMB=sum('relayShownBytes')/1e6, newMB=sum('relayNewBytes')/1e6, retained=sum('relayNew30');
 const volume=down>0?`<h3>中转画面与流量</h3>
 <p>中转视频下行 ${(down/1e6).toFixed(2)} MB　持续传输 ${minutes.toFixed(1)} 分钟　${minutes>=1?(down/1e6/minutes).toFixed(2)+' MB/分钟':'样本不足 1 分钟'}</p>
 ${confirmed?`<dl>
 <div><dt>确认出画后仍有传输</dt><dd>${num(confirmed)} / ${num(streams)} 条</dd></div>
 <div><dt>出画后每分钟下行</dt><dd>${shownMinutes>=1?(shownMB/shownMinutes).toFixed(2)+' MB':'不足 1 分钟'}</dd></div>
 <div><dt>新账号人均下行</dt><dd>${retained?(newMB/retained).toFixed(2)+' MB':'—'}</dd></div>
 </dl><p>确认出画后传输 ${shownMB.toFixed(2)} MB，累计 ${shownMinutes.toFixed(1)} 分钟。注册当天尝试直连、先由中转出画的样本共 ${newMB.toFixed(2)} MB，其中 ${num(retained)} 个账号连续传输满 30 秒。</p>`:'<p>尚无可匹配的出画后传输记录。</p>'}
 <details><summary>流量统计口径</summary>
 <p>总下行按实时画面通道成功写出的加密字节统计。新版 iPhone、iPad 确认显示后，只计同一连接后续的下行。跨日分开统计，同一连接相邻写入间隔超过 16 秒不计时。缺少回执、快速转直连都可能无法匹配。传输时长不能代表实际观看时长。</p>
 <p>新账号只计有明确注册日期、注册当天从首页打开画面时尝试直连并先由中转出画的样本，排除切窗和恢复。按这些样本出画后的下行总量，除以连续传输满 30 秒的去重账号数。未计协议开销，不能据此推算新增用户数或运营商账单。</p></details>`:'';
 if(!total.start)return '<section class="ledger-box growth-box"><h2>单次打开体验</h2><p>本时段尚无新版手机的显示回执。</p>'+volume+'</section>';
 function quantile(row,q,prefix="ms",count=row.shown){
   let cumulative=0;
   for(const k of Object.keys(row).filter(k=>k.startsWith(prefix)&&/^\d+$/.test(k.slice(prefix.length))).sort((a,b)=>+a.slice(prefix.length)-b.slice(prefix.length))){
     cumulative+=row[k];if(cumulative>=Math.ceil(count*q))return '≤ '+num(+k.slice(prefix.length))+' ms';
   }
   return '—';
 }
 // Bucket counts can be missing on older builds. Never compute a
 // percentile from only the faster, timed fraction of a phase.
 function phaseTime(row,key,q){
   const count=row[key], prefix=key+'Ms';
   if(!count)return '—';
   const timed=Object.keys(row).filter(k=>k.startsWith(prefix)&&/^\d+$/.test(k.slice(prefix.length)))
     .reduce((sum,k)=>sum+row[k],0);
   return timed===count?quantile(row,q,prefix,count):'—';
 }
 const phases=[['signal','信令返回'],['pair','候选对可用'],['channel','通道就绪'],['packet','直连首包'],['frame','收到完整帧'],['decode','确认解码'],['visible','直连显示']];
 const timings=phases.map(([key,label])=>'<tr>'+[label,num(total[key]||0),phaseTime(total,key,.5),phaseTime(total,key,.95)]
   .map(v=>'<td>'+esc(v)+'</td>').join('')+'</tr>').join('');
 const rate=row=>funnelRate(row.first||0,row.start||0);
 const reconnectRate=row=>row.observed30?funnelRate(row.interrupted30||0,row.observed30):'—';
 const coverage=row=>row.directObservation?funnelRate(row.observed30||0,row.directObservation):'—';
 const recovery=row=>row.relayFirst?funnelRate(row.promoted||0,row.relayFirst):'—';
 const translated={ios:'iPhone',ipad:'iPad',android:'安卓',windows:'Windows',macos:'Mac',unknown:'未知',cold:'冷启动',warm:'预热',open:'打开',resume:'恢复',switch:'切窗',cell:'蜂窝',wifi:'Wi-Fi',other:'其他',wired:'有线',hd:'高清',auto:'自动',smooth:'流畅',responsive:'响应优先',original:'原画'};
 const body=Array.from(groups).sort((a,b)=>b[1].start-a[1].start).map(([key,r])=>{
   const name=key.split('.').map(k=>translated[k]||k).join(' ');
   return '<tr>'+[name,num(r.peakUsers),funnelRate(r.firstUsers||0,r.users||0),num(r.start),num(r.attempt||0),rate(r),num(r.shown||0),quantile(r,.5),quantile(r,.95),phaseTime(r,'channel',.95),phaseTime(r,'visible',.95),recovery(r),reconnectRate(r),coverage(r),num(r.freeze||0),r.gapEvents?num(r.gapEvents):r.freeze?"—":"0"].map(v=>'<td>'+esc(v)+'</td>').join('')+'</tr>';
 }).join('');
 const n=k=>num(total[k]||0);
 return `<section class="ledger-box growth-box"><header><h2>单次打开体验</h2><small>按手机每次选择画面统计，重试归入同一次打开</small></header>
 <dl>${growthCells([['首轮直连先出画',rate(total)],['首帧 P50',quantile(total,.5)],['首帧 P95',quantile(total,.95)]])}</dl>
 <p>中转先出画后转直连　${esc(recovery(total))}　切回直连 P50　${esc(quantile(total,.5,"promotedMs",total.promoted))}　P95　${esc(quantile(total,.95,"promotedMs",total.promoted))}</p>
 ${volume}<p>每天首次上报的打开中，首轮直连先出画 ${n('firstUsers')} / ${n('users')} 人天。跨日可重复。单日最多 ${num(peakUsers)} 个不同账号，${peakUsers>=200?'已达到 200 个账号的整体参考量，仍需按版本和网络分组比较':'未达到单日 200 个账号的参考量'}。</p>
 <p>直连先出画后，30 秒内重新建连　${esc(reconnectRate(total))}　可判定比例　${esc(coverage(total))}</p>
 <p>打开 ${n('start')} 次　已显示 ${n('shown')} 次　直连显示 ${n('visible')} 次　中转显示 ${n('relayVisible')} 次　取消 ${n('cancel')} 次　权限拒绝 ${n('denied')} 次　超时 ${n('timeout')} 次</p>
 <details><summary>查看直连各阶段耗时</summary>
 <div class="ledger-table-scroll"><table><thead><tr><th>从选择画面到</th><th>已上报次数</th><th>P50</th><th>P95</th></tr></thead><tbody>${timings}</tbody></table></div>
 <p>每项都是从选择画面起算的累计时间，包含稍后转为直连的样本。各阶段上报量可能不同，分位数不能相减。时间记录不全时显示 —。</p>
 <p>显示未确认 ${n('renderUnknown')}　采集报错 ${n('captureError')}　未收包 ${n('noPacket')}　组帧未完成 ${n('frameIncomplete')}　解码报错 ${n('decodeError')}</p>
 </details>
 <details><summary>查看手机与电脑版本、网络及画质分组</summary>
 <div class="ledger-table-scroll"><table><thead><tr>${['组合','单日最多账号','每日首次直连先出画','打开','协商','首轮先出画','已显示','首帧 P50','首帧 P95','通道就绪 P95','直连显示 P95','中转转直连','直连 30 秒内重连','可判定比例','有停顿的打开','停顿次数'].map(k=>'<th>'+k+'</th>').join('')}</tr></thead><tbody>${body}</tbody></table></div>
 <p>重连率仅统计直连先出画、且已报告重新建连或观察满 30 秒的打开。提前结束且未报告重连的 ${num((total.directObservation||0)-(total.observed30||0))} 次暂无法判定。换网交接也可能重新建连。旧数据缺少观察标记，单独保留全部线路重连计数 ${n('reconnect')} 次。</p>
 <p>分位数为已显示样本的分桶上界。首次出画后观察满 30 秒 ${n('complete30')} 次，较高热状态 ${n('thermal')} 次。中转转直连按先看到中转画面、后看到直连画面的比例统计，时间从中转首次显示算起。新版从操作开始计时，等待下一帧超过 500 ms 记一次停顿，结束观察时仍在等待也计入，连续操作合并，每次打开最多 8 次。苹果端按可见帧提交、安卓端按渲染回执统计。旧版按帧间隔统计，请按版本比较。两条线路可同时计入，缺报不补算。</p></details></section>`;
}
function directSummary(s){
 const r=s.routes;
 if(!('viewers' in r))return '';
 const ice=Object.keys(r).filter(k=>k==='ice'||k.startsWith('ice_')).reduce((n,k)=>n+r[k],0);
 const samples=r.under1s+r.under3s+r.under8s+r.slow;
 const unknown=Math.max(0,r.attempt-r.direct-ice-r.gather-r.signal-r.media);
 return `<section class="ledger-box growth-box">
 <header><h2>直连体验</h2><small>按北京时间逐日去重，多日合计为账号人天</small></header>
 <dl>${growthCells([['当天首次尝试成功',funnelRate(r.firstDirect,r.viewers)],['当天至少成功一次',funnelRate(r.everDirect,r.viewers)],['首帧回报用时小于 3 秒',funnelRate(r.under1s+r.under3s,samples)]])}</dl>
 <p>观测到远控 ${r.remoteActive?num(r.remoteActive)+" 人天":"—"}　·　当天首次失败、后来成功 ${r.viewers?num(r.everDirect-r.firstDirect)+" 人天":"—"}</p>
 <details><summary>查看失败阶段与统计范围</summary>
 <p>候选收集 ${num(r.gather)}　协商 ${num(r.signal)}　ICE 建连 ${num(ice)}　画面启动 ${num(r.media)}　无结果 ${num(unknown)}</p>
 <p>两端有公网映射仍失败 ${num(r.ice_bothMap)}　手机缺映射 ${num(r.ice_phoneMap)}　电脑缺映射 ${num(r.ice_hostMap)}　双方缺映射 ${num(r.ice_noMap)}　地址族不匹配 ${num(r.ice_family)}　数据通道 ${num(r.ice_channel)}</p>
 <p>按服务端收到的尝试和首帧回报计时，包含上报延迟。按次失败仅计有上报的阶段。无结果包含旧版、主动取消、进行中或丢失上报。新增指标从部署起采集，首日为部分数据，历史未采集时段不补算。</p></details></section>`;
}
function growthCells(items){
 return items.map(([k,v])=>'<div><dt>'+esc(k)+'</dt><dd>'+esc(v)+'</dd></div>').join('')
}
async function loadGrowth(s){
 const box=document.getElementById('growth-report');
 if(!box)return;
 const period={start:s.days[0].date,end:s.days.at(-1).date};
 try{
  const g=await request('overview?growth=1&'+new URLSearchParams(period));
  if(!box.isConnected)return;
  const add=f=>g.Days.reduce((n,d)=>n+f(d),0);
  const rate=f=>funnelRate(add(d=>f(d).Hits),add(d=>f(d).Eligible));
  const money=m=>Object.entries(m).sort().map(([k,n])=>k+' '+(n/1000).toFixed(2)).join('  ·  ')||'—';
  const orders=add(d=>d.PaidOrders),invited=add(d=>d.Invited);
  const amounts=Object.create(null);
  for(const day of g.Days)for(const [k,v] of Object.entries(day.Gross))amounts[k]=(amounts[k]||0)+v;
  box.innerHTML=`<header><h2>经营与留存</h2><button type="button">导出每日数据 ↓</button></header>
  <dl>${growthCells([['期间付费账号',num(g.PeriodPayers)],['实付订单 · 其中买断',num(orders)+' · '+num(add(d=>d.Lifetime))],['注册首 7 天付费',rate(d=>d.Pay7)],['次日远控',rate(d=>d.Remote.D1)],['第 7 天远控',rate(d=>d.Remote.D7)],['第 30 天远控',rate(d=>d.Remote.D30)],['到期续费估算',rate(d=>d.Renew7)],['填码后激活',funnelRate(add(d=>d.Activated),invited)],['填码后付费',funnelRate(add(d=>d.InvitedPaid),invited)]])}</dl>
  <p>期间交易额　${esc(money(amounts))}</p><p>当前 Apple 订阅月化估算　${esc(money(g.MRR))}</p>
  <details><summary>查看发送留存和统计口径</summary>
  <dl>${growthCells([['次日发送',rate(d=>d.D1)],['第 7 天发送',rate(d=>d.D7)],['第 30 天发送',rate(d=>d.D30)]])}</dl>
  <p>发送按注册日分组，远控按回访日分组，统计当天有直连首帧回报或实时中转下行的账号。只统计已完整观察的日期。— 表示缺少样本。当前有 ${num(g.UncertainRegistration)} 个账号缺少精确注册时间，未纳入分组。</p>
  <p>仅计确认正金额订单，排除礼品码、已撤销、仅核验权益和缺交易日期的记录。续费按原订阅到期前 24 小时至到期后 7 天内下一笔 Apple 续费估算。月化按当前有效 Apple 订阅分币种折月，不含永久买断，未扣平台费和税费。</p></details>`;
  box.querySelector('button').onclick=()=>{
   const file=new Blob([JSON.stringify({growth:g,routes:s.days},null,2)],{type:'application/json'});
   const a=document.createElement('a');a.href=URL.createObjectURL(file);a.download='Sharkode-'+period.start+'-'+period.end+'.json';a.click();
   setTimeout(()=>URL.revokeObjectURL(a.href),10000)
  };
  return g.Days;
 }catch(e){box.textContent='经营数据暂不可用，请重新查询。'}
}
