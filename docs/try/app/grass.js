'use strict';
/* A field of red grass in front of two speakers. Every blade is its own spring with its own weight and stiffness.
   The bass pushes air out of both bottom corners; the air travels across the field, and each blade bends when it arrives and swings back in its own time. */
const Q=new URLSearchParams(location.search), STEP=Q.has('step');
let vt=0; const clock=()=>STEP?vt:performance.now();

// ---- sound: Lively sends 128 values about 16 times a second
const BANDS=[[1,7],[8,40],[41,127]];
const A={gain:[.005,.005,.0012],floor:[.005,.005,.0012],target:[0,0,0],env:[0,0,0],avg:0,last:-1e9,sig:0,lastKick:-1e9,energy:0,kicks:0,imp:0,puff:0};
window.livelyAudioListener=arr=>{ if(!arr||!arr.length)return; const now=clock(); let sig=0; for(let i=0;i<arr.length;i++)sig+=arr[i]*(i+1);
  if(sig===A.sig)return; const gap=Math.min((now-A.last)/1000,.25); A.sig=sig; A.last=now;
  for(let b=0;b<3;b++){ let s=0;const[lo,hi]=BANDS[b]; for(let i=lo;i<=hi;i++)s+=arr[i]*arr[i]; s=Math.sqrt(s/(hi-lo+1));
    A.gain[b]=Math.max(s,A.gain[b]*Math.exp(-gap/12),A.floor[b]); A.target[b]=s<A.floor[b]*.1?0:Math.pow(s/A.gain[b],1.5); }
  const rise=A.target[0]-A.avg; A.avg+=(A.target[0]-A.avg)*(1-Math.exp(-gap/.35));
  if(rise>.2&&A.target[0]>.35&&now-A.lastKick>190){A.lastKick=now;A.kicks++;A.imp=Math.min(1.5,A.imp+Math.min(1,.45+rise));} };

// ---- the air leaving the speakers, remembered for two seconds so it can still be travelling across the field
const DT=1/120, HN=128, HDT=1/60, hist=new Float32Array(HN); let head=0, sub=0, air=0;
function stepSound(){ if(clock()-A.last>250){A.target=[0,0,0];A.avg*=Math.exp(-DT*3);}
  const up=[22,7,14],dn=[4.5,2,4]; for(let b=0;b<3;b++){const d=A.target[b]-A.env[b];A.env[b]+=d*(1-Math.exp(-DT*(d>0?up[b]:dn[b])));}
  const e=A.env[0]*.45+A.env[1]*.4+A.env[2]*.15; A.energy+=(e-A.energy)*(1-Math.exp(-DT*.6));
  A.puff+=(A.imp-A.puff)*(1-Math.exp(-DT*7)); A.imp*=Math.exp(-DT*4.2);   // a kick swells up and dies away, it does not hit
  air=(air+DT*(.20+.16*A.energy))%64;            // the breeze; 64 is where its pattern repeats exactly
  if(sub++%2===0){head=(head+1)%HN;hist[head]=.85*A.puff/(1+.45*A.puff)+.10*A.energy;} }

const cv=document.createElement('canvas'); document.body.prepend(cv);
const gl=cv.getContext('webgl2',{alpha:false,depth:true,antialias:true,powerPreference:'low-power',preserveDrawingBuffer:STEP}); gl.getExtension('EXT_color_buffer_float');
const COLS=132, ROWS=74, SEG=12, MOTES=90;
const COMMON=`#version 300 es
precision highp float;precision highp int;precision highp sampler2D;
const ivec2 GRID=ivec2(${COLS},${ROWS});
vec4 rnd(ivec2 c,int s){uvec4 v=uvec4(c.x+7,c.y+31,s+101,c.x*3+c.y*5);v=v*1664525u+1013904223u;v.x+=v.y*v.w;v.y+=v.z*v.x;v.z+=v.x*v.y;v.w+=v.y*v.z;v^=v>>16u;v.x+=v.y*v.w;v.y+=v.z*v.x;v.z+=v.x*v.y;v.w+=v.y*v.z;return vec4(v>>8u)/16777215.;}
uniform float asp;
/* where a blade stands: x across, y from 0 at the far edge to 1 at the near edge */
vec2 place(ivec2 c){vec4 r=rnd(c,0);float v=(float(c.y)+.5+(r.y-.5)*1.1)/float(GRID.y);return vec2(((float(c.x)+.5+(r.x-.5)*1.25+.5*float(c.y&1))/float(GRID.x)-.5)*asp*1.16,mix(v,v*v,.42));}
float h1(ivec2 i){return rnd(ivec2(i.x&63,i.y&63),9).x;}
float vn(vec2 p){ivec2 i=ivec2(floor(p));vec2 f=fract(p);f=f*f*(3.-2.*f);return mix(mix(h1(i),h1(i+ivec2(1,0)),f.x),mix(h1(i+ivec2(0,1)),h1(i+ivec2(1,1)),f.x),f.y);}
`;
function prog(vs,fs){const p=gl.createProgram();for(const[t,s]of[[gl.VERTEX_SHADER,vs],[gl.FRAGMENT_SHADER,fs]]){const h=gl.createShader(t);gl.shaderSource(h,COMMON+s);gl.compileShader(h);if(!gl.getShaderParameter(h,gl.COMPILE_STATUS))throw Error(gl.getShaderInfoLog(h));gl.attachShader(p,h);}
  gl.linkProgram(p);if(!gl.getProgramParameter(p,gl.LINK_STATUS))throw Error(gl.getProgramInfoLog(p));const L={};return{p,u:n=>L[n]??=gl.getUniformLocation(p,n)};}
