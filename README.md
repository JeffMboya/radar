# radar

An AI-powered arXiv research digest for developers. Fetches the latest papers, extracts semantic dependency graphs (what causes what, what enables what), scores each paper on build potential, and surfaces the most actionable findings first.

Inspired by [DAGverse](https://arxiv.org/abs/2603.25293) — instead of just summarizing, radar extracts the dependency structure that makes each paper's insight actually usable.

## Install

**Binary (recommended)**

Download from [Releases](https://github.com/JeffMboya/radar/releases) for your platform.

**From source**

```bash
go install github.com/JeffMboya/radar@latest
```

## Setup

```bash
export ANTHROPIC_API_KEY=sk-ant-...
```

Add to your `~/.zshrc` or `~/.bashrc` to persist.

## Usage

```bash
# Today's top 10 cs.AI papers
radar

# Filter by keyword (searches titles)
radar agents
radar "chain of thought"

# Different arXiv category
radar --topic cs.LG transformers
radar --topic cs.CL "instruction following"
radar --topic cs.CV

# Show only high build-signal papers (score ≥ 7)
radar --build
radar --build agents

# Fetch more papers
radar --n 25

# Show full abstracts
radar -v

# Skip cache and re-analyze
radar --no-cache
```

## Output

Each paper gets a card:

```
[1] Cross-Model Disagreement as a Label-Free Correctness Signal
    Gorbett, Jana  ·  2603.24963  ·  27 Mar 2026

    ↳ Model disagreement reliably predicts answer incorrectness
      without requiring any labeled data.

    DEPS
    model_diversity → disagreement_score  (drives)
    disagreement_score → answer_quality  (predicts)
    answer_quality → human_review  (informs)

    BUILD  ████████░░  8/10  ·  confidence-scorer CLI — wraps LLM
           calls with N model variants, flags low-agreement responses
    #evaluation  #multi-model  #reliability
    https://arxiv.org/abs/2603.24963

────────────────────────────────────────────────────────────────
```

Papers are sorted by **build signal** (highest first):

| Score | Meaning |
|-------|---------|
| 9–10  | Ship this week |
| 7–8   | Build in 1–2 weeks with Claude API |
| 5–6   | Interesting but needs research |
| 1–4   | Theoretical, no near-term application |

## Caching

Analyzed papers are cached at `~/.radar/cache.json` for 7 days. Run `radar --no-cache` to force re-analysis.

## Supported categories

Any [arXiv category](https://arxiv.org/category_taxonomy) works. Common ones:

| Flag | Area |
|------|------|
| `cs.AI` | Artificial Intelligence (default) |
| `cs.LG` | Machine Learning |
| `cs.CL` | Computation and Language (NLP) |
| `cs.CV` | Computer Vision |
| `cs.MA` | Multi-Agent Systems |
| `cs.RO` | Robotics |
| `stat.ML` | Statistics / ML |

## Requirements

- `ANTHROPIC_API_KEY` — get one at [console.anthropic.com](https://console.anthropic.com)
- Internet access (arXiv API + Anthropic API)
