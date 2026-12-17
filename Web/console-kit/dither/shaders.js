export const vertexShader=`attribute vec2 position;void main(){gl_Position=vec4(position,0.,1.);}`;
export const fragmentShader=`
precision highp float;
uniform vec2 resolution;
uniform float time,cell,contrast,fieldScale,levels,amount,pattern,phase,comparison;
uniform vec3 darkColor,midColor,lightColor;
float hash(vec2 p){return fract(sin(dot(p,vec2(127.1,311.7)))*43758.5453);}
float noise(vec2 p){vec2 i=floor(p),f=fract(p);f=f*f*(3.-2.*f);return mix(mix(hash(i),hash(i+vec2(1.,0.)),f.x),mix(hash(i+vec2(0.,1.)),hash(i+1.),f.x),f.y);}
float fbm(vec2 p){float v=0.,a=.5;for(int i=0;i<3;i++){v+=a*noise(p);p=mat2(.8,-.6,.6,.8)*p*2.02+3.1;a*=.5;}return v;}
float field(vec2 uv){vec2 p=(uv-.5)*vec2(resolution.x/resolution.y,1.)*fieldScale*2.0;float t=time*.24+phase;vec2 q=vec2(fbm(p+vec2(t*.21,-t*.15)),fbm(p+vec2(4.2+t*.13,1.7)));float v=fbm(p+2.8*q+vec2(sin(t*.41)*.9,-t*.25));float ribbon=sin(p.x*2.2+p.y*1.4+q.x*4.7+t*.65)*.16;float light=.18*exp(-length(p-vec2(sin(t)*.6,cos(t*.6)*.4))*.85);return clamp((v*1.6+ribbon+light-.45-.5)*contrast+.5,0.,1.);}
float bayer2(vec2 p){p=mod(floor(p),2.);return mod(p.x+p.y,2.)*2.+p.y;}
float bayer8(vec2 p){return (16.*bayer2(p)+4.*bayer2(floor(p/2.))+bayer2(floor(p/4.))+.5)/64.;}
vec3 palette(float v){vec3 c=mix(darkColor,midColor,smoothstep(.025,.64,v));return mix(c,lightColor,smoothstep(.62,1.,v));}
void main(){vec2 uv=gl_FragCoord.xy/resolution;vec2 grid=floor(gl_FragCoord.xy/max(cell,1.));vec2 center=(grid+.5)*max(cell,1.)/resolution;float value=field(center);float threshold=bayer8(grid);if(pattern>1.5)threshold=hash(grid);float quantized=floor(value*levels+threshold)/levels;vec3 colored=palette(quantized);
 if(pattern>.5&&pattern<1.5){vec2 local=fract(gl_FragCoord.xy/max(cell,1.))-.5;float radius=sqrt(value)*.69;float mask=1.-smoothstep(radius-.04,radius+.04,length(local));colored=mix(darkColor,palette(min(1.,value+.22)),mask);}
 vec3 original=colored;if(amount<.999||(comparison>.5&&uv.x<.5))original=palette(field(uv));vec3 color=mix(original,colored,amount);if(comparison>.5&&uv.x<.5)color=original;gl_FragColor=vec4(color,1.);
}`;