const FULL=`void main(){vec2 p=vec2((gl_VertexID<<1)&2,gl_VertexID&2);gl_Position=vec4(p*2.-1.,0,1);}`;

// ---- one spring per blade: xy is how far it leans, zw how fast it is moving
const sim=prog(FULL,`
uniform sampler2D st;uniform float air,energy,wind;uniform vec4 hand;uniform vec2 gust;uniform float hist[${HN}];uniform int head;out vec4 o;
float past(float t){float x=t/${HDT};int i=int(floor(x));if(i>${HN-3})return 0.;return mix(hist[(head-i+${HN*2})%${HN}],hist[(head-i-1+${HN*2})%${HN}],fract(x));}
vec2 speaker(vec2 p,vec2 s,float k,float late){vec2 d=p-s;float r=length(d);vec2 n=d/max(r,.05);
 float rag=(vn(p*3.2+vec2(air,k*17.))-.5)*.34+(vn(p*9.+k*5.)-.5)*.10;            // a ragged front, not a drawn circle
 float a=past(max(0.,(r-.55+rag)/1.25+late)); float push=a*k/(.60+.42*r);
 float eddy=vn(p*4.-n*2.+vec2(k*9.,air*2.))-.5; return (n+vec2(-n.y,n.x)*eddy*1.3)*push*(.55+.9*vn(p*3.6+vec2(air*3.,air+k*11.)));}
void main(){ivec2 c=ivec2(gl_FragCoord.xy);vec4 s=texelFetch(st,c,0);vec4 k=rnd(c,1);vec2 p=place(c);p.y=-p.y;
 float g=vn(p*vec2(1.5,2.1)+vec2(-air*2.,air)),g2=vn(p*vec2(4.2,5.)+vec2(-air*4.,air*1.)+7.);   // slow gusts with smaller ones inside
 float th=(vn(p*1.1+vec2(-air,20.))-.5)*2.2; vec2 breeze=vec2(cos(th),sin(th)*.8)*(smoothstep(.25,.85,g)*.50+.12*g2)*(.62+.30*energy)*wind;
 vec2 w=breeze+speaker(p,vec2(-asp*.50,-1.62),1.12,0.)+speaker(p,vec2(asp*.56,-1.50),.86,.045);
 w+=hand.zw*exp(-dot(p-hand.xy,p-hand.xy)*26.); float fr=(p.x-gust.x+(vn(p*2.6+vec2(air*3.,5.))-.5)*.5)/.34; w+=vec2(gust.y,-.18*abs(gust.y))*exp(-fr*fr);
 float turn=(k.y-.5)*.85;w=mat2(cos(turn),sin(turn),-sin(turn),cos(turn))*w;                // no two blades catch the air alike
 vec2 tuft=vec2(vn(p*11.+3.),vn(p*11.+40.))-.5;
 float f=mix(.95,1.65,k.z)*6.2831853, z=mix(.55,.80,k.w); vec2 rest=(rnd(c,2).xy-.5)*vec2(.80,.42)+tuft*vec2(.70,.40);
 vec2 acc=f*f*(rest+w*mix(.75,1.2,k.x)-s.xy*(1.+.45*dot(s.xy,s.xy)))-2.*z*f*s.zw;      // stiffer the further it bends
 s.zw+=acc*${DT.toFixed(8)};s.xy+=s.zw*${DT.toFixed(8)};float l=length(s.xy);if(l>1.35){s.xy*=1.35/l;s.zw*=.6;}o=s;}`);

