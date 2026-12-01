#version 460 core
#include <flutter/runtime_effect.glsl>
precision highp float;
out vec4 fragColor;
vec2 glFrag;
#define N 24
uniform vec2 uRes;uniform float uPx;uniform float uCount;
uniform vec4 uC[N];uniform vec4 uQ[N];uniform vec4 uAl[N];
uniform float uH;uniform vec3 uSun;uniform vec3 uSunCol;uniform vec3 uSkyCol;
uniform vec3 uIOR;uniform float uBlue;uniform float uLamp;uniform float uOpq;uniform float uChroma;
float hash(vec2 q){return fract(sin(dot(q,vec2(12.9898,78.233)))*43758.5453);}
vec2 toL(vec2 p,vec4 c,vec4 q){vec2 d=p-c.xy;return vec2(q.x*d.x+q.y*d.y,q.x*d.y-q.y*d.x);}
vec2 rotL(vec2 v,vec4 q){return vec2(q.x*v.x+q.y*v.y,q.x*v.y-q.y*v.x);}
vec2 rotW(vec2 v,vec4 q){return vec2(q.x*v.x-q.y*v.y,q.y*v.x+q.x*v.y);}
bool segRect(vec2 a,vec2 b,vec4 r){
 vec2 d=b-a;d=vec2(abs(d.x)<1e-5?1e-5:d.x,abs(d.y)<1e-5?1e-5:d.y);
 vec2 t0=(r.xy-a)/d;vec2 t1=(r.zw-a)/d;vec2 tn=min(t0,t1);vec2 tf=max(t0,t1);
 return max(max(tn.x,tn.y),0.0)<=min(min(tf.x,tf.y),1.0);}
bool segCirc(vec2 a,vec2 b,vec2 c,float rr){
 vec2 d=b-a;vec2 f=a-c;float C=dot(f,f)-rr*rr;if(C<=0.0)return true;
 float A=max(dot(d,d),1e-6);float B=dot(f,d);float disc=B*B-A*C;if(disc<0.0)return false;
 float t=(-B-sqrt(disc))/A;return t>=0.0&&t<=1.0;}
bool rounded(vec2 a,vec2 b,vec4 r,float q){
 if(segRect(a,b,vec4(r.x,r.y+q,r.z,r.w-q))||segRect(a,b,vec4(r.x+q,r.y,r.z-q,r.w)))return true;
 return segCirc(a,b,vec2(r.x+q,r.y+q),q)||segCirc(a,b,vec2(r.z-q,r.y+q),q)||segCirc(a,b,vec2(r.x+q,r.w-q),q)||segCirc(a,b,vec2(r.z-q,r.w-q),q);}
bool slabL(vec3 o,vec3 d,vec4 r,float q,out float tE,out float tX,out float ax){
 float dx=abs(d.x)<1e-5?1e-5:d.x;float dy=abs(d.y)<1e-5?1e-5:d.y;float dz=max(d.z,1e-5);
 float tx0=(r.x-o.x)/dx;float tx1=(r.z-o.x)/dx;float ty0=(r.y-o.y)/dy;float ty1=(r.w-o.y)/dy;
 float txn=min(tx0,tx1);float txf=max(tx0,tx1);float tyn=min(ty0,ty1);float tyf=max(ty0,ty1);
 tE=max(txn,tyn);tX=min(min(txf,tyf),(uH-o.z)/dz);ax=txn>tyn?0.0:1.0;
 if(tX<=1e-3||tE>=tX)return false;
 if(tE<=1e-3){
  if(q<0.5)return false;
  vec2 h=abs(o.xy-0.5*(r.xy+r.zw))-0.5*(r.zw-r.xy)+q;
  if(length(max(h,0.0))+min(max(h.x,h.y),0.0)-q<=0.0)return false;
  tE=1e-3;
 }
 if(q<0.5)return true;
 return rounded((o+d*tE).xy,(o+d*tX).xy,r,q);}
bool slabT(vec3 o,vec3 d,vec4 c,vec4 q,out float tE,out float tX,out float ax){
 return slabL(vec3(toL(o.xy,c,q),o.z),vec3(rotL(d.xy,q),d.z),vec4(-c.zw,c.zw),q.z,tE,tX,ax);}
vec2 fres(float ci,float n){
 float ct=sqrt(max(1.0-(1.0-ci*ci)/(n*n),0.0));
 float rs=(ci-n*ct)/(ci+n*ct);float rp=(n*ci-ct)/(n*ci+ct);
 return vec2(rs*rs,rp*rp);}
