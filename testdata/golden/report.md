# Cost-vs-quality frontier

- Candidates: 144 (ok 129)
- Quality keys scored: 70 | judges: vendor-b-judge, vendor-c:lens0, vendor-c:lens1 | judge rows: 210
- Total generation cost: $0.01549
- Composite weights: {"faithfulness":0.35,"causal_preservation":0.25,"style_adherence":0.15,"fluency":0.15,"conciseness":0.1}

## Judge agreement

| Judge A | Judge B | Pearson r | mean abs diff |
|---|---|---|---|
| vendor-b-judge | vendor-c:lens0 | 0.78 | 0.20 |
| vendor-b-judge | vendor-c:lens1 | 0.73 | 0.23 |
| vendor-c:lens0 | vendor-c:lens1 | 0.91 | 0.08 |

Per-judge mean composite: vendor-b-judge=4.47, vendor-c:lens0=4.33, vendor-c:lens1=4.29

## Judge/candidate overlap

Judged units whose serving backend matches the judge:

- vendor-b-judge: 4
- vendor-c:lens0: 0
- vendor-c:lens1: 0

## Config cells (backends pooled)

| tier / model / cache | n | $/call | inTok | cachedTok | outTok | verifier% | Q | Pareto |
|---|---|---|---|---|---|---|---|---|
| T2 big cacheOFF | 24 | 0.00012 | 290 | 0 | 120 | 88% | 4.48 | yes |
| T2 big cacheON | 24 | 0.00024 | 2400 | 2300 | 120 | 63% | 4.48 |  |
| T2 small cacheOFF | 24 | 0.00006 | 290 | 0 | 120 | 96% | 4.32 | yes |
| T2 small cacheON | 24 | 0.00017 | 2400 | 2300 | 120 | 88% | 4.32 |  |
| T3 big cacheOFF | 24 | 0.00004 | 290 | 0 | 120 | 96% | 4.31 | yes |
| T3 big cacheON | 24 | 0.00011 | 2400 | 2300 | 120 | 63% | 4.31 |  |

## Config cells split by serving backend

| tier / model / cache | served by | n | $/call | judged n | Q |
|---|---|---|---|---|---|
| T2 big cacheOFF | none | 2 | - | 0 | - |
| T2 big cacheOFF | vendor-a | 22 | 0.00012 | 22 | 4.48 |
| T2 big cacheON | none | 4 | - | 0 | - |
| T2 big cacheON | vendor-a | 20 | 0.00024 | 0 | - |
| T2 small cacheOFF | none | 1 | - | 0 | - |
| T2 small cacheOFF | vendor-a | 19 | 0.00004 | 19 | 4.36 |
| T2 small cacheOFF | vendor-b | 4 | 0.00016 | 4 | 4.19 |
| T2 small cacheON | none | 2 | - | 0 | - |
| T2 small cacheON | vendor-a | 17 | 0.00010 | 1 | 4.00 |
| T2 small cacheON | vendor-b | 5 | 0.00040 | 0 | - |
| T3 big cacheOFF | vendor-a | 24 | 0.00004 | 24 | 4.31 |
| T3 big cacheON | none | 6 | - | 0 | - |
| T3 big cacheON | vendor-a | 18 | 0.00011 | 0 | - |

## Quality by serving backend (cache settings pooled)

| tier / model | served by | judged n | Q |
|---|---|---|---|
| T2 big | vendor-a | 22 | 4.48 |
| T2 small | vendor-a | 20 | 4.34 |
| T2 small | vendor-b | 4 | 4.19 |
| T3 big | vendor-a | 24 | 4.31 |

## Pareto-optimal cells (maximize Q, minimize $/call)

- T2 big cacheOFF: Q=4.48, $0.00012/call, Q per dollar=36917
- T2 small cacheOFF: Q=4.32, $0.00006/call, Q per dollar=70613
- T3 big cacheOFF: Q=4.31, $0.00004/call, Q per dollar=105232

