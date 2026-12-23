from functools import reduce
xs=list(range(1000000))
ys=[x for x in [x*7+1 for x in xs] if x%3==0]
print(reduce(lambda a,x:(a+x)%1000003,ys,0))