float fresT2(float ci,float n){vec2 R=fres(ci,n);vec2 T=1.0-R;return 0.5*(T.x*T.x+T.y*T.y);}
float fresR(float ci,float n){vec2 R=fres(ci,n);return 0.5*(R.x+R.y);}
float guideL(vec3 D,vec3 E,vec4 r,float ax,float n,float alpha,out float k,out vec3 X){
 float Da=ax<0.5?D.x:D.y;float Db=ax<0.5?D.y:D.x;
 float wa=ax<0.5?(r.z-r.x):(r.w-r.y);float wb=max(ax<0.5?(r.w-r.y):(r.z-r.x),1.0);
 float b0=ax<0.5?r.y:r.x;float Eb=ax<0.5?E.y:E.x;
 float db=Db/n;float dz=D.z/n;float da=sqrt(max(1.0-db*db-dz*dz,1e-6));
 float s=wa/da;
 float u=Eb-b0+db*s;
 k=mod(abs(floor(u/wb)),2.0);
 float f=mod(u,2.0*wb);f=f>wb?2.0*wb-f:f;
 float xa=(ax<0.5?E.x:E.y)+sign(Da)*wa;float ze=E.z+dz*s;
 X=ax<0.5?vec3(xa,b0+f,ze):vec3(b0+f,xa,ze);
 if(ze>uH)return 0.0;
 return fresT2(abs(Da),n)*exp(-alpha*s);}
float guideT(vec3 D,vec3 E,vec4 c,vec4 q,float ax,float n,float alpha,out float k,out vec3 X){
 vec3 Xl;float t=guideL(vec3(rotL(D.xy,q),D.z),vec3(toL(E.xy,c,q),E.z),vec4(-c.zw,c.zw),ax,n,alpha,k,Xl);
 X=vec3(rotW(Xl.xy,q)+c.xy,Xl.z);return t;}
vec3 thru(vec3 X,vec3 L,float skip){
 vec3 T=vec3(1.0);
 for(int j=0;j<N;j++){
  if(float(j)>=uCount)break;
  if(abs(float(j)-skip)<0.5)continue;
  float tE2;float tX2;float ax2;
  if(slabT(X,L,uC[j],uQ[j],tE2,tX2,ax2)){T*=0.84*exp(-uAl[j].rgb*(tX2-tE2));}
 }
 return T;}
bool hit(vec3 O,vec3 D,float skip,out float tE,out float tX,out float ax,out vec4 c,out vec4 q,out vec3 al,out float id){
 tE=1e9;tX=0.0;ax=0.0;c=vec4(0.0,0.0,1.0,1.0);q=vec4(1.0,0.0,0.0,0.0);al=vec3(0.0);id=-1.0;
 for(int i=0;i<N;i++){
  if(float(i)>=uCount)break;
  if(abs(float(i)-skip)<0.5)continue;
  float a;float b;float e;
  if(slabT(O,D,uC[i],uQ[i],a,b,e)&&a<tE){tE=a;tX=b;ax=e;c=uC[i];q=uQ[i];al=uAl[i].rgb;id=float(i);}
 }
 return id>-0.5;}
vec3 flipd(vec3 L,float fx,float fy){return vec3(fx>0.5?-L.x:L.x,fy>0.5?-L.y:L.y,L.z);}
vec3 leg2(vec3 O,vec3 L,float fx,float fy,float skip){
 vec3 D=flipd(L,fx,fy);
 float tE;float tX;float ax;vec4 c;vec4 q;vec3 al;float id;
 if(!hit(O,D,skip,tE,tX,ax,c,q,al,id))return (fx+fy)<0.5?vec3(1.0):vec3(0.0);
 float fa=ax<0.5?fx:fy;float fb=ax<0.5?fy:fx;
 if(fa>0.5)return vec3(0.0);
 vec3 E=O+D*tE;
 vec3 T;float k;vec3 X;
 T.r=guideT(D,E,c,q,ax,uIOR.r,al.r,k,X);if(abs(k-fb)>0.5)T.r=0.0;
 T.b=guideT(D,E,c,q,ax,uIOR.b,al.b,k,X);if(abs(k-fb)>0.5)T.b=0.0;
 T.g=guideT(D,E,c,q,ax,uIOR.g,al.g,k,X);if(abs(k-fb)>0.5)T.g=0.0;
 return T*thru(X,L,id);}
vec3 direct(vec3 P3,vec3 S){
 vec3 L=normalize(S-P3);
 if(L.z<=0.0)return vec3(0.0);
 vec3 sum=vec3(0.0);
 for(int qi=0;qi<4;qi++){
  float fx=mod(float(qi),2.0);float fy=float(qi/2);
  vec3 D=flipd(L,fx,fy);
  float tE;float tX;float ax;vec4 bc;vec4 bq;vec3 al;float bi;
  if(!hit(P3,D,-1.0,tE,tX,ax,bc,bq,al,bi)){if(qi==0)sum+=vec3(1.0);continue;}
  vec3 E=P3+D*tE;
  float fa=ax<0.5?fx:fy;float fb=ax<0.5?fy:fx;
  vec2 Dl=rotL(D.xy,bq);
  float ci=abs(ax<0.5?Dl.x:Dl.y);
  vec3 Rf=vec3(fresR(ci,uIOR.r),fresR(ci,uIOR.g),fresR(ci,uIOR.b));
  float wa=ax<0.5?2.0*bc.z:2.0*bc.w;
  float ct=sqrt(max(1.0-(1.0-ci*ci)/(uIOR.g*uIOR.g),1e-6));
  float s2=2.0*wa/ct;
  float bb=E.z+s2*L.z/uIOR.g<uH?1.0:0.0;
  vec3 Tf=1.0-Rf;
  sum+=(Rf+Tf*Tf*Rf*exp(-al*s2)*bb)*leg2(E,L,ax<0.5?1.0-fx:fx,ax<0.5?fy:1.0-fy,bi);
  if(fa>0.5)continue;
  vec3 T;float k;vec3 X;vec3 m;
  T.r=guideT(D,E,bc,bq,ax,uIOR.r,al.r,k,X);m.r=abs(k-fb);
  T.b=guideT(D,E,bc,bq,ax,uIOR.b,al.b,k,X);m.b=abs(k-fb);
  T.g=guideT(D,E,bc,bq,ax,uIOR.g,al.g,k,X);m.g=abs(k-fb);
  vec3 onT=thru(X,L,bi);
  vec3 offT=vec3(0.0);
  if(m.r+m.g+m.b>0.5)offT=leg2(X,L,ax<0.5?0.0:1.0,ax<0.5?1.0:0.0,bi);
  sum+=T*mix(onT,offT,m);
 }
 return sum*L.z;}
