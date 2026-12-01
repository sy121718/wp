import re,os,sys,json
root=os.path.abspath(os.path.join(os.path.dirname(__file__),'..','..'))
def funcs(d):
    out=[]
    for fn in sorted(os.listdir(d)):
        if not fn.endswith('.go') or fn.endswith('_test.go'): continue
        src=open(os.path.join(d,fn),encoding='utf-8').read()
        # 顶层函数：以 ^func 开头到下一个 ^} 
        for m in re.finditer(r'^func (?:\([^)]*\) )?(\w+)\(.*?^\}',src,re.S|re.M):
            body=m.group(0); out.append((fn,m.group(1),body,body.count('\n')+1))
    return out
def norm(body):
    body=re.sub(r'//[^\n]*','',body); body=re.sub(r'"[^"\n]*"','S',body)
    toks=re.findall(r'[A-Za-z_]\w*|\d+|[^\s\w]',body)
    res=[]
    for t in toks:
        tl=t.lower()
        if re.search(r'page|presentation|instance|artifact',tl) and t[0].isalpha(): res.append('ID_E')
        elif t[0].isalpha() and t not in ('func','if','else','for','range','return','err','nil','ctx','context','var','const','type','struct','switch','case','default','go','defer','map','string','int','int64','bool','error','true','false','len','append','make','continue','break','select','chan'): res.append('ID')
        else: res.append(t)
    return res
def sh(toks,k=6):
    return {tuple(toks[i:i+k]) for i in range(max(1,len(toks)-k+1))}
P=funcs(os.path.join(root,'internal/module/page/service')); Q=funcs(os.path.join(root,'internal/module/presentation/service'))
Qs=[(f,n,b,l,sh(norm(b))) for f,n,b,l in Q]
res=[]
for f,n,b,l in P:
    if l<15: continue
    s=sh(norm(b)); best=(0,None)
    for f2,n2,b2,l2,s2 in Qs:
        if l2<15: continue
        j=len(s&s2)/max(1,len(s|s2))
        if j>best[0]: best=(j,(f2,n2,l2))
    res.append((f,n,l,best))
tot=sum(l for _,_,l,_ in res)
for thr in (0.5,0.7,0.85):
    sel=[r for r in res if r[3][0]>=thr]
    print(f'相似度≥{thr}: page 函数 {len(sel)} 个，合计 {sum(r[2] for r in sel)} 行（page/service ≥15行函数共 {len(res)} 个/{tot} 行）')
print('--- 相似度≥0.7 的前 15 对')
for f,n,l,(j,m) in sorted([r for r in res if r[3][0]>=0.7],key=lambda r:-r[2])[:15]:
    print(f'  page/{f}:{n}({l}行)  ~  presentation/{m[0]}:{m[1]}({m[2]}行)  sim={j:.2f}')
print('page_publish.go 行数',sum(l for f,n,b,l in P if f=='page_publish.go'),'presentation_publish.go',sum(l for f,n,b,l in Q if f=='presentation_publish.go'))