// ---- the blades, far rows first, so near ones overlap them
const blade=prog(`
uniform sampler2D st,was,word;uniform float part,shiver,T,air,swell;uniform vec2 say;uniform vec4 star;uniform float glow;out float up,side,wide,shine;flat out vec4 kind;out vec4 tone;
/* how much of a letter lies over this place; the word is written from left to right */
float spelt(vec2 at){float x=at.x/asp+.5;return texture(word,vec2(x,.5-at.y)).r*say.y*(1.-smoothstep(say.x-.06,say.x,x));}
/* three sorts of blade: low undergrowth, ordinary, and dry rust */
void main(){int id=GRID.x*GRID.y-1-gl_InstanceID;ivec2 c=ivec2(id%GRID.x,id/GRID.x);float s=float(gl_VertexID>>1)/${SEG}.,e=float(gl_VertexID&1)*2.-1.;vec4 r=rnd(c,3),r2=rnd(c,4);vec2 p=place(c);vec2 q=mix(texelFetch(was,c,0).xy,texelFetch(st,c,0).xy,part);
 float low=step(r2.x,.30),dry=step(.90,r2.y)*(1.-low);
 q+=(r.zw-.5)*shiver*.05*sin(T*(38.+floor(r.x*24.))+r.y*6.283)*s;                       // tips tremble with the treble
 float clump=vn(p*8.+20.),near=mix(.58,1.66,p.y),len=mix(.135,.265,r.x*r.x*.6+r.y*.4)*near*(.80+.46*clump)*(r.z>.95?1.3:1.); len*=(1.-.50*low)*(1.+.14*swell); q*=1.-.55*swell;                             // a breath in: taller and more upright
 vec2 foot=vec2(p.x*mix(.95,1.06,p.y),.56-p.y*1.24); shine=0.;
 if(say.y>0.)q=mix(q,vec2(.85,-.15)+(r.zw-.5)*.3,.6*spelt(foot+vec2(.2,.45)*len));           // inside a letter the blades are combed one way
 float l=length(q),bend=1.45*(1.-exp(-l*1.05)); vec2 d=l>1e-4?q/l:vec2(1.,0.);
 float droop=(.55+.5*r2.z); float t=bend*s; float out_=l>1e-4?(1.-cos(t))/bend*.55+sin(t*.5)*s*.62:0., hi=sin(t)/max(bend,1e-3);
 vec2 fall=vec2((r2.w-.5)*.20,-.05)*droop*s*s*s;                                          // the last third hangs a little under its own weight
 vec2 a=vec2(d.x*out_,hi*.80+d.y*out_*.62)+fall; float s2=min(1.,s+.02);
 float t2=bend*s2;float o2=l>1e-4?(1.-cos(t2))/bend*.55+sin(t2*.5)*s2*.62:0.,h2=sin(t2)/max(bend,1e-3); vec2 a2=vec2(d.x*o2,h2*.80+d.y*o2*.62)+vec2((r2.w-.5)*.20,-.05)*droop*s2*s2*s2;
 if(s>=1.){float s3=.98,t3=bend*s3,o3=l>1e-4?(1.-cos(t3))/bend*.55+sin(t3*.5)*s3*.62:0.;a2=a+a-(vec2(d.x*o3,sin(t3)/max(bend,1e-3)*.80+d.y*o3*.62)+vec2((r2.w-.5)*.20,-.05)*droop*s3*s3*s3);}
 vec2 dir=normalize(a2-a+1e-6),base=foot,at=base+a*len;
 float w=mix(.0030,.0060,r.w)*near*(.62+.9*s*(1.-s))*(1.-pow(s,2.2)*.93); w*=1.-.25*dry;
 at+=vec2(-dir.y,dir.x)*w*e; if(say.y>0.)shine=spelt(at);
 if(glow>0.){vec2 v=at-star.xy;float along=clamp(-dot(v,star.zw),0.,.34),off=length(v+star.zw*along);shine+=glow*(1.5*exp(-off*off*6500.)*pow(1.-along/.34,1.6)+.16*exp(-dot(v,v)*22.));}
 gl_Position=vec4(at.x*2./asp,at.y*2.,1.-2.*float(id+1)/float(GRID.x*GRID.y+1),1.);   // nearest blades are drawn first, so hidden ones cost nothing

 up=s;side=e;wide=w*1080.; kind=vec4(low,dry,0.,r2.w);
 float lit=.5+.5*dot(d,normalize(vec2(-.62,.78)))*smoothstep(.04,.5,l),open=smoothstep(.10,.95,l);
 float pool=1.-.50*smoothstep(.15,1.35,length(base-vec2(-.36,.24)));
 pool*=.74+.40*smoothstep(.25,.75,vn(p*vec2(1.0,1.5)+vec2(-air,air)));                    // cloud shadows sliding over the field
 tone=vec4(lit*(.45+.75*open),pool,r.w,p.y+clump*.0001); tone.z=mix(r.w,clump,.45);}`,`
in float up,side,wide,shine;flat in vec4 kind;in vec4 tone;out vec4 o;uniform float light;
void main(){vec3 deep=vec3(.026,.001,.004),red=mix(vec3(.50,.006,.034),vec3(.60,.026,.020),kind.w),pale=vec3(.92,.20,.15);   // no pale blades here: a pale one is kept to mean something needs attention

 red=mix(red,vec3(.50,.075,.035),kind.y*.75); red=mix(red,vec3(.30,.006,.020),kind.x*.7);
 float detail=smoothstep(1.6,4.5,wide);
 vec3 c=mix(deep,red*(.55+.65*tone.z)*(.60+.75*tone.x),smoothstep(.04,.90,up))*mix(.55,1.,tone.y);
 c*=(side>0.?mix(1.,1.14,detail):mix(1.,.74,detail))+.08*side;                             // folded along the middle, like a real blade
 c*=1.-.16*detail*(.5+.5*cos(side*16.+up*2.));                                             // fine veins, only where a blade is wide enough to show them
 c+=red*.22*detail*exp(-side*side*70.)*(1.-up)*tone.y;                                     // the pale rib
 c+=vec3(.50,.035,.018)*smoothstep(.35,.95,up)*smoothstep(-.2,1.,side*(kind.w>.5?1.:-1.))*.26*tone.y*tone.x;   // light coming through the blade
 float glint=pow(up,3.6)*(.07+1.0*tone.x*tone.x)*(.45+.75*tone.z)*tone.y*(1.-.6*kind.x); c=mix(c,pale,clamp(glint,0.,.9));
 float far=1.-tone.w; c=mix(c,vec3(.155,.022,.030)*mix(.7,1.15,tone.y),far*far*.50);        // the far edge fades into warm air
 c=c*(1.+1.1*shine)+vec3(.20,.060,.045)*shine*smoothstep(.10,.8,up)*(.35+.9*tone.z)*(.75+.25*side);                                // words, and the light of a falling star
 c*=.86*mix(1.,.80,smoothstep(.80,1.02,tone.w)); o=vec4(pow(c,vec3(1./1.45))*light,1.);}`);

