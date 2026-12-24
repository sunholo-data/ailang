m={};vs=[]
for i in range(20000,0,-1):
 m=dict(m);m[(i*7919)%5000]=i;vs.append(m)
a=0
for m in vs:
 n=dict(m);n[9999]=1;a+=len(n)+m.get(17,0)
print(a)
