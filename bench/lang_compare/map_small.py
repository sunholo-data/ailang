def one(i):
 m=dict([("name",i),("age",i+1),("city",3)])
 m["zip"]=i; m["tag"]=4; m["kind"]=5; m["name"]=i*2
 return m.get("name",0)+m.get("zip",0)+m.get("nope",1)+m.get("kind",0)
a=0
for i in range(100000,0,-1): a=(a+one(i))%1000003
print(a)
