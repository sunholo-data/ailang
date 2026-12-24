m0={i:"x" for i in range(5000)}
m=dict(m0); s="abcdefgh"*8192
for i in range(20000,0,-1): m[i%3]=s+str(i)
print(len(m),m0[1])
