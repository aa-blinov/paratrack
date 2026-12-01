# Documentation

The documents in this folder, and where to start.

Most of them are in Russian, because they are written for the team that
works on the product. The documents of the house standard are in English.

| Document | What it covers |
| --- | --- |
| [architecture.md](architecture.md) | How the service is put together: the runtime shape, the modules, the dependency rules and the boundaries. |
| [PRODUCT.md](PRODUCT.md) | The product truth for the service: the capabilities, the constraints and the principles. |
| [SCREENS.md](SCREENS.md) | The index of the screen documents, with the depth of the key action on each screen. |
| [screens/](screens/) | One document per screen: what it is for, who comes to it, and what gets in the way. |
| [JOURNEY.md](JOURNEY.md) | The map of the web interface: where a person lands, and what happens in a section that is switched off. |
| [MOVING.md](MOVING.md) | How to export a workspace and open it somewhere else. |
| [DOCUMENT_EXCHANGE.md](DOCUMENT_EXCHANGE.md) | The deterministic 1C/EDO exchange package, its offline verifier and the external import/signing gates. |
| [MCP.md](MCP.md) | The agent endpoint: protocol, tools, role limits and the human confirmation queue. |
| [OPERATIONS.md](OPERATIONS.md) | Backups, monitoring and the live-provider checks that remain operational work. |
| [PAYMENT.md](PAYMENT.md) | How the hosted service is invoiced and paid today, including the exchange-package boundary. |
| [QA.md](QA.md) | The CI gates, the browser checks and the manual passes. |
| [backlog/](backlog/README.md) | The backlog, the priorities, and what each area is waiting for. |
| [research/studio-interviews.md](research/studio-interviews.md) | The interview notes the product decisions are waiting on. |
| [research/interviews-2026-11/](research/interviews-2026-11/README.md) | A synthetic run of the interview guide across the three audiences: eight notes and a summary. Not field data. |
| [research/studio-interviews-2.md](research/studio-interviews-2.md) | The guide for the second, live series: closing the month, documents, load and margin. |
| [research/interviews-2026-11-audiences/](research/interviews-2026-11-audiences/README.md) | A second synthetic run, over the audiences the first one left out: ten notes and a summary. Not field data. |
| [research/interviews-2026-11-agent-run/](research/interviews-2026-11-agent-run/README.md) | Ten synthetic interviews run by child agents in the interviewee's role: transcripts, notes and a summary. Not field data. |
| [research/interviews-2026-11-audiences-run/](research/interviews-2026-11-audiences-run/README.md) | Eight synthetic interviews on the corrected guide: eight notes and a summary. Not field data. |
| [research/interviews-2026-11-audiences-run2/](research/interviews-2026-11-audiences-run2/README.md) | The same eight roles in other studios, after the client's billing period shipped: eight notes and a summary. Not field data. |
| [research/interviews-2026-11-audiences-run3/](research/interviews-2026-11-audiences-run3/README.md) | The other side of the document: those who receive, post and check an invoice, after the contract and the two-day period shipped. Eight notes and a summary. Not field data. |
| [research/interviews-2026-11-pricing/](research/interviews-2026-11-pricing/README.md) | The only series about money: eight buyers say what they pay now, what they would sign, and the price at which they leave. Eight notes and a summary. Not field data. |
| [research/interviews-2026-12-verifiable/](research/interviews-2026-12-verifiable/README.md) | Eight synthetic roles, 127 evidenced claims, a deterministic validator and an independent audit. Not field data. |
| [research/pricing-levers.md](research/pricing-levers.md) | What would let the price go up: the gates, the paid extras the interviews named, and the things that would not move the cheque. |
| [integration-favicon-sources.md](integration-favicon-sources.md) | Where the bundled favicons of the marketplace come from. |
| [screenshots/README.md](screenshots/README.md) | The screenshots of the application, and where each one came from. |
| [index.html](../site/index.html) | The landing page. |
| [../README.md](../README.md) | The front door: what it does and how to run it. |
| [../AGENTS.md](../AGENTS.md) | The commands, the layout of the repository and the traps. |
| [../PRODUCT.md](../PRODUCT.md) | The product truth of the repository: the users, the constraints, the principles. |
| [../DESIGN.md](../DESIGN.md) | The visual system: the palette, the type, the components. |

## Reading order

New here: [../README.md](../README.md), then
[architecture.md](architecture.md) for the shape of the service.

Working on a screen: the document for that screen in [screens/](screens/),
then [SCREENS.md](SCREENS.md) for the index and the depth of the key
action.

Changing the code: [architecture.md](architecture.md), then
[../AGENTS.md](../AGENTS.md) for the traps.

Before a release: [QA.md](QA.md). Before promising 1C/EDO compatibility:
[DOCUMENT_EXCHANGE.md](DOCUMENT_EXCHANGE.md), because the real import and operator
signing gates are external.
