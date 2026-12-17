#include <metal_stdlib>
using namespace metal;

static float chromeHash(float2 cell) {
    float3 h = fract(float3(cell.xyx) * 0.1031);
    h += dot(h, h.yzx + 33.33);
    return fract((h.x + h.y) * h.z);
}

static float chromeNoise(float2 p) {
    float2 cell = floor(p), u = fract(p);
    u = u*u*u*(u*(6.0*u-15.0)+10.0);
    return mix(mix(chromeHash(cell), chromeHash(cell+float2(1,0)), u.x),
               mix(chromeHash(cell+float2(0,1)), chromeHash(cell+1), u.x), u.y);
}

static float liquidHeight(float2 p, float2 flow) {
    float2 curl = float2(chromeNoise(p*0.76 + flow), chromeNoise(p*0.87 - flow.yx + 8.7));
    float2 folded = p + (curl-0.5)*2.1;
    return chromeNoise(folded-flow*0.52) + 0.11*chromeNoise(folded*2.13+flow+3.4);
}

static float liquidMetal(float2 position, float4 bounds, float phase, float2 tilt) {
    float2 q = (position - bounds.xy - 0.5*bounds.zw) / max(bounds.w,1.0) * 1.85 + 4.3;
    float2 flow = float2(cos(phase),sin(phase))*0.62;
    const float step = 0.014;
    float height = liquidHeight(q,flow);
    float2 gradient = (float2(liquidHeight(q+float2(step,0),flow),
                              liquidHeight(q+float2(0,step),flow))-height)/step;
    float3 normal = normalize(float3(0.65*gradient + tilt*0.25, 1.0));
    float3 ray = reflect(float3(0,0,-1),normal);
    float main = smoothstep(0.30,0.94,dot(ray,normalize(float3(-0.5,0.8,0.4))));
    float rim = smoothstep(0.70,0.98,dot(ray,normalize(float3(0.85,-0.34,0.3))));
    float metal = 0.045 + 0.70*main*main + 0.42*rim;
    return metal;
}

[[ stitchable ]] half4 membershipChrome(float2 position, half4 color, float4 bounds,
                                         float phase, float2 tilt) {
    float metal=liquidMetal(position,bounds,phase,tilt);
    return half4(half3(metal*float3(0.98,0.99,1)),color.a);
}

