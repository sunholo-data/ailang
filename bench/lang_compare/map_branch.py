def walk(d,x,seen):
 if x in seen: return 0
 if d==0: return len(seen)
 s=seen|{x}
 return (walk(d-1,(x*5+1)%4096,s)+walk(d-1,(x*3+7)%4096,s))%1000003
print(walk(17,1,frozenset([5000,5001])))
