# Cost-vs-quality frontier

- Candidates: 8 (ok 7)
- Quality keys scored: 6 | judges: Vendor-B-judge, ghost, vendor-a:lens, zeta | judge rows: 19
- Total generation cost: $0.50052
- Composite weights: {"faithfulness":0.35,"causal_preservation":0.25,"style_adherence":0.15,"fluency":0.15,"conciseness":0.1}

## Judge agreement

| Judge A | Judge B | Pearson r | mean abs diff |
|---|---|---|---|
| Vendor-B-judge | ghost | - | - |
| Vendor-B-judge | vendor-a:lens | 1.00 | 0.50 |
| Vendor-B-judge | zeta | 1.00 | 0.25 |
| ghost | vendor-a:lens | - | - |
| ghost | zeta | - | - |
| vendor-a:lens | zeta | 1.00 | 0.75 |

Per-judge mean composite: Vendor-B-judge=3.24, ghost=-, vendor-a:lens=3.74, zeta=2.99

## Judge/candidate overlap

Judged units whose serving backend matches the judge:

- Vendor-B-judge: 1
- ghost: 0
- vendor-a:lens: 1
- zeta: 0

## Config cells (backends pooled)

| tier / model / cache | n | $/call | inTok | cachedTok | outTok | verifier% | Q | Pareto |
|---|---|---|---|---|---|---|---|---|
| T2 m cacheOFF | 1 | 0.00013 | 101 | 0 | 3 | 100% | 4.21 | yes |
| T2 m cacheON | 1 | 0.00038 | 101 | 0 | 3 | 100% | 4.21 |  |
| t2 mx cacheON | 1 | 0.00000 | 0 | 0 | 0 | 100% | 4.08 | yes |
| undefined q cacheOFF | 1 | - | - | - | - | 0% | 3.09 |  |
| T2 M_x cacheOFF | 1 | 0.00001 | 101 | 0 | 3 | 100% | 2.76 |  |
| T2 m.x cacheOFF | 1 | 0.00002 | 101 | 0 | 3 | 100% | 2.48 |  |
| T10 m x cacheOFF | 1 | 0.50000 | 101 | 0 | 3 | 100% | - |  |
| T3 q cacheOFF | 1 | - | - | - | - | 0% | - |  |

## Config cells split by serving backend

| tier / model / cache | served by | n | $/call | judged n | Q |
|---|---|---|---|---|---|
| T10 m x cacheOFF | Alpha | 1 | 0.50000 | 0 | - |
| T2 M_x cacheOFF | vendor_a | 1 | 0.00001 | 1 | 2.76 |
| T2 m.x cacheOFF | vendor-a | 1 | 0.00002 | 1 | 2.48 |
| T2 m cacheOFF | Vendor-B | 1 | 0.00013 | 1 | 4.21 |
| T2 m cacheON | vendor-a | 1 | 0.00038 | 0 | - |
| t2 mx cacheON | zeta | 1 | 0.00000 | 0 | - |
| T3 q cacheOFF | none | 1 | - | 0 | - |
| undefined q cacheOFF | none | 1 | - | 1 | 3.09 |

## Quality by serving backend (cache settings pooled)

| tier / model | served by | judged n | Q |
|---|---|---|---|
| T2 M_x | vendor_a | 1 | 2.76 |
| T2 m.x | vendor-a | 1 | 2.48 |
| T2 m | Vendor-B | 1 | 4.21 |
| t2 mx | unmatched | 1 | 4.08 |
| undefined q | none | 1 | 3.09 |

## Pareto-optimal cells (maximize Q, minimize $/call)

- T2 m cacheOFF: Q=4.21, $0.00013/call, Q per dollar=33667
- t2 mx cacheON: Q=4.08, $0.00000/call, Q per dollar=4083333333

