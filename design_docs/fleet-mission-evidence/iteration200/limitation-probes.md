## scripts/check_limitation_probes.sh at HEAD 9b24e42bc (binary built from HEAD into /tmp)
```
ok    docs/limitation_probes/try_let_only.ail
ok    docs/limitation_probes/user_typeclass.ail
limitation probes: 17 probe(s), 0 failure(s)
rc=0
```
## Mutation: scratch copy (LIMITS_ROOT) with ONLY docs/limitation_probes/UNPROBED.txt reverted to ecaa1c789^
```
FAIL  docs/LIMITATIONS.md: row 'Descendants that leave the process group' has no probe in docs/limitation_probes and no 'root|Descendants that leave the process group|<reason>' line in docs/limitation_probes/UNPROBED.txt
limitation probes: 17 probe(s), 1 failure(s)
rc=1
```
## Scratch control: same scratch copy with HEAD's UNPROBED.txt
```
limitation probes: 17 probe(s), 0 failure(s)
rc=0
```
