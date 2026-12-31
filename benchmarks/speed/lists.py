t = 0
for k in range(40, 0, -1):
    t += sum(filter(lambda x: x % 3 == 0, map(lambda x: x * 2 + k, list(range(1, 5001)))))
print(t)
