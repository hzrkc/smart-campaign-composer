# Milestone review

Before approving a milestone, review its diff against the agreed acceptance
criteria. Include new files. Use the four checks below to look for failures
that a passing happy-path test could hide.

## Who does what

- **Owner** sets scope, resolves business decisions and checks the product
  independently. Only the owner approves the commit and the next milestone.
- **Implementer** writes the change and tests, reviews the diff, runs
  `make test` and shares the results, gaps and a short manual check.
- **Independent Reviewer** derives expected behavior from the requirements,
  inspects the diff and tries a counterexample. The owner can do this review.
  The author's self-review cannot replace an independent release audit.
  Before a major release, a separate reviewer starts with fresh context and
  injects faults from outside the application to test failure scenarios
  beyond the assumptions in the author's mocks.

## 1. Boundaries and security

- Can a direct Go call bypass validation or normalization performed in HTTP?
  Enforce the same rules in the domain and at the database boundary.
- Treat briefs and model output as untrusted. Reject unsupported filters.
  Bind SQL values as parameters and keep SQL structure under application control.
- Check the diff, logs and session exports for secrets and personal data.

## 2. Data and type contracts

- Can a nullable column turn a channel eligibility flag into SQL `NULL`?
  Missing contact details must yield `false` for that channel.
- Scan every returned column into its intended Go type in a PostgreSQL test.
  Include missing values. Aggregate counts alone can hide scan failures.
- Keep external network calls, retry delays and rate-limit waits outside
  database transactions.

## 3. Failures and concurrency

- Distinguish unavailable dependencies from a valid empty result.
  Check nil dependencies, deadlines and recovery after an outage.
- Repeat requests and race workers. Does one logical delivery keep the
  same idempotency key and payload across retries?
- Verify effects at the provider. Compare attempts, unique acceptances
  and request times, including a lost response after acceptance.

## 4. Tests and documentation

- Automate recurring negative and boundary cases in `make test`.
  For each limit, check the exact boundary and the first value outside it.
- Turn every bug found during a live spot-check into a permanent regression
  test. Reproduce the failure, apply the fix and rerun the suite.
- Document only verified behavior. Separate mock evidence from live results
  and flag untested paths, skipped checks and known limitations.
