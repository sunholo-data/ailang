def main():
 acc=0
 for py in range(800):
  for px in range(800):
   cr=px*0.00375-2.0;ci=py*0.00375-1.5;x=y=0.0;i=0
   while i<100 and x*x+y*y<=4.0:
    x,y=x*x-y*y+cr,2.0*x*y+ci;i+=1
   acc+=i
 print(acc)
main()
