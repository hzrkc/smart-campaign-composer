# AI development record

The project used OpenAI Codex for requirements analysis, architecture, implementation, tests, troubleshooting, review and documentation. This export covers the initial brief through the owner's approval of the provider outage changes. It includes the original scheduling and hardening discussions and the owner's independent audit findings.

| File | Contents |
| --- | --- |
| [conversation.jsonl](conversation.jsonl) | Chronological export of the user and assistant messages from the project thread. Each line contains one message, its UTC timestamp, role, original text parts and, for the assistant, the message phase. |
| [opening-brief.md](opening-brief.md) | The user's original opening prompt from the linked Page. Its Markdown blocks appear in source order. |
| [approval.png](approval.png) | The original image attached to the owner's approval check. The campaign uses synthetic recipients. |
| [tool-events.jsonl](tool-events.jsonl) | Additional event metadata for command executions, file changes and connected tool calls, including failures and exit codes when available. |

The transcript keeps the original language and wording, including interim proposals, mistakes and corrections. Personal home paths and private reference IDs are masked or replaced with local attachment names. This is a message export from the Codex project session. The full runtime log contains unrelated personal information in browser captures and machine-specific data in command output, so it is excluded. Tool metadata supplements the conversation. It does not reproduce command output or file patches. The repository history contains the implementation changes. The private case documents are excluded.

Codex used the Pages integration to read the opening prompt, local shell and file tools for development, web search for technical references and browser automation to check the local UI. Docker ran the application, Go and Vue tests, and Playwright. The Claude API adapter is part of the product. Offline tests used Mock, test fixtures and local HTTP responses. They provide no live Claude evidence.

The provider outage task was supplied as pasted text. Its full text appears inline in the conversation. The [verification record](../README.md#verification-record) describes the local Compose outage tests. The separate four-worker measurement with 5% HTTP 503 responses came from the owner's independent audit and is documented under [Global channel pacing](../DECISIONS.md#global-channel-pacing).

The available project record is a single Codex thread. No separate Claude Code session or Claude.ai link was supplied for this export. Prompt preparation outside the recorded thread cannot be verified from it. The export now extends through the CI results for `ac3ed16` and the pre-commit review of the Claude prompt change for Turkish city spellings, including the owner's reported Sonnet observations and Codex's offline checks. A later review or change requires a refreshed export before publication.