// A round brilliant, cut by eight identical sets of crown and pavilion planes.
// Trace only the gem's small bounding region; no textures or full-screen passes.
static float2 spin2(float2 p,float angle) {
    float2 d=float2(cos(angle),sin(angle));
    return float2(dot(p,float2(d.x,-d.y)),dot(p,d.yx));
}
struct GemHit { float t; float3 n; };
static void facet(thread GemHit &hit,float3 o,float3 d,float3 n,float h) {
    float denom=dot(n,d);
    if(denom>0.0001) {
        float t=(h-dot(n,o))/denom;
        if(t<hit.t)hit={t,n};
    }
}
static GemHit exitStone(float3 o,float3 d) {
    GemHit hit={8.0,float3(0,0,1)};
    facet(hit,o,d,float3(0,0,1),0.31);
    float2 v=float2(1,0);
    for(int i=0;i<8;i++){
        float2 w=float2(v.x-v.y,v.x+v.y)*0.70710678;
        float2 mid=(v+w)*0.5411961;
        facet(hit,o,d,float3(v,1.40),1.00);
        facet(hit,o,d,float3(mid,2.28),1.235);
        facet(hit,o,d,float3(mid,1.06),0.969);
        facet(hit,o,d,float3(v,-1.16),1.00);
        facet(hit,o,d,float3(mid,-1.08),0.952);
        v=w;
    }
    hit.n=normalize(hit.n);
    return hit;
}
static float3 studio(float3 d,float a){
    float2 p=spin2(d.xy,a);
    float k=p.x*5.2+p.y*2.7+d.z*3.7;
    float3 band=cos(k+float3(-0.17,0,0.22));
    float3 light=smoothstep(0.05,0.93,band);
    float rim=1.0-smoothstep(0.02,0.115,abs(p.x+0.37*d.z));
    return float3(0.072,0.115,0.21)+light*float3(0.82,0.97,1.15)+rim*float3(1.0,0.90,0.76);
}
static float3 brilliant(float2 q,float time,float2 tilt){
    float yaw=-0.26+tilt.x*0.22+0.055*sin(time*0.523599);
    float pitch=-1.04-tilt.y*0.18+0.055*cos(time*0.523599);
    float2 xy=spin2(q,yaw);
    float3 o=float3(xy.x,xy.y*cos(pitch),xy.y*sin(pitch));
    float3 d=float3(0,sin(pitch),-cos(pitch));
    // The entry surface is the back intersection along the reversed camera ray.
    GemHit entry=exitStone(o,-d);
    if(entry.t+exitStone(o,d).t<0.0)return float3(0);
    float3 p=o-d*entry.t;
    float light=0.55*sin(time*0.785398)+tilt.x-tilt.y*0.5;
    float3 result=studio(reflect(d,entry.n),light)*0.31;
    d=refract(d,entry.n,0.417);
    float weight=0.95;
    for(int j=0;j<4;j++){
        GemHit f=exitStone(p,d);
        p+=d*f.t;
        float3 outgoing=refract(d,-f.n,2.40);
        if(dot(outgoing,outgoing)>0.1){
            result+=studio(outgoing,light+0.4*p.x)*weight;
            break;
        }
        d=reflect(d,f.n);
        weight*=0.93;
    }
    float crown=smoothstep(-0.04,0.06,entry.n.z);
    float edge=pow(1.0-saturate(-dot(float3(0,sin(pitch),-cos(pitch)),entry.n)),3.0);
    return result*mix(float3(0.41,0.59,0.89),float3(1.04),crown)+float3(0.04,0.075,0.13)+edge*0.65;
}
static float scintillation(float2 p,float size){
    p=abs(p)/size;
    float r=length(p);
    return exp2(-r*6.0)*0.38+exp2(-r*32.0)*2.0+
        (exp2(-p.x*76.0-p.y*4.0)+exp2(-p.y*76.0-p.x*5.5))*1.3;
}
[[ stitchable ]] half4 membershipDiamond(float2 position,half4 color,float4 bounds,float time,float2 tilt) {
    float2 uv=(position-bounds.xy)/bounds.zw;
    float2 unit=float2(bounds.z/bounds.w,1.0);
    float2 q=((uv-float2(0.765,0.246))*unit-tilt*0.035)/0.290;
    float metal=liquidMetal(position,bounds,time*0.31415927,tilt);
    float3 ink=float3(0.025,0.032,0.059);
    float3 blue=float3(0.16,0.29,0.48);
    float3 silver=(metal-0.045)*mix(float3(0.61,0.78,1.04),float3(1.09,1.11,1.15),smoothstep(0.40,0.86,metal));
    float shade=1.0-0.63*smoothstep(0.22,0.57,uv.y);
    float3 base=ink+blue*exp2(-1.55*dot(q,q))*0.48+silver*shade;
    float beam=uv.x+0.48*uv.y+0.05*sin(time*0.523599)+0.08*tilt.x;
    base+=blue*(0.24*exp2(-abs(beam-0.50)*10.0)+0.09*exp2(-abs(beam-0.59)*24.0));
    float2 shadow=(q-float2(-0.09,0.81)+tilt*0.14)*float2(1.35,5.7);
    base*=1.0-0.94*exp2(-dot(shadow,shadow));
    float fade=1.0-smoothstep(0.49,0.55,uv.y);
    if(fade<=0.0)return half4(half3(saturate(base)),color.a);
    if(dot(q,q)<1.18 && fade>0.0){
        float3 stone=brilliant(q,time,tilt);
        if(stone.b>0.0)base=mix(base,stone+0.08*silver,fade);
    }
    // Star glints travel with the stone, with a different cadence per facet.
    float sparks=0;
    for(int i=0;i<5;i++){
        float a=0.13+float(i)*1.256637;
        float2 center=spin2(float2(cos(a),sin(a))*float2(0.90,0.40)-float2(0,0.12),0.26-tilt.x*0.22);
        float flash=pow(saturate(0.5+0.5*cos(time*2.0944+float(i)*2.5+tilt.x*3.0)),4.0);
        sparks+=scintillation(spin2(q-center,0.12),0.31+0.44*flash)*(0.54+flash);
    }
    float pulse=0.5+0.5*sin(time*2.61799+tilt.y*3.0);
    sparks+=scintillation(spin2(q-float2(-0.57,-0.33),-0.22),0.28+0.34*pulse)*(0.35+pulse);
    base+=sparks*float3(0.83,0.95,1.0)*fade;
    return half4(half3(saturate(base)),color.a);
}
