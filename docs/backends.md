# Backend agreement

`check-backends.sh` runs every fixture under `testdata/realms` and
every certificate under both backends and tables their agreement.
The table below is from the last full run, held under the per-run
prover cap in force: `GNOPROVE_TIMEOUT` when set, else `10m default`
(that run: 3m).

| outcome | count |
|---|---:|
| agree | 133 |
| disagree | 0 |
| silicon-only | 16 |
| carbon-only | 0 |
| carbon-timeout | 0 |
| carbon-failed | 20 |
| timeout | 0 |
| refused | 34 |
| none | 5 |
| skipped | 0 |

Fixtures are one row per directory: `verified` and `failed` are
verdicts; `refused` and `none` are no-verdict rows kept apart from
`timeout`. Certificates are compared against the Silicon record they
carry: `carbon-timeout` and `carbon-failed` are rechecks where
Carbon's run did not agree. Every non-agree row is listed below.

refused        c104b-closure  silicon=refused carbon=refused
refused        c104b-cond     silicon=refused carbon=refused
silicon-only   c104b-idfn     silicon=failed carbon=timeout
refused        c104b-localstore silicon=refused carbon=refused
silicon-only   c104b-paramset silicon=failed carbon=timeout
refused        c104b-slice    silicon=refused carbon=refused
refused        c104b-structval silicon=refused carbon=refused
refused        c104c-ptrstore silicon=refused carbon=refused
refused        c104c-recvstore silicon=refused carbon=refused
refused        c104d-libfill  silicon=refused carbon=refused
refused        c107b-frozen   silicon=refused carbon=refused
silicon-only   c107c-launder-recv silicon=failed carbon=timeout
silicon-only   c108-import-write silicon=failed carbon=timeout
none           c110-twofile   silicon=none carbon=none
silicon-only   c110b-arrval   silicon=failed carbon=timeout
refused        c110b-exposure silicon=refused carbon=refused
refused        c110c-xapp     silicon=refused carbon=refused
refused        c110c-xappv    silicon=refused carbon=refused
refused        c110d-xpheld   silicon=refused carbon=refused
silicon-only   c110e-shadow   silicon=failed carbon=timeout
refused        c117-persist-closure silicon=refused carbon=refused
refused        c117-persist-elem silicon=refused carbon=refused
refused        c117-persist-field silicon=refused carbon=refused
refused        c117-persist-var silicon=refused carbon=refused
refused        c118-curcall-iface silicon=refused carbon=refused
none           c120-addrparam silicon=none carbon=none
silicon-only   c120-sub       silicon=failed carbon=timeout
silicon-only   c120-thread_bad silicon=failed carbon=timeout
none           c122-localname silicon=none carbon=none
silicon-only   c124-send_bad  silicon=failed carbon=timeout
silicon-only   chal-getter    silicon=failed carbon=timeout
silicon-only   chal104-anyfield silicon=failed carbon=timeout
refused        chal104c-embed silicon=refused carbon=refused
refused        chal104c-fieldref silicon=refused carbon=refused
refused        chal104c-localfn silicon=refused carbon=refused
refused        chal104c-namedres silicon=refused carbon=refused
refused        chal104c-pkgiife silicon=refused carbon=refused
refused        chal104c-strictcb silicon=refused carbon=refused
refused        chal104c-typeswitch silicon=refused carbon=refused
silicon-only   chal104d-unary silicon=failed carbon=timeout
refused        chal104f-directnode silicon=refused carbon=refused
refused        chal104f-ifacelib silicon=refused carbon=refused
refused        chal104f-ifacenode silicon=refused carbon=refused
refused        chal104f-methvalarg silicon=refused carbon=refused
refused        chal104f-methvalcall silicon=refused carbon=refused
refused        chal104f-poslit silicon=refused carbon=refused
none           curcall        silicon=none carbon=none
silicon-only   gen-f1-methval silicon=failed carbon=timeout
silicon-only   handout        silicon=failed carbon=timeout
silicon-only   handout_bad    silicon=failed carbon=timeout
refused        handout_store  silicon=refused carbon=refused
silicon-only   t114-crossrealm1 silicon=failed carbon=timeout
refused        t114-crossrealm9 silicon=refused carbon=refused
none           t114-zrealm17  silicon=none carbon=none
refused        tinv_ew        silicon=refused carbon=refused
carbon-failed  access-accesscontrol.json silicon=PARTIAL carbon=FAILED
carbon-failed  access-poa.json silicon=PARTIAL carbon=INCONCLUSIVE
carbon-failed  commondao-realm.json silicon=PARTIAL carbon=FAILED
carbon-failed  dao-govdao.json silicon=PARTIAL carbon=INCONCLUSIVE
carbon-failed  dao-memberstore.json silicon=PARTIAL carbon=FAILED
carbon-failed  dao-proxy.json silicon=PARTIAL carbon=FAILED
carbon-failed  grc20-token.json silicon=PARTIAL carbon=INCONCLUSIVE
carbon-failed  grc20factory.json silicon=PARTIAL carbon=FAILED
carbon-failed  grc20reg.json  silicon=PARTIAL carbon=INCONCLUSIVE
carbon-failed  grc721-ledger.json silicon=PARTIAL carbon=FAILED
carbon-failed  grc721-tellers.json silicon=PARTIAL carbon=FAILED
carbon-failed  grc721-token.json silicon=PARTIAL carbon=INCONCLUSIVE
carbon-failed  names-preregister.json silicon=PARTIAL carbon=FAILED
carbon-failed  ownable-ownable.json silicon=PARTIAL carbon=INCONCLUSIVE
carbon-failed  ownable-ownable2step.json silicon=PARTIAL carbon=FAILED
carbon-failed  ownable.json   silicon=PARTIAL carbon=FAILED
carbon-failed  users-init.json silicon=PARTIAL carbon=FAILED
carbon-failed  users-store.json silicon=PARTIAL carbon=FAILED
carbon-failed  blog.cert.json silicon=PARTIAL carbon=FAILED
carbon-failed  dao.cert.json  silicon=PARTIAL carbon=FAILED