// ---- pollen in the air, carried slowly by the same breeze
const mote=prog(`
uniform float air,tall;out float a;
void main(){vec4 r=rnd(ivec2(gl_VertexID,77),5),q=rnd(ivec2(gl_VertexID,78),6);float u=air/64.*6.2831853,z=r.z*r.z;
 float x=fract(r.x+air/64.*(1.+floor(q.x*3.))),y=fract(r.y+air/64.*(1.+floor(q.y*1.99)))+.03*sin(u*(4.+floor(q.z*5.))+q.w*6.283);
 gl_Position=vec4(x*2.2-1.1,y*2.2-1.1,0.,1.);gl_PointSize=mix(2.2,7.5,z)*tall/1080.;
 a=mix(.42,.13,z)*(.55+.45*sin(u*(6.+floor(q.y*7.))+r.w*6.283))*(1.-.5*smoothstep(.2,1.5,length(gl_Position.xy-vec2(-.4,.4))));}`,`
in float a;out vec4 o;uniform float light;void main(){float d=length(gl_PointCoord-.5)*2.;o=vec4(vec3(1.,.62,.52)*light*a*exp(-d*d*3.2)*(1.-smoothstep(.8,1.,d)),0.);}`);

const tex=[0,1].map(()=>{const t=gl.createTexture();gl.bindTexture(gl.TEXTURE_2D,t);gl.texStorage2D(gl.TEXTURE_2D,1,gl.RGBA32F,COLS,ROWS);for(const k of[gl.TEXTURE_MIN_FILTER,gl.TEXTURE_MAG_FILTER])gl.texParameteri(gl.TEXTURE_2D,k,gl.NEAREST);
  const f=gl.createFramebuffer();gl.bindFramebuffer(gl.FRAMEBUFFER,f);gl.framebufferTexture2D(gl.FRAMEBUFFER,gl.COLOR_ATTACHMENT0,gl.TEXTURE_2D,t,0);gl.clearColor(0,0,0,0);gl.clear(gl.COLOR_BUFFER_BIT);return{t,f};});
gl.bindVertexArray(gl.createVertexArray()); let cur=0,asp=16/9,debt=0,frames=0,T=0;
const size=()=>{if(!innerWidth||!innerHeight)return;const k=Math.min(devicePixelRatio||1,1.5);cv.width=Math.round(innerWidth*k);cv.height=Math.round(innerHeight*k);asp=cv.width/cv.height;}; addEventListener('resize',size); size();
const F={light:1,to:1,rate:7,lit:1,wind:1,tone:1,night:0,dusk:0,fly:0,out:0,quiet:false};
function render(dt){ F.light+=(F.to-F.light)*(1-Math.exp(-dt*F.rate)); if(Math.abs(F.to-F.light)<.002)F.light=F.to; F.lit=F.light*F.tone*(1-.28*F.night);
  debt=Math.min(debt+dt,.06); gl.activeTexture(gl.TEXTURE1); gl.bindTexture(gl.TEXTURE_2D,null); gl.activeTexture(gl.TEXTURE0); gl.useProgram(sim.p); gl.viewport(0,0,COLS,ROWS); gl.uniform1f(sim.u('asp'),asp);
  while(debt>=DT-1e-6){ debt-=DT; stepSound(); stepHand(); gl.bindFramebuffer(gl.FRAMEBUFFER,tex[1-cur].f); gl.bindTexture(gl.TEXTURE_2D,tex[cur].t);
    gl.uniform1f(sim.u('air'),air);gl.uniform1f(sim.u('energy'),A.energy);gl.uniform1f(sim.u('wind'),F.wind);gl.uniform1fv(sim.u('hist'),hist);gl.uniform1i(sim.u('head'),head);gl.uniform4fv(sim.u('hand'),G.hand);gl.uniform2f(sim.u('gust'),G.x,G.push); gl.drawArrays(gl.TRIANGLES,0,3); cur=1-cur; }
  gl.bindFramebuffer(gl.FRAMEBUFFER,null); gl.viewport(0,0,cv.width,cv.height); gl.clearColor(.075*F.lit,.006*F.lit,.013*F.lit,1); gl.clear(gl.COLOR_BUFFER_BIT|gl.DEPTH_BUFFER_BIT); gl.enable(gl.DEPTH_TEST); gl.depthFunc(gl.LEQUAL);
  gl.useProgram(blade.p); gl.activeTexture(gl.TEXTURE1); gl.bindTexture(gl.TEXTURE_2D,tex[1-cur].t); gl.uniform1i(blade.u('was'),1); gl.activeTexture(gl.TEXTURE0); gl.bindTexture(gl.TEXTURE_2D,tex[cur].t);
  T=(T+dt)%6.283185307179586; gl.uniform1f(blade.u('T'),T); gl.uniform1f(blade.u('air'),air); gl.uniform1f(blade.u('shiver'),A.env[2]); gl.uniform1f(blade.u('part'),STEP?1:Math.min(1,Math.max(0,debt/DT))); gl.uniform1f(blade.u('asp'),asp); gl.uniform1f(blade.u('light'),F.lit*(1-.35*W.dim)); drawWords(dt); gl.drawArraysInstanced(gl.TRIANGLE_STRIP,0,(SEG+1)*2,COLS*ROWS);
  gl.disable(gl.DEPTH_TEST); gl.useProgram(mote.p); gl.uniform1f(mote.u('air'),air); gl.uniform1f(mote.u('tall'),cv.height); gl.uniform1f(mote.u('light'),F.lit); gl.enable(gl.BLEND); gl.blendFunc(gl.ONE,gl.ONE); gl.drawArrays(gl.POINTS,0,MOTES); gl.disable(gl.BLEND); drawFlies(dt); drawMarks(dt); drawFlowers(); frames++; }

