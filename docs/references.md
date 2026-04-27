# References

This document captures a small set of readings that materially shape `go-auth`.

The goal is not to preserve a reading log. The goal is to keep the strongest
inputs behind the repo's operating principles.

## Operating Doctrine

These references point in one direction:

- the repository should be the source of truth for product intent, design
  history, workflow, and contributor commands
- specs describe behavior and evolve with the product
- design docs capture technical reasoning for a specific problem and preserve
  enough theory for future maintainers
- process should create execution, not replace it
- operational concerns are engineering concerns, not afterthoughts
- auth systems require conservative defaults, explicit secret handling, and
  tested failure modes before feature depth

## Execution Over Theater

- [Ship Software That Does Nothing](https://kerrick.blog/articles/2025/ship-software-that-does-nothing/)
  Walking skeleton first. Deployment, health checks, and a path to production
  beat feature depth without an execution surface.
- [Things That Aren't Doing the Thing](https://strangestloop.io/essays/things-that-arent-doing-the-thing)
  Planning and tooling should support the work, not replace it.
- [The plan-execute pattern](https://mmapped.blog/posts/29-plan-execute)
  Separate planning from execution and keep the execution step explicit.

## Functional Specs and Technical Design

- [Effective Design Docs](https://mmapped.blog/posts/31-effective-design-docs)
  Drove the split between `docs/spec/` and `docs/designs/`.
- [A3 - Avoid Memos with Agenda](https://entropicthoughts.com/a3-avoid-memos-with-an-agenda)
  Problem-first writing is better than disguised solution advocacy.
- [Programming as Theory Building](https://pages.cs.wisc.edu/~remzi/Naur.pdf)
  Systems need preserved intent, not just source code.

## Auth and Security Biases

- [OWASP Authentication Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html)
  Authentication behavior should be explicit about secrets, failure modes, and
  account lifecycle before users are added.
- [OWASP Secrets Management Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Secrets_Management_Cheat_Sheet.html)
  Secret values should live outside source control and application output.
- [RFC 7662 OAuth 2.0 Token Introspection](https://www.rfc-editor.org/rfc/rfc7662)
  Useful shape for introspection responses, even though first-milestone tokens
  are not OAuth tokens.

## Stability, Compatibility, and Dependencies

- [Stability as a Deliverable](https://blog.rust-lang.org/2014/10/30/Stability/)
  Compatibility is a product promise.
- [One Version](https://abseil.io/resources/swe-book/html/ch16.html#one_version)
  Bias toward one-version simplicity.
- [Our Software Dependency Problem](https://research.swtch.com/deps)
  Dependency adoption has real maintenance and verification cost.
- [Hyrum's Law](https://www.hyrumslaw.com/)
  Observable behavior becomes part of the contract whether documented or not.

## Go

- [Effective Go](https://go.dev/doc/effective_go)
  Baseline Go style and idioms.
- [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
  Practical review guidance for Go code.
- [Go Commit Messages](https://go.dev/wiki/CommitMessage)
  Provides the `area: lowercase summary` convention used for commits.
- [Go Proverbs](https://go-proverbs.github.io/)
  Useful pressure toward clear, direct code.
