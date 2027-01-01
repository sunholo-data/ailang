import subprocess,sys,re,json,os
from concurrent.futures import ThreadPoolExecutor
root=sys.argv[1]; out=sys.argv[2]
def toks(s): return re.findall(r'"(?:[^"]|"")*"|\|[^|]*\||;[^\n]*|[()]|[^\s()";]+',s)
def parse(s):
    st=[[]]
    for t in toks(s):
        if t.startswith(';'): continue
        if t=='(': st.append([])
        elif t==')':
            x=st.pop(); st[-1].append(x)
        else: st[-1].append(t)
    return st[0]
def sh(x): return x if isinstance(x,str) else '('+' '.join(map(sh,x))+')'
def sub(x,a,b):
    if isinstance(x,str): return b if x==a else x
    return [sub(y,a,b) for y in x]
def has(x,a): return x==a if isinstance(x,str) else any(has(y,a) for y in x)
def z3(q):
    try: p=subprocess.run(['z3','-in','-T:2'],input=q,capture_output=True,text=True,timeout=4)
    except subprocess.TimeoutExpired: return 'timeout',''
    o=p.stdout.strip(); return (o.split('\n')[0] if o else 'empty'),o
CONST={'Int':['0','1','(- 1)'],'Bool':['true','false'],'String':['""'],'Real':['0.0','1.0']}
def analyse(f):
    d=os.path.dirname(f); rel=os.path.relpath(f,root)
    try: p=subprocess.run(['ailang','verify','--verbose','--relax-modules',f],capture_output=True,text=True,timeout=25,cwd=d)
    except subprocess.TimeoutExpired: return [dict(file=rel,fn='*',status='verify_timeout')]
    rows=[]; txt=p.stdout+p.stderr
    parts=re.split(r'(?m)^  (?=[^\s\w] [A-Z]+ )',txt)
    for b in parts[1:]:
        m=re.match(r'\S ([A-Z]+)\s+(\S+)',b)
        if not m: continue
        st,fn=m.groups(); r=dict(file=rel,fn=fn,status=st); rows.append(r)
        if st!='VERIFIED' or 'SMT-LIB:' not in b: continue
        smt=[l[6:] for l in b.split('SMT-LIB:')[1].split('\n') if l.startswith('      ')]
        try: fs=parse('\n'.join(smt))
        except Exception as e: r['probe']='parse_error'; continue
        pre=[];ens=None;sort=None;bad=False
        for x in fs:
            h=x[0] if isinstance(x,list) and x else None
            if h in('check-sat','get-model','get-value','push','pop'): 
                if h=='check-sat': break
                continue
            if h=='define-const' and x[1]=='result': sort=x[2]; continue
            if h=='assert' and isinstance(x[1],list) and x[1][0]=='not' and sort is not None: ens=x[1][1]; continue
            if h=='assert' and '$req_ok_%int64' in sh(x): continue
            if has(x,'result'): bad=True
            pre.append(x)
        if sort is None or ens is None or bad: r['probe']='shape'; continue
        r['sort']=sh(sort); r['mentions']=has(ens,'result'); r['ens']=sh(ens)[:300]
        P='\n'.join(map(sh,pre))
        s0,_=z3(P+'\n(check-sat)'); r['pre_sat']=s0
        q=f"{P}\n(declare-const r1 {sh(sort)})\n(declare-const r2 {sh(sort)})\n(assert {sh(sub(ens,'result','r1'))})\n(assert {sh(sub(ens,'result','r2'))})\n(assert (distinct r1 r2))\n(check-sat)\n(get-model)"
        a,o=z3(q); r['ambig']=a
        if a not in('sat','unsat','unknown','timeout'): r['probe']='z3err'; r['err']=o[:160]; continue
        r['probe']='ok'; r['const']=None
        for c in CONST.get(sh(sort),[]):
            k,_=z3(f"{P}\n(assert (not {sh(sub(ens,'result',c))}))\n(check-sat)")
            if k=='unsat': r['const']=c; break
    return rows
import random
files=sorted(subprocess.run(['/usr/bin/grep','-rlE',r'^[[:space:]]*ensures\b',root,'--include=*.ail'],capture_output=True,text=True).stdout.split())
n=int(sys.argv[3]); tot=len(files)
if n and n<tot: files=sorted(random.Random(20270101).sample(files,n))
from concurrent.futures import as_completed
done=0
with open(out,'w') as fh, ThreadPoolExecutor(5) as ex:
    for fu in as_completed([ex.submit(analyse,f) for f in files]):
        done+=1
        for r in fu.result(): fh.write(json.dumps(r)+'\n')
        fh.flush()
print(tot,'files total;',done,'analysed')