// ---- marks: blades that mean something (the day, the areas, the dates). They stand in the same wind as the field.
const MSEG=9, MAXM=2600, MF=12, GROUPS=4;
const mark=prog(`
layout(location=0) in vec4 a0;layout(location=1) in vec4 a1;layout(location=2) in vec4 a2;
uniform sampler2D st;uniform float show[${GROUPS}],hot;out float up,side,wide,see;flat out vec4 look;
/* a0: foot x,y, height, lean. a1: half width, how pale, shade, seed. a2: group, id, wind */
void main(){float s=float(gl_VertexID>>1)/${MSEG}.,e=float(gl_VertexID&1)*2.-1.,g=show[int(a2.x)],h=a0.z*mix(.35,1.,g);
 ivec2 c=ivec2(clamp((a0.x/(asp*1.16)+.5+(a1.w-.5)*.05)*float(GRID.x),0.,float(GRID.x-1)),clamp((.56-a0.y)/1.24*float(GRID.y)-fract(a1.w*7.)*8.,0.,float(GRID.y-1)));
 vec2 q=(texelFetch(st,c,0).xy-(rnd(c,2).xy-.5)*vec2(.6,.3))*a2.z; q.x+=a0.w; q.y*=.35;
 float l=length(q),bend=1.45*(1.-exp(-l*1.05)),t=bend*s; vec2 d=l>1e-4?q/l:vec2(1.,0.);
 float o=l>1e-4?(1.-cos(t))/bend*.75+sin(t*.5)*s*.42:0.,y=sin(t)/max(bend,1e-3);
 float s2=s+.02,t2=bend*s2,o2=l>1e-4?(1.-cos(t2))/bend*.75+sin(t2*.5)*s2*.42:0.,y2=sin(t2)/max(bend,1e-3);
 vec2 at=vec2(d.x*o,y+d.y*o*.3),dir=normalize(vec2(d.x*o2,y2+d.y*o2*.3)-at+1e-6);
 float w=a1.x*(.70+.9*s*(1.-s))*(1.-pow(s,2.1)*.96);
 at=a0.xy+at*h+vec2(-dir.y,dir.x)*w*e; gl_Position=vec4(at.x*2./asp,at.y*2.,0.,1.);
 up=s;side=e;wide=w*1080.;see=g;look=vec4(a1.y,a1.z,a1.w,a2.y==hot?1.:0.);}`,`
in float up,side,wide,see;flat in vec4 look;out vec4 o;
void main(){float hot=look.w,shade=look.y;
 vec3 foot=vec3(.10,.012,.018),mid=mix(vec3(.30,.036,.050),vec3(.62,.110,.125),shade),tip=mix(vec3(.46,.11,.11),vec3(.80,.27,.22),shade);
 vec3 c=up<.6?mix(foot,mid,smoothstep(0.,.6,up)):mix(mid,tip,smoothstep(.6,1.,up));
 vec3 p=up<.55?mix(vec3(.34,.08,.08),vec3(.93,.64,.57),smoothstep(0.,.55,up)):mix(vec3(.93,.64,.57),vec3(1.,.90,.86),smoothstep(.55,1.,up));
 c=mix(c,p,look.x); c*=side*(look.z>.5?1.:-1.)>0.?1.06:.72; c*=1.+.35*hot;
 float a=smoothstep(.0,.24,up)*see; o=vec4(c*a,a);}`);
const M={n:0,data:new Float32Array(MAXM*MF),show:new Float32Array(GROUPS),to:new Float32Array(GROUPS),hot:-1,buf:gl.createBuffer(),vao:gl.createVertexArray(),lists:Array(GROUPS).fill([])};
{const was=gl.getParameter(gl.VERTEX_ARRAY_BINDING);gl.bindVertexArray(M.vao);gl.bindBuffer(gl.ARRAY_BUFFER,M.buf);gl.bufferData(gl.ARRAY_BUFFER,M.data.byteLength,gl.DYNAMIC_DRAW);
 for(let i=0;i<3;i++){gl.enableVertexAttribArray(i);gl.vertexAttribPointer(i,4,gl.FLOAT,false,MF*4,i*16);gl.vertexAttribDivisor(i,1);}gl.bindVertexArray(was);M.plain=was;}
function drawMarks(dt){ let any=false; for(let g=0;g<GROUPS;g++){const d=M.to[g]-M.show[g];M.show[g]=Math.abs(d)<.004?M.to[g]:M.show[g]+d*(1-Math.exp(-dt*(d>0?5.5:9)));any||=M.show[g]>0&&M.lists[g].length>0;}
  if(!M.n||!any)return; gl.useProgram(mark.p);gl.bindVertexArray(M.vao);gl.uniform1i(mark.u('st'),0);gl.uniform1f(mark.u('asp'),asp);gl.uniform1fv(mark.u('show'),M.show);gl.uniform1f(mark.u('hot'),M.hot);
  gl.enable(gl.BLEND);gl.blendFunc(gl.ONE,gl.ONE_MINUS_SRC_ALPHA);gl.drawArraysInstanced(gl.TRIANGLE_STRIP,0,(MSEG+1)*2,M.n);gl.disable(gl.BLEND);gl.bindVertexArray(M.plain); }
