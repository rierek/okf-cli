---
title: "Persistent context layer, not a memory layer"
description: "okf-cli keeps curated, reviewed, versioned knowledge for agents and people. Why that is not agent memory, and how okf-cli differs from W4G1/okf and OKF Agent Memory."
---

## A persistent context layer, not a memory layer

**okf-cli keeps curated knowledge that people review and git versions. It does not keep what an agent happens to remember.**

## The stance

okf-cli is a *persistent context layer*: curated, reviewed, versioned knowledge in Open Knowledge Format, and the curated working state of a project: a state page, a map of content, decisions with their rationale, material. A person or an agent writes it on purpose, a reviewer reads the diff and git keeps the history.

Memory is a different thing: episodic, retained automatically, consolidated by a server. It belongs to specialised memory tools of the hindsight class. okf-cli never stores or recalls memories. A working topic may name the memory bank it uses (`hindsight_bank`); that is a pointer, and okf-cli reads nothing from the bank.

The consequence for features: okf-cli adds verbs that keep curated context correct (check, rename with link repair, migrate, reindex, verify). It adds no write-heavy memory verbs for agents, no memory score and no automatic capture.

## What okf-cli adds to the specification

- **A catalogue on top of conformant bundles.** One root holds many bundles, projects and a central knowledge catalogue; external bundles are mounted read-only. See [OKF conformance](/okf-cli/reference/conformance/) for the bounds.
- **Agent integration.** An MCP server, `okf install` for seven agent tools, a skill and `okf prime` for a fresh session.
- **Ctx bundles.** Ordered reading lists per topic, kept intact when a concept moves.
- **Weighted search.** Local BM25 with an optional semantic arm, narrowed by one `--where` filter.
- **Safe writes.** Every writer previews a diff first and refuses published copies and external bundles.

## Compared by stance

| | okf-cli | W4G1/okf | OKF Agent Memory |
|---|---|---|---|
| Stance | Persistent context layer for a catalogue | Single-bundle producer and validator | Per-repo agent memory |
| Unit | Many bundles, one catalogue | One bundle | One repository |
| Strength | Catalogue scope, agent integration, search, machine output | Spec 0.3 authoring, formatting, migration, a terminal UI | `AGENTS.md` push layer plus a pull layer for coding agents |
| Agent access | MCP server, prime, skill | None yet | Embedded MCP server |
| Memory | Not its job; points at a hindsight-class tool | Not its job | Core of the design: write-heavy create and update |

[W4G1/okf](https://github.com/W4G1/okf) is a Rust toolkit for one bundle. It overlaps with okf-cli on validation and moves, and is ahead on authoring. okf-cli does not compete with it on formatting a single bundle; it adds the catalogue and the agent surface. [OKF Agent Memory](https://github.com/okf-memory/okf-agent-memory) takes the opposite stance: it writes agent memory into a bundle and pushes a short `AGENTS.md` into every session. okf-cli leaves that to memory tools and keeps the knowledge store curated.

## Where to go next

- [Concepts](/okf-cli/overview/concepts/)
- [OKF conformance](/okf-cli/reference/conformance/)
- [Getting started](/okf-cli/overview/first-steps/)
