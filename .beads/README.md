# Beads

This repository uses Beads for Accord's own plan. After cloning, hydrate the local database if `bd` cannot see the issues:

```bash
bd init --non-interactive --skip-hooks --skip-agents --role maintainer --prefix acc --init-if-missing
bd import .beads/issues.jsonl
```
