def go():
 s=7
 for i in range(5000000,0,-1): s=(s*31+i)%1000003
 return s
print(go())