/* what the page may do with the field; sizes are in page pixels */
window.field={
  dim(v,slowly){F.to=v;F.rate=slowly?.7:7;},
  /* how dark it is outside, 0 to 1, and whether the fireflies are out */
  night(v,flies){F.dusk=v;F.out=flies?1:0;},
  /* the season: how hard the breeze blows and how bright the field is, 1 for neither */
  season(wind,light){F.wind=wind;F.tone=light;},
  /* none of the small things that are only there to please */
  quiet(v){F.quiet=v;},
  show(g,on){M.to[g]=on?1:0;},
  hot(id){M.hot=id;},
  set(g,list){ M.lists[g]=list; let i=0; for(let k=0;k<GROUPS;k++)for(const b of M.lists[k]){ if(i>=MAXM)break; const H=innerHeight,W=innerWidth,o=i++*MF;
      M.data.set([(b.x/W-.5)*asp,.5-b.y/H,b.h/H,b.lean,b.w/H,b.pale,b.shade,b.seed,k,b.id??-2,b.wind??.5,0],o); }
    M.n=i; gl.bindBuffer(gl.ARRAY_BUFFER,M.buf); gl.bufferSubData(gl.ARRAY_BUFFER,0,M.data,0,i*MF); },
  /* flowers among the day's blades, for things that are finished: x and y of the foot, height and lean like the blades. A new one opens slowly. */
  flowers(list,g=0){ const now=clock(),had=new Map(B.list.filter(o=>o.g===g).map(o=>[o.id,o.from])); B.list=B.list.filter(o=>o.g!==g).concat(list.map(b=>({...b,g,from:had.get(b.id)??(b.old?-1e9:now)}))); },
  /* a breeze across the whole field: for something finished; the other way for something taken back */
  gust(back){if(!STILL&&!F.quiet)G.run={t:0,dir:back?-1:1};},
  /* a word written in the grass from left to right; without one, the word there now fades */
  write(text){ if(!text){W.to=0;return;} spell(text); W.to=1;W.say=STILL?1:0;W.front=STILL?1.2:0; },
  /* the grass rises for four seconds and sinks for six, until told to stop */
  breathe(on){ if(on&&!W.on)W.t=0; W.on=!!on; },
  /* a falling star: its light runs over the tips of the grass once. Nothing waits for later while the field stands still. */
  star(){ if(STILL||F.quiet||paused)return; const a=Math.PI*(1.12+Math.random()*.16), s=Math.random(); W.star={t:0,x:asp*(-.05+.45*s),y:.42-.12*Math.random(),dx:Math.cos(a),dy:Math.sin(a)}; },
  settle(){F.light=F.to;F.night=F.dusk;F.fly=F.out;M.show.set(M.to);} };

// ---- a hand through the grass: the blades near the pointer bend the way it moves and swing back when it stops
const STILL=matchMedia('(prefers-reduced-motion: reduce)').matches, G={hand:new Float32Array(4),run:null,x:0,push:0,at:null};
addEventListener('pointermove',e=>{ const x=(e.clientX/innerWidth-.5)*asp,y=-(.12+e.clientY/innerHeight)/1.24,n=clock(),was=G.at; G.at={x,y,n}; if(STILL||!was)return;
  const s=Math.max(n-was.n,4)/1000; if(s>.2)return; let vx=(x-was.x)/s*.55,vy=(y-was.y)/s*.55; const l=Math.hypot(vx,vy); if(l>1.6){vx*=1.6/l;vy*=1.6/l;}
  const k=1-Math.exp(-s*14); G.hand[0]=x;G.hand[1]=y;G.hand[2]+=(vx-G.hand[2])*k;G.hand[3]+=(vy-G.hand[3])*k; },{passive:true});
function stepHand(){ const k=Math.exp(-DT*4.5); G.hand[2]*=k;G.hand[3]*=k;
  if(G.run){G.run.t+=DT/2.1; const t=G.run.t; if(t>=1){G.run=null;G.push=0;} else {G.x=(t*2-1)*asp*.95*G.run.dir;G.push=G.run.dir*1.15*Math.sin(Math.PI*Math.min(1,t*1.15));}} }

// ---- after midnight: a few fireflies low over the grass, each with its own way and its own time to light up
const FLIES=16, flies=prog(`
uniform float t,tall,on;out float a;
void main(){vec4 r=rnd(ivec2(gl_VertexID,91),5),q=rnd(ivec2(gl_VertexID,92),6); float k=6.2831853;
 float x=(r.x*2.-1.)*.94+.07*sin(t*(.10+.07*q.x)+q.y*k)+.02*sin(t*(.43+.2*q.z)+r.w*k),y=mix(-.84,.30,r.y*r.y)+.06*sin(t*(.13+.06*q.y)+q.x*k)+.018*sin(t*(.51+.2*q.x)+q.z*k);
 float f=fract(t/mix(7.,13.,q.z)+q.w); a=on*mix(.45,1.,r.z)*smoothstep(0.,.09,f)*(1.-smoothstep(.13,.40,f));
 gl_Position=vec4(x,y,0.,1.);gl_PointSize=mix(24.,46.,r.z)*tall/1080.;}`,`
in float a;out vec4 o;void main(){float d=length(gl_PointCoord-.5)*2.,c=exp(-d*d*48.);o=vec4(mix(vec3(1.,.55,.24),vec3(1.,.93,.80),c)*a*(c+.24*exp(-d*d*7.))*(1.-smoothstep(.8,1.,d)),0.);}`);
let flown=0;
function drawFlies(dt){ F.night+=(F.dusk-F.night)*(1-Math.exp(-dt*.8)); F.fly+=(F.out-F.fly)*(1-Math.exp(-dt*.5)); flown=(flown+dt)%7200; const on=STILL?0:F.fly*Math.min(1,F.light/.08); if(on<.01)return;
  gl.useProgram(flies.p);gl.uniform1f(flies.u('t'),flown);gl.uniform1f(flies.u('tall'),cv.height);gl.uniform1f(flies.u('on'),on);gl.enable(gl.BLEND);gl.blendFunc(gl.ONE,gl.ONE);gl.drawArrays(gl.POINTS,0,FLIES);gl.disable(gl.BLEND); }

