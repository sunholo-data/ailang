m={str(i):i for i in range(200000)}
a=0
for i in range(1000000,0,-1):
 v=m.get(str((i*7919)%200000))
 if v is not None: a=(a+v)%1000003
print(a)
