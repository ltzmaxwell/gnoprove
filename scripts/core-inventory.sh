#!/bin/sh
# Regenerate the function tables and the summary table of docs/core-inventory.md
# from a fresh prover run over the annotated core excerpts.
#   sh scripts/core-inventory.sh            # run the prover (takes the prover lock)
#   REUSE=1 sh scripts/core-inventory.sh    # reuse .pe-inv-*.out already in the tree
#   GNO=../gno                      # pinned Gno checkout (default ../gno)
set -e
cd "$(dirname "$0")/.."
GNO=$(cd "${GNO:-../gno}" && pwd)
P=corpus/gno.land/p/nt
held=0
release() { if [ "$held" = 1 ]; then touch /tmp/prover-free; held=0; fi; }
trap 'release' EXIT INT TERM
acquire() {
	until [ -e /tmp/prover-free ] &&
		[ -z "$(docker ps --filter name=gnoprove- --format '{{.Names}}')" ]; do
		sleep 5
	done
	rm -f /tmp/prover-free
	held=1
}
if [ "${REUSE:-}" = 1 ]; then
	OUT=. ; PFX=.pe-inv-
else
	OUT=$(mktemp -d) ; PFX=
	run() {
		acquire
		./gnoprove -partial -verify -o "$OUT/$PFX$1.vpr" "$2" > "$OUT/$PFX$1.out" 2>&1 || true
		if grep -q 'not translated' "$OUT/$PFX$1.out"; then
			./gnoprove -verify "$2" > "$OUT/$PFX$1-np.out" 2>&1 || true
		fi
		release
	}
	run grc20-ledger $P/grc20/v0/ledger.gno
	run grc20-token $P/grc20/v0/token.gno
	run grc721-ledger $P/grc721/v0/ledger.gno
	run grc721-token $P/grc721/v0/token.gno
	run grc721-tellers $P/grc721/v0/tellers.gno
	run ownable-ownable $P/ownable/v0/ownable.gno
	run ownable-excerpt $P/ownable/v0/ownable_excerpt.gno
	run avl-iterate $P/avl/v0/avl_iterate.gno
	run avl-read $P/avl/v0/avl_read.gno
	run addrset $P/addrset/v0/addrset.gno
fi
python3 - "$GNO" "$OUT" "$PFX" <<'PY'
import re,os,sys,glob
GNO,OUT,PFX=sys.argv[1:4]
PKG=[
 ('grc20','grc20/v0',{'ledger.gno':('grc20-ledger',337),'token.gno':('grc20-token',338)}),
 ('grc721','grc721/v0',{'ledger.gno':('grc721-ledger',339),'token.gno':('grc721-token',340),'tellers.gno':('grc721-tellers',341)}),
 ('ownable','ownable/v0',{'ownable.gno':('ownable-ownable',None),'ownable_excerpt.gno':('ownable-excerpt',331)}),
 ('avl','avl/v0',{'avl_iterate.gno':('avl-iterate',329),'avl_read.gno':('avl-read',335)}),
 ('addrset','addrset/v0',{'addrset.gno':('addrset',334)}),
]
def upfuncs(d):
    out=[]
    for f in sorted(glob.glob(os.path.join(GNO,'examples/gno.land/p/nt',d,'*.gno'))):
        if f.endswith('_test.gno'): continue
        for ln in open(f):
            m=re.match(r'func\s+\(\s*\w+\s+(\*?)(\w+)\s*\)\s+(\w+)\s*\(',ln)
            if m:
                s,r,n=m.groups()
                if n[0].isupper(): out.append((f'({s}{r}).{n}',f'{r}_{n}'))
                continue
            m=re.match(r'func\s+(\w+)\s*\(',ln)
            if m and m.group(1)[0].isupper(): out.append((m.group(1),m.group(1)))
    seen=set(); r=[]
    for d_,t in out:
        if d_ not in seen: seen.add(d_); r.append((d_,t))
    return r
def corpus(path):
    lines=open(path).read().split('\n'); res=[]
    for i,ln in enumerate(lines):
        m=re.match(r'func\s+\(\s*\w+\s+(\*?)(\w+)\s*\)\s+(\w+)\s*\(',ln)
        if m:
            s,r,n=m.groups(); disp=f'({s}{r}).{n}'; tool=f'{r}_{n}'
        else:
            m=re.match(r'func\s+(\w+)\s*\(',ln)
            if not m: continue
            disp=m.group(1); tool=disp
        j=i-1; has=False
        while j>=0 and lines[j].strip().startswith('//'):
            if '@' in lines[j]: has=True
            j-=1
        depth=0; started=False; end=i
        for k in range(i,len(lines)):
            depth+=lines[k].count('{')-lines[k].count('}')
            if '{' in lines[k]: started=True
            if started and depth<=0: end=k; break
        res.append({'disp':disp,'tool':tool,'line':i+1,'end':end+1,'contract':has})
    return res
def split_items(s):
    out=[]; cur=''; depth=0
    for i,ch in enumerate(s):
        if ch=='(': depth+=1
        elif ch==')': depth=max(0,depth-1)
        if ch==',' and depth==0 and i+1<len(s) and s[i+1]==' ':
            out.append(cur); cur=''; continue
        cur+=ch
    if cur: out.append(cur)
    return [x.strip() for x in out if x.strip()]
