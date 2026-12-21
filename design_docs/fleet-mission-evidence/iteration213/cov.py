import sys,collections
pat=sys.argv[2]
t=collections.defaultdict(int);c=collections.defaultdict(int)
# union over duplicate blocks (cross-pkg profiles repeat blocks)
blk={}
for l in open(sys.argv[1]):
    if l.startswith('mode:'):continue
    k,n,cnt=l.split();n=int(n);cnt=int(cnt)
    f=k.split(':')[0]
    blk[(k)]=(f,n,max(cnt,blk.get(k,(0,0,0))[2]))
for k,(f,n,cnt) in blk.items():
    t[f]+=n
    if cnt>0:c[f]+=n
for f in sorted(t):
    if pat in f: print(f,c[f],t[f],"%.1f%%"%(100*c[f]/t[f]))
