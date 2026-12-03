# Attributions

Content in the Creation Center (studio prompt builder, template library,
camera vocabulary, character profiles, prompt lint) is adapted from the
following open-source repositories.
Each is used under its own licence; nothing is copied verbatim from a
repository without a licence.

## Sources

- **masonmosen/muse-video-prompt-skill** — MIT, © 2026 Mason Mosen.
  Six-part prompt template, Muse capability notes, 11 case cards
  (2026-10-05, tested on Muse Video). The prompt builder's field structure
  and the five Muse-tested video templates come from here.
  https://github.com/masonmosen/muse-video-prompt-skill
- **Emily2040/seedance-2.0** — MIT.
  Video-director methodology (shot tables, multi-shot grammar, camera
  contracts, recipe skeletons, front-page short-drama clips). All Seedance
  material was adapted to Muse: 15-second examples compressed to 10 seconds
  by cutting shots (never by speeding up action), Seedance model IDs and
  `@Image`/`@Video` syntax removed. The six Seedance-adapted video templates
  are marked as unverified in the product until tested on Muse. The prompt
  lint's moderation and trap word lists are adapted from its
  data/moderation-cues.json and data/direction-traps.json (English and
  Chinese cues only); severities were re-mapped for Muse — the file's
  "high" classes are warnings here, and only the Muse-incident high-risk
  terms block generation.
  https://github.com/Emily2040/seedance-2.0
- **vargHQ/awesome-ai-video-agents** — MIT (its own cards and
  classification only).
  Only the use-case classification was used (UGC ad, product video,
  real-estate video, and similar categories). No third-party skill content
  from its index was copied; each indexed skill carries its own licence.
  https://github.com/vargHQ/awesome-ai-video-agents
- **Nagacash/character-continuity-skill** — documentation CC BY 4.0
  (attribution: "Character continuity method by Naga Codex (Maurice
  Holda)"), scripts MIT.
  Identity-block format, drift classification, continuity-sheet method,
  and axis/eyeline rules, adapted into the prompt builder's character and
  camera guidance.
  https://github.com/Nagacash/character-continuity-skill
- **nigo-studio/ai-film-skills** — MIT, © 2026 NIGO Studio.
  Character three-view recipe and the R1–R14 craft rules (model-agnostic
  ones only). Its video-prompt-director skill was written for Seedance 2.5;
  Seedance-specific syntax was not used.
  https://github.com/nigo-studio/ai-film-skills
- **hechucaixuanzhi/character-anchor-skill** — MIT.
  Character-archive data model (anchor card, twelve-file library, feedback
  loop, review rubric) and the compile layering used as the prompt
  assembly order. Its face-lock numbers are text estimates, not measured
  values, and were not used.
  https://github.com/hechucaixuanzhi/character-anchor-skill

## Not used

- **dichenxiang/muse-video-prompt** — no licence file; its content was
  not used in any form.

## Notes

- Prompt text is adapted, not copied: templates are rewritten into the
  Creation Center's structured fields and assembled by the prompt builder.
- Muse video has a 10-second limit; every template in this product is
  10 seconds or shorter.
- Muse does not lock a person's likeness. The product does not promise
  face consistency; templates marked "Muse-tested" were verified on Muse,
  templates marked "Seedance-adapted" were not.
