m={i*7:i for i in range(5000)}
a=0
for i in range(100,0,-1):
 for k,v in sorted(m.items(), key=lambda p: str(p[0])): a=(a*31+k+v)%1000003
 m[i]=i
print(a)