def runparse(name):
    p=os.path.join(OUT,PFX+name+'.out')
    txt=open(p).read() if os.path.exists(p) else ''
    assumed=[]
    m=re.search(r'ASSUMED \(body not translated, contract taken on trust\): (.*)',txt)
    if m: assumed=[x.strip() for x in m.group(1).split(',')]
    fails={}
    for ln in txt.split('\n'):
        m=re.match(r'.*: in (\w+): (.*)$',ln)
        if m and 'Type checker warning' not in m.group(2): fails.setdefault(m.group(1),m.group(2).strip())
    pre=[]
    m=re.search(r'PREMISES \(contracts the proof assumes\): (.*)',txt)
    if m:
        body=m.group(1)
        if body.startswith('nothing checks them: '):
            pre=[('unchecked',x) for x in split_items(body[len('nothing checks them: '):])]
        else:
            parts=body.split('; nothing checks them: ')
            tested=parts[0].replace('tested on the VM by an oracle (check-premises.sh): ','')
            pre=[('tested',x) for x in split_items(tested)]
            if len(parts)>1: pre+= [('unchecked',x) for x in split_items(parts[1])]
    np={}
    q=os.path.join(OUT,PFX+name+'-np.out')
    if os.path.exists(q):
        for ln in open(q):
            m=re.match(r'.*:(\d+): (.*)$',ln.strip())
            if m: np.setdefault(int(m.group(1)),m.group(2))
    return assumed,fails,pre,np
def mktable(rows):
    out=['| function | // @ contract | status | run.sh |','|---|---|---|---|']
    for r in rows:
        st=r['status']+(' — '+r['detail'] if r['detail'] else '')
        sh='line %s'%r['shline'] if r['shline'] else '—'
        out.append('| `%s` | %s | %s | %s |'%(r['name'],'yes' if r['contract'] else 'no',st,sh))
    return '\n'.join(out)
summary=[]
for pkg,d,files in PKG:
    cdir=os.path.join('corpus/gno.land/p/nt',d)
    fdata={}
    for fn in sorted(os.listdir(cdir)):
        if not fn.endswith('.gno'): continue
        rn,line=files.get(fn,(fn,None))
        fdata[fn]={'line':line,'funcs':corpus(os.path.join(cdir,fn))}
        fdata[fn]['assumed'],fdata[fn]['fails'],fdata[fn]['pre'],fdata[fn]['np']=runparse(rn)
    bydisp={}
    for fn,fd in fdata.items():
        for cf in fd['funcs']: bydisp.setdefault(cf['disp'],[]).append((fn,cf))
    rows=[]
    for disp,tool in upfuncs(d):
        row={'name':disp,'contract':False,'status':'NO CONTRACT','detail':'not in any excerpt','shline':None}
        cands=bydisp.get(disp,[])
        if cands:
            row['contract']=any(c[1]['contract'] for c in cands)
            shs=[fdata[fn]['line'] for fn,cf in cands if fdata[fn]['line']]
            row['shline']=shs[0] if shs else None
            refusals=[(fn,cf) for fn,cf in cands if any(cf['line']<=l<=cf['end'] for l in fdata[fn]['np'])]
            if not row['contract'] and not refusals:
                row['status']='NO CONTRACT'; row['detail']='no // @ contract'
            elif not row['contract']:
                fn,cf=refusals[0]; l=[l for l in fdata[fn]['np'] if cf['line']<=l<=cf['end']][0]
                row['status']='REFUSED'; row['detail']=fdata[fn]['np'][l]+' (no // @ contract)'
            else:
                verdicts=[]
                for fn,cf in cands:
                    fd=fdata[fn]
                    if tool in fd['fails']: verdicts.append(('FAILS',fd['fails'][tool]))
                    elif tool in fd['assumed']: verdicts.append(('ASSUMED','body not translated, contract trusted'))
                    elif any(cf['line']<=l<=cf['end'] for l in fd['np']):
                        l=[l for l in fd['np'] if cf['line']<=l<=cf['end']][0]
                        verdicts.append(('REFUSED',fd['np'][l]))
                    else: verdicts.append(('VERIFIED',''))
                for want in ('FAILS','ASSUMED','REFUSED','VERIFIED'):
                    vs=[v for v in verdicts if v[0]==want]
                    if vs: row['status'],row['detail']=vs[0]; break
                row['detail']=row['detail'][:160]
        rows.append(row)
    print('\n### %s function table\n'%pkg); print(mktable(rows))
    cnt={k:sum(1 for r in rows if r['status']==k) for k in ('VERIFIED','FAILS','REFUSED','ASSUMED','NO CONTRACT')}
    unt=set()
    for fd in fdata.values():
        unt.update(x for k,x in fd['pre'] if k=='unchecked')
    summary.append((pkg,len(rows),cnt,len(unt)))
print('\n## Summary table\n')
print('| package | exported | verified | fails | refused | assumed | no contract | premises unchecked | certificate |')
print('|---|---|---|---|---|---|---|---|---|')
for pkg,n,c,u in summary:
    print('| %s | %d | %d | %d | %d | %d | %d | %d | see the package section |'%(pkg,n,c['VERIFIED'],c['FAILS'],c['REFUSED'],c['ASSUMED'],c['NO CONTRACT'],u))
PY
