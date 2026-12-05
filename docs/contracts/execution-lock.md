# Catalog and execution locks

Temper compiles one explicitly selected `temper-catalog/v1` preset into a
self-contained `temper-execution-lock/v1`. Installation, rendering and serving
consume that exact lock through the [execution runtime](execution-runtime.md).
User compositions live in [`temper-configuration/v1`](layouts.md).

```sh
temper catalog compile --root ~/.temper \
  --preset qwen3.8-27b-q4xl-mtp --target darwin/arm64 \
  --software stable --out execution.lock.json [--memory-gib N] [--dry-run] [--json]
temper execution inspect --lock execution.lock.json
temper execution configure --lock execution.lock.json \
  --preset qwen3.8-27b-q4xl-mtp --context 32768 --max-output 4096 \
  --out execution.32k.lock.json [--compute cpu|gpu] [--dry-run]
temper execution prepare --lock execution.32k.lock.json \
  --root /explicit/temper-root --installation candidate [--dry-run]
```

Exactly one catalog source is required: `--root ROOT` for the verified catalog
stored in a root, or `--catalog FILE` for a local catalog file, used as is with
no signature check. `--memory-gib N` selects the profile for a Mac with N GiB
of memory (default: the smallest profile).

The output parent must exist. Compilation and configuration publish atomically,
leave identical files untouched, and refuse different content or symlinks.
Changing settings requires a new output path. Dry runs create no files.

## The catalog

The optional top-level `retired_presets` map records retirement by permanent
preset ID. Each record has `retired_on` (YYYY-MM-DD, effective publication date),
a nonempty `reason`, and optional `successor` preset ID. Retired IDs cannot also
be active presets. Successors may follow a retirement chain to an active choice;
missing targets and cycles are rejected by the publisher. Records from
different dates accumulate, and retained records keep their original date. A
removed record remains in historical signed snapshots. Records carry no execution
inputs and are not copied into execution locks. Older readers ignore this
top-level addition and retain their saved exact presets under Other.

Retirement does not authorize a replacement or deletion. A newer client may
be unable to use a successor; that does not invalidate the retirement record.
To reverse a retirement, remove its record and offer the ID again.
Absence from the usable catalog alone never establishes retirement.

`temper-catalog/v1` preserves existing field meanings and accepted records.
Incompatible field or reader changes get `temper-catalog/v2` under a new URL.
Optional output limits extend the accepted v1 records: existing positive
limits keep their meaning. Earlier readers mark uncapped chat presets
unavailable, while retaining their saved presets and limits.

