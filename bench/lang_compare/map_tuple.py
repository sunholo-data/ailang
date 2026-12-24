s=set()
h=0
for i in range(300000,0,-1):
 p=((i*7919)%300,(i*104729)%301)
 if p in s: h+=1
 else: s.add(p)
print(h+len(s))
