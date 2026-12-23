def safe(q,qs):
 d=1
 for h in reversed(qs):
  if h==q or h-q==d or q-h==d: return False
  d+=1
 return True
def solve(n,k,qs):
 if k==0: return 1
 acc=0
 for q in range(n):
  if safe(q,qs):
   qs.append(q);acc+=solve(n,k-1,qs);qs.pop()
 return acc
print(solve(12,12,[]))