void main(){
 glFrag=vec2(FlutterFragCoord().x,uRes.y-FlutterFragCoord().y);
 vec2 P=vec2(glFrag.x,uRes.y-glFrag.y)*uPx;
 for(int i=0;i<N;i++){
  if(float(i)>=uCount)break;
  vec4 c=uC[i];vec4 q=uQ[i];vec2 Pl=toL(P,c,q);vec2 hs=c.zw;float rq=min(q.z,min(hs.x,hs.y));
  vec2 qd=abs(Pl)-hs+rq;float sd=length(max(qd,0.0))+min(max(qd.x,qd.y),0.0)-rq;
  if(sd<0.0){
   vec2 g=(qd.x>0.0&&qd.y>0.0)?normalize(qd):(qd.x>qd.y?vec2(1.0,0.0):vec2(0.0,1.0));
   vec2 sg=vec2(Pl.x>=0.0?1.0:-1.0,Pl.y>=0.0?1.0:-1.0);
   P=rotW(Pl+sg*g*(0.5*uPx-sd),q)+c.xy;
   break;
  }
 }
 vec3 P3=vec3(P,0.0);
 vec3 light=vec3(0.0);float clear=0.0;
 {
  vec3 toS=normalize(uSun-P3);
  vec3 t1=normalize(cross(toS,vec3(0.0,0.0,1.0))+vec3(1e-4,0.0,0.0));
  vec3 t2=cross(toS,t1);
  float a=hash(glFrag.xy)*6.2831853;float ca=cos(a);float sa=sin(a);
  for(int k=0;k<4;k++){
   float fk=float(k)*1.5707963;
   vec2 o=vec2(cos(fk),sin(fk))*0.5;
   o=vec2(o.x*ca-o.y*sa,o.x*sa+o.y*ca);
   vec3 Sk=uSun+(t1*o.x+t2*o.y)*uLamp;
   light+=direct(P3,Sk);
   clear+=max(normalize(Sk-P3).z,0.0);
  }
  light*=0.25;clear*=0.25;
 }
 vec3 V=vec3(1.0);
 for(int i=0;i<N;i++){
  if(float(i)>=uCount)break;
  vec4 c=uC[i];vec4 q=uQ[i];vec2 Pl=toL(P,c,q);vec2 hs=c.zw;float rq=q.z;
  vec2 qd=abs(Pl)-hs+rq;float d=max(length(max(qd,0.0))+min(max(qd.x,qd.y),0.0)-rq,0.0);
  vec2 to=-Pl;float dc=max(length(to),1.0);vec2 u=to/dc;
  float rp=abs(hs.x*u.y)+abs(hs.y*u.x);float ra=abs(hs.x*u.x)+abs(hs.y*u.y);
  float dphi=2.0*atan(rp,max(dc-ra,1.0));
  float F=dphi/6.2831853*(1.0-d/sqrt(d*d+uH*uH));
  vec3 Ts=0.88*exp(-uAl[i].rgb*min(2.0*hs.x,2.0*hs.y));
  V-=F*(1.0-Ts);
 }
 V=max(V,0.0);
 vec3 full=0.838*(uSunCol*light+uSkyCol*V);
 vec3 open=0.838*(uSunCol*clear+uSkyCol);
 vec3 r=full/max(open,vec3(1e-5));
 float yr=dot(r,vec3(0.2126,0.7152,0.0722));
 vec3 lin=open*max(vec3(mix(1.0,yr,uOpq))+(r-yr)*uChroma,0.0);
 float ys=max(dot(lin,vec3(-0.0715,0.6447,0.4267)),0.0);
 lin=mix(lin,ys*vec3(0.7062,0.9899,1.9656),uBlue);
 vec3 col=pow(clamp(lin,0.0,1.0),vec3(1.0/2.2));
 col+=(hash(glFrag.xy+17.0)-0.5)/255.0;
 fragColor=vec4(col,1.0);
}
