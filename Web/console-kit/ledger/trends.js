import {init,graphic} from '../vendor/echarts-6.1.0/charts.js';

const fmt=(n,digits=2)=>n==null?'—':n.toLocaleString('zh-CN',{maximumFractionDigits:digits});
const signed=(n,f=fmt)=>n==null?'—':(n>0?'+':'')+f(n);
const dateLabel=d=>d.slice(5).replace('-','/');
const average=a=>a.length?a.reduce((sum,n)=>sum+n,0)/a.length:null;
const valueAt=(row,key)=>{
  if(key==='traffic')return (row.ws||0)+(row.rpc||0);
  if(key==='direct')return row.viewers&&Number.isFinite(row.everDirect)?100*row.everDirect/row.viewers:null;
  return row[key]??null;
};

// Never impute a missing snapshot, or infer registrations from account balances.
export function seriesRows(days,key,registrations){
  return days.map((day,i)=>{
    const value=valueAt(day,key),previous=i?valueAt(days[i-1],key):null;
    const delta=value==null||previous==null?null:value-previous;
    const rate=delta==null||!previous?null:100*delta/previous;
    return {date:day.date,value,delta,rate,added:registrations.get(day.date)??null};
  });
}

// At a glance the cards show direction only. Do not join gaps in daily snapshots.
function showMiniTrends(host,days,keys){
  const cards=host.parentElement.querySelectorAll('.ledger-stat');
  keys.forEach((metric,i)=>{
    const values=days.map(day=>valueAt(day,metric));
    if(values.length<4||values.some(v=>v==null))return;
    const low=Math.min(...values),range=Math.max(...values)-low;
    if(!range)return;
    const points=values.map((n,j)=>[2+76*j/(values.length-1),25-22*(n-low)/range].map(v=>v.toFixed(1)).join(',')).join(' ');
    cards[i].insertAdjacentHTML('beforeend',`<svg class="trend-mini" viewBox="0 0 80 28" aria-hidden="true">
      <polyline points="${points}" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" fill="none"/>
    </svg>`);
  });
}

