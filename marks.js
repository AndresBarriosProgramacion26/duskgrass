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
  /* none of the small things that are only there to please */
  quiet(v){F.quiet=v;},
  show(g,on){M.to[g]=on?1:0;},
  hot(id){M.hot=id;},
  set(g,list){ M.lists[g]=list; let i=0; for(let k=0;k<GROUPS;k++)for(const b of M.lists[k]){ if(i>=MAXM)break; const H=innerHeight,W=innerWidth,o=i++*MF;
      M.data.set([(b.x/W-.5)*asp,.5-b.y/H,b.h/H,b.lean,b.w/H,b.pale,b.shade,b.seed,k,b.id??-2,b.wind??.5,0],o); }
    M.n=i; gl.bindBuffer(gl.ARRAY_BUFFER,M.buf); gl.bufferSubData(gl.ARRAY_BUFFER,0,M.data,0,i*MF); },
  /* flowers among the day's blades, for things that are finished: x and y of the foot, height and lean like the blades. A new one opens slowly. */
  flowers(list){ const now=clock(); B.list=list.slice(-MAXB).map(b=>({...b,from:B.list.find(o=>o.id===b.id)?.from??(b.old?-1e9:now)})); },
  /* a breeze across the whole field: for something finished; the other way for something taken back */
  gust(back){if(!STILL&&!F.quiet)G.run={t:0,dir:back?-1:1};},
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
const MAXB=12, B={list:[],foot:new Float32Array(MAXB*4),more:new Float32Array(MAXB*4)}, BEND=`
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
function drawFlowers(){ const n=F.quiet?0:B.list.length,show=M.show[0]; if(!n||show<.01)return; const now=clock(),H=innerHeight,W=innerWidth;
  B.list.forEach((b,i)=>{ const g=STILL?1:Math.min(1,(now-b.from)/2600),e=1-Math.pow(1-g,3); B.foot.set([(b.x/W-.5)*asp,.5-b.y/H,b.h/H,b.lean],i*4); B.more.set([e,b.seed,b.w/H,b.size/H*(.3+.7*e)],i*4); });
  gl.enable(gl.BLEND);gl.blendFunc(gl.ONE,gl.ONE_MINUS_SRC_ALPHA); for(const p of [stem,bloom]){ gl.useProgram(p.p);gl.uniform1i(p.u('st'),0);gl.uniform1f(p.u('asp'),asp);gl.uniform1f(p.u('show'),show);gl.uniform4fv(p.u('foot'),B.foot);gl.uniform4fv(p.u('more'),B.more);
    if(p===stem)gl.drawArraysInstanced(gl.TRIANGLE_STRIP,0,(MSEG+1)*2,n);else{gl.uniform1f(p.u('tall'),cv.height);gl.drawArrays(gl.POINTS,0,n);} } gl.disable(gl.BLEND); }
