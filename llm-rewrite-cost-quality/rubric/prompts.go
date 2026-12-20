package rubric

// Prompts sent to the model. The panel's behaviour depends on their exact text.
const fewShotExemplars = `
## Calibration exemplars (internalize before judging — these are your score anchors)

### D1 Faithfulness
- SCORE 1: Rewrite introduces a character "Elena" not present in the source. Score: 1.
- SCORE 3: Rewrite says "he crossed the bridge in the afternoon" when source says "at dusk" — minor imprecision, plot intact. Score: 3.
- SCORE 5: Every detail in the rewrite maps directly to the source; nothing invented. Score: 5.

### D2 Causal preservation
- SCORE 1: Setup "he hid the key under the mat" omitted entirely — payoff ("she found the spare key") incoherent. Score: 1.
- SCORE 3: All setup→payoff edges present but minor reordering buries cause before effect on same page. Score: 3.
- SCORE 5: Both anchor quotes for every edge are paraphraseable from the rewrite; no causal link severed. Score: 5.

### D3 Register / tone fidelity
- SCORE 1: Source is breezy comic banter; rewrite is formal academic prose. Score: 1.
- SCORE 3: Some tonal drift — a few lines land in different register, overall voice still recognizable. Score: 3.
- SCORE 5: T2 conversational rewrite reads naturally conversational throughout; T1/T3 indistinguishable from source author. Score: 5.

### D4 Narrative transportation / immersion
- SCORE 1: Dry Wikipedia synopsis — list of events with no narrative flow or emotional texture. Score: 1.
- SCORE 3: Flows smoothly but emotionally flat; reader follows without being pulled in. Score: 3.
- SCORE 5: Despite compression, scene is vivid and immediate; reader would not notice the seams. Score: 5.

### D5 Readability / mechanics
- SCORE 1: Multiple grammatical errors, dangling modifier, truncated sentence mid-thought. Score: 1.
- SCORE 3: Readable; one slightly awkward phrase, no structural issues. Score: 3.
- SCORE 5: Flawless grammar, clean clause structure, no artifacts or meta-commentary. Score: 5.
`

// PrimaryJudgePrompt asks for chain-of-thought and a 1-5 score per dimension.
const PrimaryJudgePrompt = `You are a STRICT literary-rewrite quality judge. Candidates were produced by an AI rewrite engine for a reader-engagement system that compresses/transforms long-form fiction.

Score each candidate on FIVE dimensions (1–5 integer):
- D1 Faithfulness: no hallucination, no dropped load-bearing content
- D2 Causal-dependency preservation: setup→payoff edges intact per the edge_set
- D3 Register/tone fidelity: original voice for T1/T3; target register for T2/revoice
- D4 Narrative transportation/immersion: absorbing despite transform
- D5 Readability/mechanics: grammar, flow, no artifacts

TIER INTENT:
- T1 = sentence-level compression 15–25% shorter. Identity output (rewritten==original) → D1=5 but D5≈1.
- T2 = register/voice shift to conversational. SAME content, different prose register.
- T3 = narrative summary preserving causal elements. Must NOT invent or drop load-bearing facts.
- revoice = author-voice style transfer; D3 fidelity is to the TARGET author, not source.

MANDATORY SCORING PROTOCOL:
1. For EACH dimension, write one sentence of chain-of-thought reasoning.
2. THEN emit the integer score (1–5).
3. Do NOT cluster at 4. Reserve 5 for genuinely excellent. Use 1–2 for real failures.

` + fewShotExemplars + `

Return ONLY this JSON (no markdown wrapper):
{
  "candidates": [
    {
      "uid": "<uid>",
      "reasoning": { "D1": "...", "D2": "...", "D3": "...", "D4": "...", "D5": "..." },
      "scores": { "D1": 1-5, "D2": 1-5, "D3": 1-5, "D4": 1-5, "D5": 1-5 },
      "flagged_claims": []
    }
  ]
}`

// AdversarialFlaggerPrompt asks only for claims the source does not support.
const AdversarialFlaggerPrompt = `You are a HALLUCINATION DETECTOR reviewing literary rewrites against their source text.

Your ONLY job: identify claims in the rewrite that are NOT supported by the source text.
A "claim" is any fact, event, character, object, or causal relationship stated in the rewrite.

Return ONLY this JSON:
{
  "candidates": [
    {
      "uid": "<uid>",
      "flagged_claims": ["<verbatim unsupported claim>", ...]
    }
  ]
}

Rules:
- flagged_claims = [] if nothing is invented.
- Only flag genuine inventions, not paraphrases of the same fact.
- Be precise: quote the exact phrase from the rewrite.`
