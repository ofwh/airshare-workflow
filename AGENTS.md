# AGENTS.md

- Do not plan or implement test cases unless explicitly requested.
- Keep responses concise and accurate. Use English throughout the project.
- Keep the Go entry point in `src/main.go` and the storage, clipboard and transfer packages in `src/internal/`.
- Edit Alfred settings and connections in `workflow/info.plist`. Route commands through `workflow/run.sh`.
- Run `./build/build.sh` followed by `./build/package.py` to build release artifacts. Keep generated artifacts and credentials out of version control.
