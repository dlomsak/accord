# Contributing

## Development

You need Go 1.24+, Beads (`bd`) 1.4.0+, and Lean 4 with Lake.

```bash
make build
make test
make check
make demo
```

Tests and the demo use the real `bd` and Lean toolchains in temporary directories. This repository also keeps its own Beads plan under `plan/` and `.beads/`. After cloning, hydrate the local Beads database if `bd` cannot see the issues:

```bash
bd init --non-interactive --skip-hooks --skip-agents --role maintainer --prefix acc --init-if-missing
bd import .beads/issues.jsonl
make check
```

This repository's `.github/workflows/accord.yml` includes that hydrate step. Re-running `accord init --ci` would rewrite the file from the consumer template.

## Pull requests

- Keep changes focused and include tests for behavior changes.
- Run `gofmt`, `go vet ./...`, and `make test` before opening a pull request.
- When a new requirement conflicts with an accepted plan invariant, infer supersede only if the new requirement explicitly acknowledges the existing behavior. Otherwise stop and report the conflict. Do not weaken an accepted invariant to make an unacknowledged requirement pass.

## License

By contributing, you agree that your contributions are licensed under the MIT License.
