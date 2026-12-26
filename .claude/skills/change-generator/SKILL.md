---
name: change-generator
description: Use after changing polymorph's compiler or emitters, when generated code may differ, to regenerate golden files and examples and run every check.
---

1. Run `.claude/skills/change-generator/regen.sh` from any directory in the repository.
   A language whose tools are missing is skipped there and left to CI.
2. Review `git diff`: every changed generated line MUST follow from the change.
3. A new operation or type MUST have a case in `testdata/functions/`.
4. Commit the generated files with the change.
