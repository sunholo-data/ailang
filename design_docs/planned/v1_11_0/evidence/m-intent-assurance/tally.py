import json,collections,random
def load(f): return [json.loads(l) for l in open(f)]
def rep(name,rows):
    c=collections.Counter(r['status'] for r in rows); print('\n##',name,dict(c))
    v=[r for r in rows if r['status']=='VERIFIED']; print(' probe states',dict(collections.Counter(r.get('probe','no_smt') for r in v)))
    ok=[r for r in v if r.get('probe')=='ok']; print(' measured',len(ok),'| ambig',dict(collections.Counter(r['ambig'] for r in ok)),'| pre_sat',dict(collections.Counter(r['pre_sat'] for r in ok)))
    print(' constant body passes',sum(1 for r in ok if r.get('const')),'of',len(ok),'| ensures never mentions result',sum(1 for r in ok if not r['mentions']))
    nb=[r for r in ok if r['sort']!='Bool']; print(' non-Bool: n',len(nb),'ambig',sum(r['ambig']=='sat' for r in nb),'const',sum(bool(r.get('const')) for r in nb))
    return ok
a=rep('ailang repo',load('ailang-repo.jsonl')); p=rep('packages sample',load('packages-sample.jsonl'))
u={}
for r in p: u.setdefault((r['fn'],r['ens'],r['sort']),r)
print('\npackages unique (fn,ensures):',len(u),'ambig',sum(r['ambig']=='sat' for r in u.values()),'const',sum(bool(r.get('const')) for r in u.values()))
print('pkgs in sample',len({r['file'].split('/')[1] for r in p}), 'top',collections.Counter(r['file'].split('/')[1] for r in p).most_common(8))
amb=[r for r in u.values() if r['ambig']=='sat']; random.Random(7).shuffle(amb)
print('\nSAMPLE 30 ambiguous'); 
for r in amb[:30]: print('-',r['file'].replace('packages/',''),r['fn'],r['sort'],'const='+str(r['const']),'|',r['ens'][:170])
