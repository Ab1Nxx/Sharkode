export const defaults={palette:'jade',pattern:'ordered',size:1.5,contrast:1.25,speed:.55,scale:1.2,levels:5,amount:1};
export const palettes={jade:{name:'翡翠流光',label:'JADE / 01',dark:[.0,.035,.025],mid:[.0,.70,.49],light:[.53,1.,.91]},ember:{name:'熔金热浪',label:'EMBER / 02',dark:[.095,.008,.023],mid:[1.,.24,.018],light:[1.,.96,.64]},cobalt:{name:'钴蓝电波',label:'COBALT / 03',dark:[.0,.002,.045],mid:[.035,.06,1.],light:[.74,.56,1.]}};
export const fields=[['size','颗粒尺寸',1,8,.25,'px'],['contrast','明暗对比',.5,2,.05,''],['speed','流动速度',0,1.5,.05,'×'],['scale','光场尺度',.6,3,.1,'×'],['levels','颜色层级',2,8,1,'级'],['amount','颗粒强度',0,1,.05,'']];
export function normalize(input={}){input=input&&typeof input==='object'?input:{};const value={...defaults};for(const[key,,min,max]of fields){const n=Number(input[key]);if(input[key]!==undefined&&Number.isFinite(n))value[key]=Math.min(max,Math.max(min,n))}value.levels=Math.round(value.levels);if(palettes[input.palette])value.palette=input.palette;if(['ordered','dots','grain'].includes(input.pattern))value.pattern=input.pattern;return value}

// SupplyDesk fourth metric palette; field/rendering are from the user's style library.
palettes.rose={name:'玫瑰星云',label:'ROSE / 04',dark:[.07,.003,.04],mid:[.92,.08,.40],light:[1.,.65,.82]};