export function mountTrends(host,days,names,initial){
  showMiniTrends(host,days,Object.keys(names));
  let key=initial,mode='value',rows=[],registrations=new Map(),loading=true;
  let left=0,right=days.length-1;
  host.innerHTML=`
    <header><div><h2></h2><small class="trend-range"></small></div>
      <div class="trend-switch" role="group" aria-label="趋势视图">
        <button data-view="value">趋势</button><button data-view="rate">日变化率</button><button data-view="table">每日明细</button>
      </div>
    </header>
    <dl class="trend-totals" aria-live="polite"></dl>
    <div class="trend-canvas" role="img"></div>
    <div class="trend-table" hidden></div>
    <div class="trend-foot"><span></span><button type="button">重置区间</button></div>`;
  const find=sel=>host.querySelector(sel),plot=find('.trend-canvas'),table=find('.trend-table');
  const reset=find('.trend-foot button');
  const chart=init(plot,null,{renderer:'canvas'});
  const scales=[[1e12,'TB'],[1e9,'GB'],[1e6,'MB'],[1e3,'KB'],[1,'B']];
  const size=n=>{
    const [scale,u]=scales.find(([s])=>Math.abs(n)>=s)||scales.at(-1);
    return fmt(n/scale)+' '+u;
  };
  const format=n=>n==null?'—':key==='direct'?fmt(n)+'%':key==='traffic'?size(n):fmt(n);
  const diff=n=>signed(n,key==='direct'?v=>fmt(v)+' 个百分点':format);
  const rate=n=>signed(n,v=>fmt(v)+'%');
  const title=()=>key==='active'?'每日发送用户':names[key];
  function summary(){
    const slice=rows.slice(left,right+1);
    const values=slice.map(r=>r.value).filter(Number.isFinite);
    const changes=slice.slice(1).filter(r=>r.delta!=null);
    const first=slice[0].value,last=slice.at(-1).value;
    const net=first==null||last==null||slice.length===1?null:last-first;
    const registered=key==='accounts'&&slice.every(r=>r.added!=null);
    const peak=registered?slice.reduce((best,r)=>r.added>best.added?r:best):null;
    const pace=changes.length?changes.filter(r=>r.delta>0).length+' / '+changes.length+' 天':'—';
    const cells=registered?[
      ['区间新增注册',fmt(slice.reduce((n,r)=>n+r.added,0))+' 人'],
      ['日均新增',fmt(average(slice.map(r=>r.added)),1)+' 人'],
      ['单日新增峰值',fmt(peak.added)+' 人',peak.added?dateLabel(peak.date):''],
      ['有新增的天数',slice.filter(r=>r.added>0).length+' / '+slice.length+' 天']
    ]:[
      ['区间末值',format(last)],['首末变化',diff(net)],['日均值',format(average(values))],['上涨天数 / 可比天数',pace]
    ];
    find('.trend-totals').innerHTML=cells.map(([label,value,when])=>
      '<div><dt>'+label+'</dt><dd>'+value+(when?'<small>'+when+'</small>':'')+'</dd></div>').join('');
    find('.trend-range').textContent=slice[0].date+' 至 '+slice.at(-1).date+'  ·  '+slice.length+' 天';
    reset.disabled=left===0&&right===rows.length-1;
    const note=key==='accounts'?(registered?'新增按明确注册日期计，存量优先使用当日快照。':loading?'正在读取新增注册…':'新增数据不可用，当前仅展示账号存量。'):
      key==='active'?'每日发送用户按天去重，期间人数按整个查询区间去重。':
      key==='direct'?'按当日尝试直连的账号计算，变化量以百分点表示。':
      key==='traffic'?'按天汇总实时中继和请求转发流量。':'使用每日快照，缺少记录的日期留空。';
    find('.trend-foot span').textContent=note+(mode==='rate'?' 前值为零或缺失时不计算变化率。':mode==='table'?' 较前日按相邻自然日计算。':' 拖动图底滑块选择日期。');
  }
  function detail(r){
    const list=[[title(),format(r.value)]];
    if(key==='accounts')list.push(['新增注册',fmt(r.added)]);
    list.push(['较前日',diff(r.delta)],['日变化率',rate(r.rate)]);
    return list;
  }
  function draw(){
    if(!host.isConnected)return;
    const dark=document.documentElement.dataset.theme==='dark',compact=host.clientWidth<610;
    const blue=dark?'#86adff':'#275ee6',mint=dark?'#51c4ae':'#16a38c';
    const muted=dark?'#b5bcc9':'#687184',grid=dark?'#393c43':'#e7ebf1';
    const gradient=(c,a,b)=>new graphic.LinearGradient(0,0,0,1,[{offset:0,color:c+a},{offset:1,color:c+b}]);
    const reg=key==='accounts',rates=mode==='rate',both=reg&&!rates&&rows.some(r=>r.added!=null);
    const selected=rows.slice(left,right+1);
    const noData=!selected.some(r=>r[rates?'rate':'value']!=null || both&&r.added!=null);
    const main=rates?'日变化率':both?'注册总数（左轴）':title();
    find('h2').textContent=title()+'趋势';
    plot.dataset.metric=key;
    plot.setAttribute('aria-label',main+'，可切换到每日明细查看数据');
    for(const btn of host.querySelectorAll('[data-view]'))btn.setAttribute('aria-pressed',String(btn.dataset.view===mode));
    summary();
    plot.hidden=mode==='table';
    table.hidden=!plot.hidden;
    if(plot.hidden){
      table.innerHTML='<table><thead><tr><th>日期</th>'+detail(rows[0]).map(([name])=>'<th>'+name+'</th>').join('')+'</tr></thead><tbody>'+
        selected.reverse().map(r=>'<tr><td>'+r.date+'</td>'+detail(r).map(([,value])=>'<td>'+value+'</td>').join('')+'</tr>').join('')+'</tbody></table>';
      return;
    }
    chart.resize();
    const line={type:'line',name:main,data:rows.map(r=>r.value),symbol:'circle',symbolSize:7,
      showAllSymbol:true,showSymbol:selected.length<=32||selected.some(r=>r.value==null),
      lineStyle:{width:2.8,color:blue},itemStyle:{color:blue,borderWidth:1.5,borderColor:dark?'#202328':'white'},
      areaStyle:{color:gradient(blue,'38','02')},emphasis:{scale:1.55},z:4};
    const bars={type:'bar',name:rates?main:'新增注册（右轴）',yAxisIndex:both?1:0,barMaxWidth:38,barWidth:'48%',
      data:rows.map(r=>rates?r.rate:r.added),itemStyle:{borderRadius:[4,4,0,0],
        color:p=>p.value<0?'#df795e':gradient(mint,'df','56')},emphasis:{itemStyle:{opacity:.8}}};
    const label=n=>rates?fmt(n)+'%':format(n);
    const axis={type:'value',splitNumber:4,axisLabel:{color:muted,fontSize:11,formatter:label},
      scale:!rates,minInterval:!rates&&key!=='direct'?1:0,splitLine:{lineStyle:{color:grid,type:'dashed'}}};
    chart.setOption({
      animationDuration:matchMedia('(prefers-reduced-motion: reduce)').matches?0:320,
      color:[blue,mint],textStyle:{fontFamily:'-apple-system, BlinkMacSystemFont, "PingFang SC", sans-serif'},
      grid:{top:51,right:compact?6:18,left:compact?4:14,bottom:65,containLabel:true},
      legend:{top:2,left:'center',itemGap:20,itemWidth:18,itemHeight:9,textStyle:{color:muted},selectedMode:false,
        data:both?[main,{name:'新增注册（右轴）',itemStyle:{color:mint}}]:[main]},
      graphic:noData?[{type:'text',left:'center',top:'42%',style:{fill:muted,text:'所选日期暂无可用数据',fontSize:14}}]:[],
      tooltip:{trigger:'axis',confine:true,transitionDuration:0,axisPointer:{type:'line',lineStyle:{color:muted,type:'dashed'}},
        backgroundColor:dark?'#292c31':'#fff',borderColor:grid,padding:[12,16],textStyle:{color:dark?'#fff':'#171e2c'},
        formatter:params=>{
          const r=rows[params[0]?.dataIndex];
          if(!r)return '';
          return '<strong>'+r.date+'</strong>'+detail(r).map(([n,v])=>'<div style="display:flex;justify-content:space-between;gap:24px;font-size:13px;margin-top:5px"><span>'+n+'</span><b>'+v+'</b></div>').join('');
        }},
      xAxis:{type:'category',data:rows.map(r=>r.date),axisTick:{show:false},axisLine:{lineStyle:{color:grid}},
        axisLabel:{formatter:dateLabel,color:muted,margin:13,hideOverlap:true,fontSize:11}},
      yAxis:both?[axis,{type:'value',position:'right',min:0,minInterval:1,splitNumber:4,splitLine:{show:false},axisLabel:{color:mint,fontSize:11}}]:[axis],
      series:rates?[bars]:both?[line,bars]:[line],
      dataZoom:[{type:'slider',show:days.length>1,startValue:left,endValue:right,filterMode:'filter',realtime:true,
        left:compact?10:24,right:compact?10:24,bottom:5,height:26,brushSelect:true,
        labelFormatter:(_,date)=>dateLabel(String(date)),borderColor:grid,backgroundColor:dark?'#25272b':'#f7f9fc',
        fillerColor:blue+'19',handleIcon:'path://M3 0H10Q13 0 13 3V23Q13 26 10 26H3Q0 26 0 23V3Q0 0 3 0Z M5 8V18H4V8Z M9 8V18H8V8Z',handleSize:'108%',handleStyle:{color:blue,borderColor:blue},
        moveHandleSize:0,textStyle:{color:muted},dataBackground:{lineStyle:{color:blue},areaStyle:{color:blue,opacity:.12}}}]
    },{notMerge:true});
  }
  chart.on('datazoom',()=>{
    const zoom=chart.getOption().dataZoom[0];
    left=Math.round(zoom.start*(days.length-1)/100);
    right=Math.round(zoom.end*(days.length-1)/100);
    summary();
  });
  function select(metric){
    key=metric;
    rows=seriesRows(days,key,registrations);
    draw();
  }
  reset.onclick=()=>{left=0;right=days.length-1;draw()};
  host.querySelector('.trend-switch').onclick=e=>{
    if(!e.target.dataset.view)return;
    mode=e.target.dataset.view;
    draw();
  };
  const resize=new ResizeObserver(()=>{if(!plot.hidden)chart.resize()});
  resize.observe(host);
  const theme=new MutationObserver(draw);
  theme.observe(document.documentElement,{attributes:true,attributeFilter:['data-theme']});
  select(key);
  return {select,setGrowth(data){
    loading=false;
    registrations=new Map((data||[]).map(d=>[d.Date,d.Registered]));
    if(key==='accounts')select(key);
  },dispose(){resize.disconnect();theme.disconnect();chart.dispose()}};
}
