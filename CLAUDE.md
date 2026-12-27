# hematoma

Finds memory leaks in Android heap dumps, with the same answers as Shark (https://github.com/square/leakcanary).

- Before writing Blood, read `skills/blood/SKILL.md` in https://github.com/anomalyco/blood under the tag pinned in
  `workspace.blood`, and the topics in `blood guide list`.

  Why: Blood is pre-alpha and may change with every release.

- When hematoma and Shark disagree, Shark is right until proven otherwise. A difference on purpose is listed in the
  README with its reason.

  Why: people can only switch if they can trust the answers.

- A heap dump is untrusted input. A damaged one gets a clear error, never a crash.

  Why: dumps are often cut short, and they come from other people.

- Commits are atomic and build on their own. Everything in the repository is in short, plain English.

  Why: any commit can be reviewed or reverted alone, and anyone can read it.

- The tools under `cmd/` are Go. They use only the standard library, and pass `gofmt`, `go vet ./...` and
  `go test ./...`.

  Why: they decide whether hematoma may be trusted, and how fast it is said to be.

- The files in `compare/` that run Shark are Java because Shark is Java bytecode, and the heap dump generator is Java
  because only a JVM can dump itself.
