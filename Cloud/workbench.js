let identity;
const roleNames={owner:"负责人",editor:"内容编辑",reviewer:"审核员",support:"客服"};
const stages={draft:"草稿",review:"待审核",ready:"待发布",published:"已发布",archived:"回收站"};
function visibleSections(){
  if(identity.Role==="owner")return Object.keys(nav).sort((a,b)=>a==="overview"?-1:b==="overview"?1:0);
  return identity.Role==="support"?["accounts","devices","support","settings"]:["editorial","settings"];
}
function workspaceForm(title,html,submit){
  const dialog=$("#workspace-dialog");
  $("#workspace-title").textContent=title;
  $("#workspace-status").textContent="";
  $("#workspace-form").innerHTML='<form>'+html+'</form>';
  dialog.showModal();
  const form=$("#workspace-form form");
  form.onsubmit=async event=>{
    event.preventDefault();
    const button=event.submitter;
    if(!button || button.disabled)return;
    button.disabled=true;form.dataset.pending="true";dialog.querySelector(".drawer-head button").disabled=true;
    try{await submit(Object.fromEntries(new FormData(form)),button.value);dialog.close();await route();}
    catch(error){$("#workspace-status").textContent=error.message;}
    finally{button.disabled=false;delete form.dataset.pending;dialog.querySelector(".drawer-head button").disabled=false;}
  };
}
function teamPanel(rows){
  $("#view").innerHTML='<div class="panel-heading"><p>每位同事使用自己的账号。更改角色、停用或重设密码后，原会话失效。</p><button id="invite" class="primary">添加成员</button></div><div class="table-wrap"><table><thead><tr><th>团队账号</th><th>角色</th><th>状态</th><th>管理</th></tr></thead><tbody>'+
    rows.map((u,i)=>'<tr><td>'+esc(u.Name)+'</td><td>'+roleNames[u.Role]+'</td><td>'+(u.Disabled?'已停用':'可登录')+'</td><td>'+(u.Role==='owner'?'主账号':'<button data-edit="'+i+'">编辑</button>')+'</td></tr>').join("")+'</tbody></table></div>';
  function edit(u){
    workspaceForm(u.Name?'编辑成员':'添加成员','<label>账号<input name="Name" required pattern="[a-z][a-z0-9._\\-]{2,39}" value="'+esc(u.Name)+'" '+(u.Name?'readonly':'')+' placeholder="如 studio.editor"></label><label>角色<select name="Role">'+["support","editor","reviewer"].map(r=>'<option value="'+r+'" '+(r===u.Role?'selected':'')+'>'+roleNames[r]+'</option>').join("")+'</select></label><label>'+(u.Name?'重设密码（留空保留）':'登录密码')+'<input type="password" name="Password" autocomplete="new-password" minlength="14" maxlength="128" '+(u.Name?'':'required')+'></label><label class="toggle"><input name="Disabled" type="checkbox" '+(u.Disabled?'checked':'')+'>停用登录</label><button class="primary">保存成员</button>',
      data=>request("team",{...data,Disabled:data.Disabled==="on",Version:u.Version||0}));
  }
  $("#invite").onclick=()=>edit({Name:""});
  $("#view").querySelectorAll("[data-edit]").forEach(b=>b.onclick=()=>edit(rows[Number(b.dataset.edit)]));
}
let channelFilter="", editorialQuery="", editorialTrash=false;
function editorialPanel(rows){
  const canWrite=identity.Role!=="reviewer";
  const visible=rows.filter(p=>(!channelFilter||p.Channel===channelFilter)&&[p.ID,p.Title,p.Copy].some(v=>String(v||"").toLowerCase().includes(editorialQuery.toLowerCase())));
  const channels=["抖音","小红书","X"];
  $("#view").innerHTML='<div class="panel-heading"><div class="editor-filters"><input type="search" aria-label="搜索内容" placeholder="搜索标题、正文或编号" id="editor-q" value="'+esc(editorialQuery)+'"><button id="editor-trash" aria-pressed="'+editorialTrash+'">'+(editorialTrash?'返回排期':'回收站')+'</button></div><label>渠道<select id="channel-filter"><option value="">全部渠道</option>'+channels.map(c=>'<option '+(channelFilter===c?'selected':'')+'>'+c+'</option>').join("")+'</select></label>'+(canWrite?'<button class="primary" id="new-post">新建草稿</button>':'')+'</div><div class="board">'+
    Object.entries(stages).filter(([key])=>(key==='archived')===editorialTrash).map(([key,label])=>{const cards=visible.filter(p=>p.Stage===key).sort((a,b)=>b.Updated-a.Updated||a.ID.localeCompare(b.ID));
      return '<section><h2>'+label+' <small>'+cards.length+'</small></h2>'+cards.map(p=>'<button class="story" data-post="'+esc(p.ID)+'"><small>'+esc(p.Channel)+' · '+esc(p.ID)+'</small><strong>'+esc(p.Title)+'</strong><span>'+esc((p.Planned?p.Planned+" · ":"")+(p.Author||"待认领"))+'</span></button>').join("")+(cards.length?'':'<p>暂无内容</p>')+'</section>';}).join("")+'</div>';
  $("#editor-q").oninput=e=>{editorialQuery=e.target.value;clearTimeout(timer);timer=setTimeout(()=>{editorialPanel(rows);$("#editor-q").focus()},250)};
  $("#editor-trash").onclick=()=>{editorialTrash=!editorialTrash;editorialPanel(rows)};
  $("#channel-filter").onchange=e=>{channelFilter=e.target.value;editorialPanel(rows)};
  function edit(p){
    const writing=p.Stage==="draft"&&canWrite, review=p.Stage==="review"&&p.Author!==identity.Name&&identity.Role!=="editor";
    const readonly=writing?"":"readonly";
    const assets=(p.Asset||"").split(",").filter(Boolean).map(file=>'<a download href="assets/'+encodeURIComponent(file)+'">'+esc(file)+'</a>').join(" ");
    let actions="";
    if(writing)actions='<button value="save">保存草稿</button><button class="primary" value="submit">提交审核</button>';
    if(writing&&(p.Version||p.Asset))actions+='<button value="archive" formnovalidate>移入回收站</button>';
    if(p.Stage==="archived"&&canWrite)actions='<button value="restore">恢复草稿</button>'+(identity.Role==="owner"?'<button value="delete">永久删除</button>':'');
    if(review)actions='<label>审核意见<textarea name="Feedback"></textarea></label><button value="return">退回修改</button><button value="approve" class="primary">通过审核</button>';
    if(p.Stage==="ready")actions='<label>已发布的原帖链接<input type="url" name="URL" required></label><button value="published" class="primary">登记发布</button>';
    if(p.Stage==="published")actions='<a href="'+esc(p.URL)+'" target="_blank" rel="noopener">查看原帖 ↗</a><fieldset><legend>发布后 48 小时累计数据</legend>'+Object.entries({Views:"浏览",Saves:"收藏",Replies:"评论",Visits:"可归因访问"}).map(([k,v])=>'<label>'+v+'<input type="number" name="'+k+'" required min="0" max="1000000000" value="'+Number(p[k]||0)+'"></label>').join("")+'</fieldset><button value="measure">保存数据</button>';
    workspaceForm(p.Version||p.Asset?stages[p.Stage]:"新建草稿",'<label>渠道<select name="Channel" '+(writing?'':'disabled')+'>'+channels.map(c=>'<option '+(c===p.Channel?'selected':'')+'>'+c+'</option>').join("")+'</select></label><label>计划发布日期<input type="date" name="Planned" value="'+esc(p.Planned)+'" '+readonly+'></label><label>标题<input name="Title" required maxlength="100" '+readonly+' value="'+esc(p.Title)+'"></label><label>发布正文<textarea name="Copy" rows="6" maxlength="3000" required '+readonly+'>'+esc(p.Copy)+'</textarea></label>'+(assets?'<div class="assets"><strong>素材下载</strong>'+assets+'</div>':'')+(p.Feedback?'<p>审核意见 · '+esc(p.Feedback)+'</p>':'')+actions,
      async(data,action)=>{if(action==="delete"&&!confirm("永久删除这份草稿？删除后无法恢复。"))throw Error("已取消删除");return request("editorial",{...data,Channel:data.Channel||p.Channel,ID:p.ID,Action:action,Version:p.Version||0,...Object.fromEntries(["Views","Saves","Replies","Visits"].map(k=>[k,Number(data[k]||0)]))})});
  }
  if(canWrite)$("#new-post").onclick=()=>edit({ID:crypto.randomUUID(),Stage:"draft",Channel:channelFilter||"抖音"});
  $("#view").querySelectorAll("[data-post]").forEach(b=>b.onclick=()=>edit(rows.find(p=>p.ID===b.dataset.post)));
}