Top level: `schema`, `platform` (`apple-silicon`), `date` (`YYYY-MM-DD`, when
the catalog content last changed; the publisher refuses a date before the
previous catalog's or in the future), `runtime.router`, `artifacts`,
`templates`, `engines`, `presets`, optional `retired_presets`, `latest_temper` and `presentation`. The latest stable
Temper version is catalog advice and is omitted from compiled locks.

- **Artifacts** pin model files: `sources` (each `hub`, `repo`, 40-character
  `revision`; Hugging Face is required, other hubs are download-only
  mirrors), `format`, exact `files` (path, bytes, SHA-256) and `license`.
  `presentation` holds `model_name` and `weights_name`.
  Optional [`context_memory`](memory-estimates.md) describes full-attention
  geometry from that exact artifact. It survives lock compilation but does not
  change executable identity. Missing geometry remains unknown.
- **Templates** pin chat-template files the same way, may name a fixed
  `transform`, and list `compatible_artifacts`. A preset names one, or
  `builtin` for the template inside the model.
- **Engines** declare the typed `adapter`, `interfaces`, `modalities` and a
  software `supply`: the GitHub `source` and the tested `release`, whose
  download URL must be that source's GitHub release URL.
- **Presets** select an artifact, optional draft and projector, a template
  and an engine, and own `request_defaults`, `speculation`,
  `context_limit_tokens`, `compute` with `compute_options`, and `profiles`.
  Each profile is complete (`min_memory_gib`, `context_window_tokens`,
  `engine_config`); a Mac gets the profile with the highest `min_memory_gib`
  it meets, else the smallest. Optional [`memory`](memory-estimates.md) retains
  a reviewed loaded/peak observation with its tested execution and machine.
  It survives locks without changing executable identity; changing runtime
  settings can make the observation inapplicable.

Rapid MLX can select an external MTP head with
`speculation: {method: mtp, source: artifact, draft_artifact: ID, max_draft_tokens: 3}`.
The draft record uses `format: safetensors` and exactly one pinned `.safetensors`
file. The target remains a complete `mlx-safetensors` snapshot. This is a
text-only composition; tokenizer/config files belong to the target.
The draft has its own source revision and file hash, participates in installation,
disk/memory planning and execution identity, and is passed as an exact local
file in Rapid's `--speculative-config` `model` field. No implicit alias or
unmanaged download resolves the head. This does not prove target/head
compatibility, activation, quality or acceleration; those require runtime evidence.
Existing embedded-MTP selections keep their command meaning.

For Rapid 0.15.5 and newer, the selected context window is passed to
`--context-length` as well as router discovery metadata. Optional disk caches
are disabled explicitly on 0.15.7 and newer; in-memory prefix caching still
follows the preset. The render projection derives `engine_version` from the
pinned Python root package. Older runtimes and legacy manifests without that
version retain their previous launch behavior. Rapid requires an explicit
output default independently of the context window.

- **Version policy:** the router and engines may set `minimum_temper` and
  `exclude_versions`; presets may set `exclude_engine_versions`. A range uses
  `<`, `<=`, `>`, `>=` or `=` and a version; a comma joins at most one lower
  and one upper bound. The rules that apply to a preset are the union of its
  router's, engine's and its own. The tested release must be allowed; `latest`
  picks the newest allowed release.
- **Presentation** lives on the record it describes. A preset's holds
  `display_name`, `description`, optional `assessment_url`, `group`, `section`
  and `memory_tier`. The top-level `presentation` holds only the `groups`
  (tabs with their sections and descriptions), `fallback_group` and
  `preset_order`. Ordering never selects a preset for the user.

Record IDs are permanent. A saved preset remembers the catalog preset it came
from, and `temper update` rebuilds it from that ID, so an ID never changes
meaning; a changed record gets a new ID.

### Reader rules

The publisher (`temper-catalog publish`, `catalog describe`) is strict: unknown
keys are refused and presentation must be complete. Clients read tolerantly,
so a newer catalog never breaks an older Temper as a whole:

- Containers (the top level, `runtime`, `presentation`) ignore unknown keys.
- Records are strict. A record this Temper cannot read (an unknown field or
  value, adapter or transform, a model with no Hugging Face source, or a
  `minimum_temper` above this version) is unavailable with a reason, and so is
  every preset that uses it. Other presets stay available.
- Presentation falls back instead of hiding: an invalid value is dropped,
  and an unknown group places the preset in the fallback group.
- A problem every preset shares (schema, platform, date, the router) refuses
  the catalog; the stored catalog stays active.

## Locks and identity

A lock contains `schema`, `preset`, portable `target` and the selected
`records`: only that preset with its selected profile, its
target/draft/projector/template, engine and router. No configuration, catalog
layout or fingerprint is serialized. Validation is structural: schema,
target, valid records, resolved software and exactly the preset's closure. It
never recompiles, so a later Temper reads an earlier lock unchanged; a lock
whose engine or router needs a newer Temper is refused with that reason.
Runtime consumption is offline and needs no source catalog, clock or
machine-specific path.

A lock compiled from one of your [own presets](user-presets.md) may hold a
template whose only source is `{"hub": "local"}`: a file in the root's
`presets.d`. Its `files` record the file's prepared bytes and digest when the
lock was compiled. Preparation reads the file from that root, needs no network
for it, and refuses a file with other content. A catalog cannot have a local
template; the publisher and every client refuse one.

Temper compares two locks by what runs: consumed material, the template
transform, exact software, request defaults and launch settings. One running
Temper computes the comparison on both sides; it is never stored or printed.
Presentation, sources, version policy, license, record IDs and choice policy
do not change it. Model and software material can therefore be reused across
settings changes. Whoever keeps evidence about a lock hashes the lock file it
owns.

## Software resolution

`--software stable` uses the catalog's tested releases offline. `latest`
resolves the newest downloadable official llama.cpp numbered build and stable
GitHub releases for llama-swap and Splash, skipping excluded versions. For
`catalog compile` a failed lookup or integrity check is an error; guided setup
and `temper update` keep that item's tested release instead and print why.

GitHub discovery resolves a tag to a commit, verifies the archive's upstream
SHA-256 and size, and computes a bounded inventory without writing files.
llama.cpp discovery scans at most 100 recent releases; drafts and builds without
the target archive are skipped. Integrity failure after selecting an archive
refuses the operation. Numbered and semantic tags are ordered only within their
own families. Python-based engines carry exact interpreter, wheel and source
dependency closures; they do not resolve from the installed environment.

Installer selections and unit maps are derived internally. Software locks
record execution provenance and compatible `darwin/arm64` targeting; they do
not invent an experiment or use the catalog date as an installation
observation.

## Settings and evidence

Each preset requires `compute` (`cpu` or `gpu`) and a nonempty, unique
`compute_options` list containing that selection. The authored selection is the
default; an execution lock retains the user's choice. Options are curated per
preset for practical use and may be narrower than the adapter's capabilities.
llama.cpp can offer both devices; Splash, RapidMLX and vLLM Metal currently
allow only GPU. The CrispEmbed adapter exposes CPU reranking. Unsupported
choices are rejected. These fields remain in v1 without inferred defaults or
compatibility readers.

For llama.cpp, `engine_config.gpu_layers` retains the positive offload count
used in GPU mode. CPU mode renders zero GPU layers and explicitly disables
device, KV and operation offloading, including the external draft's device.
Switching back restores the authored GPU count. CPU-only presets may set that
count to zero. Compute selection changes what runs; allowed choices and
inactive GPU tuning do not.

`engine_config.controls.cpu_moe_layers` keeps MoE weights from the first N
model layers on CPU (`--n-cpu-moe N`). N is a nonnegative 32-bit layer count,
not an expert count; omission or zero adds no flag. This llama.cpp control is
independent of whole-layer GPU offload and survives compute changes. It changes
execution identity and invalidates memory measurements taken with other placement.
CPU placement does not reduce physical RAM accounting. Without per-layer expert
sizes, the CPU/GPU split and wired-memory fit are unknown; Temper retains the
whole-model physical allowance and gives no wired-limit adjustment advice.

`execution configure --compute cpu|gpu` selects among the retained choices,
alongside the required context and optional output default. Omitting it preserves the
current device. Weights and installed software remain reusable.

The authored `context_window_tokens` counts input plus output. A window must
be positive and remain within
`context_limit_tokens`, or the authored window if no separate ceiling is known.
Setup accepts the authored default. It never infers fit from a larger machine.

`request_defaults.max_output_tokens` is optional. Omission or zero means no
separate output cap: generation may use the context remaining after the rendered
input, including reasoning tokens, and stops normally when the model finishes.
A positive value supplies an overridable request default. It does not reserve
that space in advance or constrain context edits; the engine's context boundary
still applies. Negative values are invalid. A client's explicit request allowance
takes precedence over the default, within the engine's request/context rules.

`execution configure` takes the full desired context/output settings.
Omitting `--max-output`, or passing `--max-output 0`, clears the old output
default in the new lock. Explicit experimental allowances remain ordinary
positive values. Changing a default does not change the conditions or claims
of historical measurements.

`request_defaults.reasoning_budget_tokens` is an optional native thinking-token
default for llama.cpp chat presets. Omission preserves existing behavior, `-1`
means unrestricted thinking, `0` ends thinking immediately, and positive values
bound thinking before the answer. Values must fit the native signed 32-bit
counter. Values below `-1`, other engines and reranking are refused. This is
independent of `reasoning` on/off, model-specific effort
labels and the total output allowance. The selected llama.cpp build must support
`--reasoning-budget` and its chat template must expose thinking delimiters;
the Gemma defaults are verified against b11756. The field requires Temper 0.4.0.

For a declared budget, Temper renders `--reasoning-budget -1` and supplies the
default through llama-swap's `thinking_budget_tokens?` filter. The native alias
is deliberate: llama.cpp prioritizes the caller's `reasoning_budget_tokens`,
then `thinking_budget_tokens`, then the server default. Thus either explicit
request field, including `-1` or `0`, overrides the preset. Temper does not force
a budget over callers or inject a reasoning-budget message. Direct engine
requests bypass the router default. With no declared budget, neither the flag
nor the filter is added. User forks can edit the default; context/compute edits
preserve it.

Upstream contracts: [llama.cpp request parsing](https://github.com/ggml-org/llama.cpp/blob/d80619397c2ba5cf1366c29f7d43699ca3a159b9/tools/server/server-common.cpp)
and [llama-swap default filters](https://github.com/mostlygeek/llama-swap/blob/d1e743fea64324c990e16e951ac2ea1678f02228/internal/server/filters.go).

The adapters implement omission of the output cap as follows:

- llama.cpp uses `--predict -1` and disables context shifting, so reaching the
  context boundary stops generation without discarding history. An explicit
  output default retains the configured context-shift behavior.
- Splash sets its native default to the configured window; its frontend clamps
  omitted request allowances to the space remaining after tokenizing the input.
- vLLM clears only `max_new_tokens` from the model's generation configuration
  and uses its native remaining-context calculation. Explicit defaults are
  passed through the router's defaults filter, preserving request overrides.
- Rapid MLX's current adapter requires an explicit positive default because
  its CLI cannot express remaining-context generation. Omitting the native flag
  would impose the engine's finite default; a window-sized explicit default can
  instead reject valid prompts. No shipped catalog preset uses this adapter.

Reranking presets carry no generation defaults: output allowance is absent or
zero and reasoning/sampling are absent. They need no `--max-output` argument.
CrispEmbed reads its fixed sequence limit from the selected GGUF. Its preset
window must equal the authored model limit; context overrides are refused and
the picker disables that editor.

`execution configure` changes only context, output allowance, optional compute
selection and Splash `max_memory_bytes`. It preserves software, weights, templates, sampling
and speculation. A nonzero memory override is refused
for other engines. Setup's `--context PRESET=TOKENS` and
`--compute PRESET=cpu|gpu` produce customized exact presets and are saved as
the preset's choices.

Preset `description` and optional `assessment_url` are edited with
`catalog describe --preset ID`. `--if-empty` preserves existing authored copy.
An edit changes only that preset's description and an explicitly supplied
assessment URL. JSON/YAML authoring retains unrelated values and absent optional
fields; parsing defaults are not written back. Formatting may change. Dry runs
write nothing, and repeating an unchanged edit leaves the file untouched.

## Engine contracts

llama.cpp accepts complete GGUF material, text reranking, or chat with text
and optional image input. Chat permits at most one external template.
Image input requires `projector_artifact`, a separate exact GGUF Artifact.
It joins the selected lock closure, manifest/lock projection, verified atomic
fetch and memory/download totals. The renderer supplies its installed path to
`--mmproj`; CPU placement also disables projector offloading. Text-only presets
continue to use `--no-mmproj`. Changing projector bytes invalidates the artifact
set and execution while preserving reusable target weights and software.

A template may name a fixed `transform` owned by `internal/patch`.
Its repository, revision and path identify the source; `files` records the
transformed output bytes and digest. Compilation carries the transform into
the pinned manifest source, and fetch transforms before verifying and
publishing the material. `translategemma-text-input-v1` adapts plain text and
language-code kwargs to the publisher's structured input, preserving its
translation prompt. The independently pinned source is shared by all three
TranslateGemma sizes.

Speculation may be disabled, embedded MTP, or an exact GGUF draft for
MTP/DFlash. External DFlash uses 1–15 draft tokens; MTP uses 1–16. Target and draft
material remain independent identities. These controls do not establish that an
arbitrary pairing is correct or faster.

A preset may declare `reasoning_capability` as `switchable`, `always` or `none`.
It describes the selected model/template independently of its request fallback.
The compiler rejects off defaults for `always` and on defaults for `none`.
Omission retains compatibility with older locks; no capability is inferred from
an on/off default for new harness control exports. Capability metadata does not
change the executable identity or rewrite measurements.

`llama-server/v1` exposes explicit cache, reasoning, context shift, fitting,
thread, load-mode and sampling controls. Sampling overrides are individually
optional; unset values emit no flags. Explicit zero temperature/top-k remains
explicit. `reasoning_effort`, `context_checkpoints` and `prompt_cache_ram_mib`
are optional too: absence uses the pinned engine default, while a supplied
zero checkpoint/cache value disables that feature. Memory estimates mark an
omitted prompt-cache reserve as unknown rather than counting it as zero. `checkpoint_min_step` maps to
`--checkpoint-min-step`: omitted uses the engine default, zero removes the
minimum, and negative values refuse. The sampling `seed` is optional: set, it
maps to `--seed` for repeatable runs; omitted, the engine picks a random seed,
so asking again gives a new answer. KV `q4`, `q8`, and `f16` map to `q4_0`,
`q8_0`, and `f16` for both K and V. The optional output default supplies
`--predict` independently of that controls block; explicit API request values
can override server defaults.

`crispembed/v1` serves a complete GGUF text reranker with explicit positive
`threads`, CPU placement and offline model loading. It installs the pinned
upstream release archive through the existing release adapter, launches
`crispembed-server` on loopback, checks `/health/ready`, and exposes `/rerank`
and `/v1/rerank`. It has no generation, KV, speculation or chat-template
controls. The selected converter must preserve the model's full scoring head;
being a GGUF file alone does not establish compatibility.

Splash's distinct typed configuration owns KV precision, memory cap, reasoning
and optional request timeout. In `splash/v2`, absence means no server deadline;
a supplied timeout must be positive. The legacy v1 adapter still requires an
explicit timeout. Effort may be omitted for the model's default with reasoning
on; off maps to effort `none` when omitted. Conflicting explicit values refuse. Unsupported sampling penalties can be absent
or neutral, but non-neutral values refuse. It selects a target GGUF and an exact DFlash2 sidecar
(`config.json` plus `model.safetensors`). The release-owned architecture mapping
checks their compatibility. Preparation includes the sidecar automatically.
`splash/v1` preserves the Splash 1.1 frontend and native argument contract for
saved executions. `splash/v2` uses a single prepared model directory and package
frontend, with native metadata-only target/draft validation. The software release
version selects its preparation and launch contract: 1.3.2 retains the assembled
tokenizer override; 1.7 and later 1.x use the public local preparation API and
explicit `--chat-template-file`. The intervening 1.4–1.6 interfaces and other major
versions are refused. Empty manifest engine versions retain legacy behavior.
Its SSD prefix cache is disabled and FP32 live recurrent state is explicit.
Activation arithmetic, cached recurrent-state precision and speculative
verification use the selected release's defaults, so a release change needs new
quality, latency and memory evidence. Omitted output limits use remaining
context; an explicit limit becomes a router request default that clients can
override.

With local preparation, one target artifact can contain a complete numbered
GGUF split. List the sibling files in order, from
`MODEL-00001-of-0000N.gguf` through part N, with the same repository
directory, basename prefix and total. Each part has its own byte count and
SHA-256. Temper passes the first part to Splash and verifies that the prepared
target links every part under its original name. The DFlash2 draft keeps its
own artifact and revision. Other adapters currently require a single file
for a GGUF target.

The frozen test catalogs in `internal/testfixture/testdata/` exercise these
contracts. Results and the cited studies own capability claims.

## First public schema

Temper 0.1.0 starts the catalog, execution lock, manifest and engine adapters at
v1. Pre-release v2/v3 documents, Selection files and software-supply catalogs
are rejected. There are no schema aliases, importers or compatibility exports.
Use a fresh root and recompile current presets. Frozen historical experiments
retain their original inputs and pinned host; their evidence is unchanged.
