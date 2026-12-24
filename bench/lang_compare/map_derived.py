base={i:0 for i in range(50)}
def go(m):
 for i in range(150000,0,-1):
  k=(i*7919)%5000
  m[k]=m[k]+1 if k in m else 1
 return m
print(len(go(dict(base)))+len(go(dict(base))))