// ---- flowers: a stem that stands in the wind like a blade, and a small head that opens at its tip
const MAXB=24, B={list:[],foot:new Float32Array(MAXB*4),more:new Float32Array(MAXB*4)}, BEND=`
uniform sampler2D st;uniform vec4 foot[${MAXB}],more[${MAXB}];uniform float show;
vec2 tip(int i,float s,out vec2 dir){vec4 f=foot[i],m=more[i]; ivec2 c=ivec2(clamp((f.x/(asp*1.16)+.5)*float(GRID.x),0.,float(GRID.x-1)),clamp((.56-f.y)/1.24*float(GRID.y)-3.,0.,float(GRID.y-1)));
 float q=texelFetch(st,c,0).x*.45+f.w,l=abs(q),bend=max(1.1*(1.-exp(-l)),1e-3),t=bend*s,e=q<0.?-1.:1.; dir=vec2(e*sin(t),cos(t)); return f.xy+f.z*mix(.4,1.,m.x)*show*vec2(e*(1.-cos(t))/bend,sin(t)/bend);}`;
const stem=prog(BEND+`
out float up;void main(){float s=float(gl_VertexID>>1)/${MSEG}.,e=float(gl_VertexID&1)*2.-1.;vec2 d,p=tip(gl_InstanceID,s,d);p+=vec2(-d.y,d.x)*e*more[gl_InstanceID].z*(1.-s*.45);gl_Position=vec4(p.x*2./asp,p.y*2.,0.,1.);up=s;}`,`
in float up;out vec4 o;uniform float show;void main(){vec3 c=mix(vec3(.16,.02,.03),vec3(.62,.13,.14),up);float a=smoothstep(0.,.24,up)*show;o=vec4(c*a,a);}`);
const bloom=prog(BEND+`
uniform float tall;flat out vec3 k;flat out float px;void main(){vec2 d,p=tip(gl_VertexID,1.,d);vec4 m=more[gl_VertexID];gl_Position=vec4(p.x*2./asp,p.y*2.,0.,1.);gl_PointSize=max(1.,m.w*tall);k=vec3(m.x,m.y,show);px=gl_PointSize;}`,`
flat in vec3 k;flat in float px;out vec4 o;void main(){vec2 p=(gl_PointCoord-.5)*2.;p.y=p.y*1.22+1e-4;float r=length(p),a=atan(p.y,p.x)+k.y*6.28,w=1.6/px,open=smoothstep(.25,1.,k.x);
 float in5=.60+.36*pow(abs(cos(a*2.5)),.7),edge=mix(.22,.98,open)*in5,petal=1.-smoothstep(edge-w,edge+w,r),heart=1.-smoothstep(.17-w,.17+w,r/mix(.6,1.,open));
 float vein=.86+.14*cos(a*5.);vec3 c=mix(vec3(.62,.12,.13),vec3(.90,.45,.38),smoothstep(.15,.9,r/max(edge,.01)))*vein;c=mix(c,vec3(1.,.86,.74),heart);float v=max(petal,heart)*k.z;o=vec4(c*v,v);}`);
function drawFlowers(){ if(!B.list.length)return; for(let g=0;g<GROUPS;g++){ if(M.show[g]<.01||!g&&F.quiet)continue; const l=B.list.filter(b=>b.g===g); for(let i=0;i<l.length;i+=MAXB)drawHeads(l.slice(i,i+MAXB),M.show[g]); } }
function drawHeads(list,show){ const n=list.length,now=clock(),H=innerHeight,W=innerWidth;
  list.forEach((b,i)=>{ const g=STILL?1:Math.min(1,(now-b.from)/2600),e=1-Math.pow(1-g,3); B.foot.set([(b.x/W-.5)*asp,.5-b.y/H,b.h/H,b.lean],i*4); B.more.set([e,b.seed,b.w/H,b.size/H*(.3+.7*e)],i*4); });
  gl.enable(gl.BLEND);gl.blendFunc(gl.ONE,gl.ONE_MINUS_SRC_ALPHA); for(const p of [stem,bloom]){ gl.useProgram(p.p);gl.uniform1i(p.u('st'),0);gl.uniform1f(p.u('asp'),asp);gl.uniform1f(p.u('show'),show);gl.uniform4fv(p.u('foot'),B.foot);gl.uniform4fv(p.u('more'),B.more);
    if(p===stem)gl.drawArraysInstanced(gl.TRIANGLE_STRIP,0,(MSEG+1)*2,n);else{gl.uniform1f(p.u('tall'),cv.height);gl.drawArrays(gl.POINTS,0,n);} } gl.disable(gl.BLEND); }

