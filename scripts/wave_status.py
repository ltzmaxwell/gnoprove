#!/usr/bin/env python3
"""Write what examples/wave*/REPORT.md measured into the READMEs that quote it.

-check changes nothing and fails if a README differs. README_FILE names a copy
of README.md to check instead.
"""
import os, re, sys

os.chdir(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
check = "-check" in sys.argv[1:]
bad = 0
BEGIN, END = "<!-- wave-status:begin -->\n", "<!-- wave-status:end -->"
WHY = {
    "failed": "the prover cannot prove a rule",
    "refused": "gnoprove does not translate part of the code",
    "strict_ai_rejected": "a rule rests on code nobody proved",
    "vacuous": "a rule can never apply, so it proves nothing",
}


def report(w):
    rows = re.findall(r"^\| `([^`]+)` \| (\S+) `([^`]+)` \| (\d+) \|", open(f"examples/wave{w}/REPORT.md").read(), re.M)
    return {name: (mark == "✅", verdict, int(n)) for name, mark, verdict, n in rows}


def put(path, text, old):
    global bad
    if text == old:
        return
    if check:
        print(f"FAIL: {path} differs from examples/wave*/REPORT.md; run python3 scripts/wave_status.py")
        bad = 1
    else:
        open(path, "w").write(text)


def block(path, text, body):
    i, j = text.find(BEGIN), text.find(END)
    if i < 0 or j < i:
        sys.exit(f"FAIL: {path} has no wave-status markers")
    return text[: i + len(BEGIN)] + body + text[j:]


def failing(rep):
    return ", ".join(f"`{n}` (`{v}`)" for n, (ok, v, _) in rep.items() if not ok)


reps = {w: report(w) for w in range(1, 8)}
total = sum(len(r) for r in reps.values())
passed = sum(ok for r in reps.values() for ok, _, _ in r.values())
methods = sum(n for r in reps.values() for ok, _, n in r.values() if ok)
why = "; ".join(f"`{k}`: {v}" for k, v in WHY.items())

body = f"**{passed} of {total} packages prove today ({methods} Viper methods). The other {total - passed} do not, and nothing on this page claims they do.**\n\n"
body += "| Wave | Prove today | Do not prove today |\n| --- | ---: | --- |\n"
for w, r in reps.items():
    body += f"| [Wave {w}](examples/wave{w}/README.md) | {sum(ok for ok, _, _ in r.values())} of {len(r)} | {failing(r) or 'none'} |\n"
body += f"\nWhy a package does not prove: {why}.\n"
path = os.environ.get("README_FILE", "README.md")
old = open(path).read()
put(path, block(path, old, body), old)
path = "docs/wave-tiers.md"
old = open(path).read()
put(path, block(path, old, body.replace("(examples/", "(../examples/")), old)

for w, r in reps.items():
    path = f"examples/wave{w}/README.md"
    old = open(path).read()
    n = sum(ok for ok, _, _ in r.values())
    rest = f" Not proved: {failing(r)}.\n\nWhy: {why}." if n < len(r) else ""
    text = block(path, old, f"**{n} of {len(r)} prove today.**{rest}\n")
    for name, (ok, verdict, _) in r.items():
        mark = f"{'✅' if ok else '❌'} `{verdict}`"
        text, k = re.subn(rf"^(\| \d+ \| `{re.escape(name)}` \|)[^|]*\|", lambda m: f"{m[1]} {mark} |", text, count=1, flags=re.M)
        if k == 0:
            print(f"FAIL: {path} has no scoreboard row for {name}")
            bad = 1
    put(path, text, old)
if not bad:
    print(f"wave status: {passed} of {total} packages prove")
sys.exit(bad)
