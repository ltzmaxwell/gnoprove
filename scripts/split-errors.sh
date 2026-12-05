#!/bin/sh
# Split a -errors log into "a missing specification" and "a fault".
#
# A permission error means the function touches the heap and nothing granted
# it: in -safety mode, where the author's contracts are dropped, that is by
# construction, not a bug. Everything else is ours. Read the second list.
set -e
log="${1:-/tmp/safety-errors.txt}"
python3 - "$log" << 'PY'
import collections, re, sys
perm, other = collections.Counter(), collections.Counter()
shapes = collections.Counter()
for line in open(sys.argv[1]):
    m = re.match(r'(\S+\.gno):', line)
    if not m:
        continue
    f = m.group(1)
    if 'insufficient permission' in line:
        perm[f] += 1
    else:
        other[f] += 1
        msg = re.sub(r'\(check\.vpr@[^)]*\)', '', line[m.end():])
        msg = re.sub(r'`[^`]*`', '_', msg)
        msg = " ".join(msg.split()).strip(" :[]0123456789")
        shapes[msg] += 1
files = set(perm) | set(other)
print(f"files with errors:       {len(files)}")
print(f"  only permissions:      {len([f for f in files if perm[f] and not other[f]])}")
print(f"  something else too:    {len([f for f in files if other[f]])}")
print()
print("what is left once permissions are set aside, by occurrences:")
for msg, n in shapes.most_common(15):
    print(f"{n:6}  {msg[:90]}")
print()
print("files with a non-permission error:")
for f in sorted(f for f in files if other[f]):
    print(f"{other[f]:6}  {f.split('examples/gno.land/')[-1]}")
PY
