// Native inputs own submission, validation and the console's change handlers.
(() => {
  const value = Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value');
  const handles = new WeakMap();
  let serial = 0;
  function attach(select) {
    if (select.tomselect || !window.TomSelect) return;
    const parent = select.closest('label');
    const name = select.getAttribute('aria-label') || (parent && Array.from(parent.childNodes)
      .filter(n => n.nodeType === Node.TEXT_NODE).map(n => n.textContent).join('').trim()) || select.name;
    // A combobox and its hidden native select must not share an implicit wrapping label.
    if (parent && parent.contains(select)) {
      select.id ||= 'console-select-' + (++serial);
      const field = document.createElement('div');
      field.className = 'select-field';
      parent.before(field); field.append(parent,select);
      parent.htmlFor=select.id;
    }
    const picker = new TomSelect(select, {
      allowEmptyOption:true, create:false, maxOptions:null, hideSelected:false,
      controlInput:null, openOnFocus:true, closeAfterSelect:true,
      onDropdownOpen() {
        const box=this.control.getBoundingClientRect();
        this.wrapper.classList.toggle('menu-above', innerHeight-box.bottom < Math.min(220,select.options.length*36+14) && box.top > innerHeight-box.bottom);
      }
    });
    if (name) { picker.focus_node.setAttribute('aria-label',name); picker.dropdown_content.setAttribute('aria-label',name); }
    // A reset or a completed gift-code batch can set the native select without a DOM event.
    Object.defineProperty(select,'value',{ configurable:true, get:value.get, set(v) {
      value.set.call(this,v);
      const next=value.get.call(this);
      if (picker.getValue() !== next) picker.setValue(next,true);
    }});
    handles.set(select,picker);
  }
  const targets='select, input, textarea, table, button';
  function style(el) {
    if (el.closest('.ts-wrapper')) return;
    if (el.matches('select')) attach(el);
    else if (el.matches('table')) el.classList.add('table','table-hover','align-middle');
    else if (el.matches('input[type=checkbox]')) el.classList.add('form-check-input');
    else if (el.matches('input:not([type=hidden]):not([type=radio]),textarea')) el.classList.add('form-control');
    else if (el.matches('button') && !el.matches('.story,.user,[data-panel],.metric')) {
      el.classList.add('btn','btn-sm',el.classList.contains('primary') ? 'btn-dark' : 'btn-outline-secondary');
    }
  }
  document.querySelectorAll(targets).forEach(style);
  function visit(node, sel, fn) {
    if (!(node instanceof Element)) return;
    if (node.matches(sel)) fn(node);
    node.querySelectorAll(sel).forEach(fn);
  }
  new MutationObserver(records => {
    for (const r of records) {
      if (r.type === 'attributes') {
        const el=r.target, ts=handles.get(el);
        if (ts && ts.isDisabled !== el.disabled) el.disabled ? ts.disable() : ts.enable();
        continue;
      }
      for (const n of r.addedNodes) if(n.isConnected) visit(n,targets,style);
      for (const n of r.removedNodes) if (!n.isConnected) visit(n,'select',el=>{
        const ts=handles.get(el);
        if(ts){handles.delete(el);delete el.value;ts.destroy();}
      });
    }
  }).observe(document.body,{subtree:true,childList:true,attributes:true,attributeFilter:['disabled']});
  document.addEventListener('reset',e=>queueMicrotask(()=>e.target.querySelectorAll('select').forEach(s=>handles.get(s)?.sync())));
})();