// ---- things that come only when asked for, or on a rare night: words, a slow breath, a falling star. At rest they cost three numbers a frame.
const W={say:0,to:0,front:0,t:0,on:false,swell:0,breath:0,dim:0,star:null,tex:null};
/* the word as a picture the size of the field, soft at the edges, read by every blade */
function spell(text){ const c=document.createElement('canvas'),x=c.getContext('2d'); c.width=1024;c.height=Math.round(1024/asp); const font=n=>`600 ${n}px ${getComputedStyle(document.body).fontFamily}`;
  const lines=[]; let n=300; const fits=()=>{ x.font=font(n); lines.length=0; for(const w of text.split(/\s+/)){ const l=lines.length-1,j=l<0?w:lines[l]+' '+w; if(l>=0&&x.measureText(j).width<=c.width*.8)lines[l]=j;else lines.push(w); } return lines.length*n*1.05<=c.height*.72&&lines.every(l=>x.measureText(l).width<=c.width*.8); };
  while(n>40&&!fits())n-=6; x.fillStyle='#000';x.fillRect(0,0,c.width,c.height);x.fillStyle='#fff';x.textAlign='center';x.textBaseline='middle';x.filter='blur(2px)';
  lines.forEach((l,i)=>x.fillText(l,c.width/2,c.height*.5+(i-(lines.length-1)/2)*n*1.05));
  W.tex??=gl.createTexture(); gl.activeTexture(gl.TEXTURE2);gl.bindTexture(gl.TEXTURE_2D,W.tex);gl.texImage2D(gl.TEXTURE_2D,0,gl.R8,gl.RED,gl.UNSIGNED_BYTE,c);
  for(const[k,v]of[[gl.TEXTURE_MIN_FILTER,gl.LINEAR],[gl.TEXTURE_MAG_FILTER,gl.LINEAR],[gl.TEXTURE_WRAP_S,gl.CLAMP_TO_EDGE],[gl.TEXTURE_WRAP_T,gl.CLAMP_TO_EDGE]])gl.texParameteri(gl.TEXTURE_2D,k,v); gl.activeTexture(gl.TEXTURE0); }
function drawWords(dt){ W.say+=(W.to-W.say)*(1-Math.exp(-dt*(W.to?6:1.6))); if(!W.to&&W.say<.01)W.say=0; if(W.to)W.front=Math.min(1.2,W.front+dt*.45);
  if(W.on||W.breath>0){ W.t+=dt; const p=W.t%10, v=p<4?.5-.5*Math.cos(Math.PI*p/4):.5+.5*Math.cos(Math.PI*(p-4)/6); W.breath=W.on?Math.min(1,W.breath+dt*.5):Math.max(0,W.breath-dt*.5); W.swell=v*W.breath; W.dim=(1-v)*W.breath; } else W.swell=W.dim=0;
  let glow=0; if(W.star){ const s=W.star; s.t+=dt/1.15; if(s.t>=1)W.star=null; else { glow=Math.sin(Math.PI*Math.pow(s.t,.7))*1.3; const go=s.t*.95; gl.uniform4f(blade.u('star'),s.x+s.dx*go,s.y+s.dy*go,s.dx,s.dy); } }
  gl.uniform1i(blade.u('word'),2);gl.uniform2f(blade.u('say'),W.front,W.say);gl.uniform1f(blade.u('swell'),STILL?0:W.swell);gl.uniform1f(blade.u('glow'),glow); }

let paused=STEP,prev=0,tick=0,raf=0;
/* The grass moves while someone is there to see it. Twenty seconds without a hand on anything and it slows to ten frames a
   second; after a minute it stands still, and costs nothing. Without a graphics card every frame is the processor's work,
   so there it stands still after a few seconds. Sound, something to show and a new size wake it. */
const SOFT=/swiftshader|llvmpipe|basic render/i.test(String(gl.getParameter(gl.getExtension('WEBGL_debug_renderer_info')?.UNMASKED_RENDERER_WEBGL??gl.RENDERER)));
const SLOW=SOFT?1000:20000, REST=SOFT?4000:60000; let seen=performance.now();
function wake(ms=REST){ seen=Math.max(seen,performance.now()-REST+ms); if(!raf&&!paused){prev=0;raf=requestAnimationFrame(loop);} }
function loop(n){ const quiet=n-seen; if(paused||quiet>REST){raf=0;return;} raf=requestAnimationFrame(loop); if(prev&&n-prev<(quiet>SLOW?99:16.5))return; const dt=Math.min(prev?(n-prev)/1000:.016,.05); prev=n; render(dt); }
window.livelyWallpaperPlaybackChanged=d=>{let p=false;try{p=!!JSON.parse(d).IsPaused}catch(e){} if(p===paused)return;paused=p;cancelAnimationFrame(raf);raf=0;if(!p)wake();};
if(!STEP){ raf=requestAnimationFrame(loop);
  for(const e of ['pointermove','pointerdown','keydown','wheel','focus','resize'])addEventListener(e,()=>wake(),{capture:true,passive:true});
  document.addEventListener('visibilitychange',()=>wake());
  // What moves for a while wakes it. The rest only has to be seen: one frame, or every reading that arrives would set it going.
  const moves=['gust','write','breathe','star'], settle=window.field.settle; let due=false;
  const once=()=>{ if(!due&&!raf&&!paused){due=true;requestAnimationFrame(()=>{due=false;if(!raf){settle();render(1/60);}});} };
  for(const [k,f] of Object.entries(window.field))window.field[k]=(...a)=>{f.apply(window.field,a); if(moves.includes(k))wake(6000); else once();};
  const heard=window.livelyAudioListener; window.livelyAudioListener=d=>{heard(d);if(A.target[0]>.05||A.target[1]>.05)wake(2000);};
  setInterval(()=>wake(300),60000); }   // the light outside moves on
if(window.ECLIPSE_DEBUG||Q.has('debug')){const t=document.createElement('div');t.id='t';document.body.append(t);let f=0;setInterval(()=>{t.textContent=`${frames-f} frames/s  kicks ${A.kicks}  bass ${A.env[0].toFixed(2)}  puff ${A.puff.toFixed(2)}  energy ${A.energy.toFixed(2)}`;f=frames;},1000);}
/* tests only: move time forward by hand, 16 sound updates a second */
window.advance=(sec,data)=>{const n=Math.round(sec*60);for(let i=0;i<n;i++){const a=Math.floor(vt/62.5);vt+=1000/60;const b=Math.floor(vt/62.5);if(data&&b!==a)livelyAudioListener(data[b%data.length]);render(1/60);}gl.finish();};
