# usage: python3 skip_reasons.py <ailang-packages>/packages   (run from this folder)
import json,subprocess,os,collections,random,sys
from concurrent.futures import ThreadPoolExecutor
root=os.path.abspath(sys.argv[1])
fs=sorted({json.loads(l)['file'] for l in open('packages-sample.jsonl')}); fs=random.Random(3).sample(fs,55)
def one(f):
    p=os.path.join(root,f)
    try: o=subprocess.run(['ailang','verify','--json','--relax-modules',p],capture_output=True,text=True,timeout=20,cwd=os.path.dirname(p)).stdout
    except subprocess.TimeoutExpired: return []
    try: return json.loads(o).get('results') or []
    except Exception: return []
with ThreadPoolExecutor(6) as ex: rs=[r for x in ex.map(one,fs) for r in x]
print(len(fs),'files',len(rs),'results',dict(collections.Counter(r['status'] for r in rs)))
print(collections.Counter((r['status'],r.get('reason_code')) for r in rs if r['status']!='verified').most_common(12))
