// Compares random screen commands sent directly to xterm.js and through the converter.
// Usage: npm install --prefix /tmp/xt @xterm/headless@6.0.0 && NODE_PATH=/tmp/xt/node_modules node tools/replay/compare.js [cases] [seed]
// About 1 in 100 cases differs because of xterm.js habits (saved cursor after scrolling).
const {Terminal}=require('@xterm/headless');const fs=require('fs');const {execFileSync}=require('child_process');
const S=require('os').tmpdir()+'/khmer-font-test/';fs.mkdirSync(S,{recursive:true});execFileSync('go',['build','-o',S+'replay','.'],{cwd:__dirname});const C=40,R=12,N=+process.argv[2]||1500,seed0=+process.argv[3]||1;
let st=seed0;const rnd=n=>{st=(st*1103515245+12345)&0x7fffffff;return (st>>8)%n};const pick=a=>a[rnd(a.length)];
const E='\x1b[';
const ops=[()=>'hello world '.slice(rnd(8)),()=>'x'.repeat(rnd(60)),()=>'\r\n',()=>'\n',()=>'\r',()=>'\t',()=>'\b',()=>pick(['漢字','│──│','é']),
()=>E+(1+rnd(R))+';'+(1+rnd(C))+'H',()=>E+rnd(6)+pick([...'ABCDEFG']),()=>E+rnd(3)+'J',()=>E+rnd(3)+'K',()=>E+rnd(6)+pick([...'PX@LM']),
()=>E+pick(['0','1','31','44','38;5;200','48;2;1;2;3','7','4','27','39','49','1;32'])+'m',()=>{let a=1+rnd(R-1);return E+a+';'+(a+1+rnd(R-a))+'r'},()=>E+'r',
()=>'\x1b8',()=>'\x1bM',()=>'\x1bD',()=>'\x1bE',()=>E+'?1049h',()=>E+'?1049l',()=>E+'?25'+pick(['l','h']),()=>E+(1+rnd(R))+'d',()=>'line '+rnd(99)+'\r\n'];
const dir=S+'fuzz'+seed0+'/';fs.rmSync(dir,{recursive:true,force:true});fs.mkdirSync(dir);
const cases=[];for(let i=0;i<N;i++){let s='';const k=5+rnd(60);for(let j=0;j<k;j++)s+=pick(ops)();cases.push(s);fs.writeFileSync(dir+i,s)}
execFileSync(S+'replay',[C,R,'mac',...cases.map((_,i)=>dir+i)]);
const run=d=>new Promise(r=>{const t=new Terminal({cols:C,rows:R,allowProposedApi:true,scrollback:1000});t.write(d,()=>r(t))});
const dump=(t)=>{const b=t.buffer.active,o=[];for(let y=0;y<R;y++){const l=b.getLine(b.baseY+y);let s='';for(let x=0;x<C;x++){const c=l.getCell(x);s+=(c.getChars()||' ')+(c.getBgColorMode()||c.isInverse()||c.isUnderline()||c.getChars().trim()?[c.getFgColorMode()+'.'+c.getFgColor(),c.getBgColorMode()+'.'+c.getBgColor(),c.isBold()?1:0,c.isInverse()?1:0,c.isUnderline()?1:0]:'')+'|'}o.push(s)}return o};
const txt=t=>{const b=t.buffer.normal,o=[];for(let y=0;y<b.baseY;y++)o.push(b.getLine(y).translateToString(true));return o};

const check=async(list,tag)=>{list.forEach((c,i)=>fs.writeFileSync(dir+tag+i,c));execFileSync(S+'replay',[C,R,'mac',...list.map((_,i)=>dir+tag+i)]);const out=[];
for(let i=0;i<list.length;i++){const a=await run(list[i]),b=await run(fs.readFileSync(dir+tag+i+'.out'));const A=dump(a),B=dump(b);
const cur=t=>[Math.min(t.buffer.active.cursorX,C-1),t.buffer.active.cursorY]+'';const y=A.findIndex((l,y)=>l!==B[y]);
out.push(y>=0?'screen row '+y+'\n   A '+A[y].replace(/ \|/g,'_')+'\n   B '+B[y].replace(/ \|/g,'_'):cur(a)!==cur(b)?'cursor '+cur(a)+' / '+cur(b):txt(a).join('\n')!==txt(b).join('\n')?'scrollback '+JSON.stringify(txt(a))+' / '+JSON.stringify(txt(b)):'');a.dispose();b.dispose()}return out};
const split=s=>s.match(/\x1b\[[0-9;?]*[A-Za-z@]|\x1b.|[^\x1b]/g)||[];
(async()=>{const res=await check(cases,'c');const kinds={};const bad=[];res.forEach((r,i)=>{if(r){const k=r.split(' ')[0];kinds[k]=(kinds[k]||0)+1;bad.push(i)}});
console.log('cases',N,'different',bad.length,kinds);const seen=new Set();
for(const i of bad.slice(0,14)){const kind=res[i].split(' ')[0];let t=split(cases[i]);let size=t.length>>1;
while(size>=1){const cand=[];for(let j=0;j<t.length;j+=size)cand.push([...t.slice(0,j),...t.slice(j+size)]);const r=await check(cand.map(c=>c.join('')),'s');const k=r.findIndex(x=>x.split(' ')[0]===kind);if(k>=0){t=cand[k];size=Math.min(size,t.length>>1)||1;if(!t.length)break}else size>>=1}
const m=t.join('');const key=m.replace(/\d+/g,'n');if(seen.has(key))continue;seen.add(key);console.log(i,JSON.stringify(m),(await check([m],'s'))[0])}})();
