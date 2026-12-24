m={}
for i in range(300000,0,-1):
 k="word"+str((i*7919)%5000)
 m[k]=m[k]+1 if k in m else 1
print(len(m))
