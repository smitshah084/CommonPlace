# CommonPlace

CommonPlace is a **decentralized, Git-backed data substrate** designed for peer-to-peer synchronization of text-first data across multiple devices.

It treats Git as a distributed database, uses direct Git-over-SSH replication between equal peers, and relies on a mesh VPN for discovery — eliminating the need for any central server or hosted infrastructure.

CommonPlace is offline-first, explicitly consistent, and exposes all functionality through a local API for building higher-level systems on top.


## Why CommonPlace?

Most personal knowledge tools rely on:
- Centralized servers
- Cloud lock-in
- Hidden sync logic
- Opaque conflict resolution

CommonPlace takes a different approach:

- **No central authority**
- **Every device is an equal peer**
- **All history is explicit and auditable**
- **All functionality is exposed via a local API**

If Git works offline, CommonPlace works offline.

---

## Core Principles

- **Decentralized by design** — no primary node, no server
- **Offline-first** — sync later, never block local work
- **Correctness over convenience** — conflicts are explicit
- **Text-first** — optimized for notes, code, and metadata
- **Extensible** — API-first architecture

---

## Architecture Overview

### 1. Storage Engine
- Git is used as the core storage and versioning engine
- Git is treated as a distributed database, not just a VCS

### 2. Repository Structure (Optimized)

Data is split into multiple independent repositories:
repos/
notes.git
code.git
images.git # text-based metadata only


This improves sync performance, reduces conflicts, and keeps domains cleanly separated.

---

### 3. Network & Discovery

- Devices communicate directly using **Git over SSH**
- Peer discovery and reachability are handled via a **mesh VPN (Tailscale)**
- No public IPs, no port forwarding, no hosted remotes

---

### 4. Sync Model

- Full mesh peer-to-peer synchronization
- Eventual consistency
- Explicit conflict detection via Git
- No real-time locking or hidden merges

**Sync triggering policy:**
- File system changes → local commit
- Sync → explicit or scheduled (not continuous)

---

### 5. Authority Model

- All peers are equal
- No primary node
- No device has special merge or write authority

---

### 6. Commit Provenance

- One Git identity per device
- Clear attribution of where changes originated
- Improves auditability and conflict resolution

---

## API-First Design

Each device exposes a **local HTTP API** (e.g. `http://localhost:7123`).

Applications never interact with Git directly.

Example capabilities:
- Trigger sync
- Inspect repository state
- Browse files and history
- Build UIs, automation, or AI tooling on top

⚠️ **API Stability**
- The API is internal and unstable by design
- Breaking changes are allowed in early versions

---

## Android Support

Android is treated as a **full peer**, not a thin client.

Using Termux, each Android device runs:
- Git
- OpenSSH
- CommonPlace sync daemon
- Local API server

No root access required.

---

## Explicit Non-Goals

CommonPlace intentionally does **not** provide:
- Real-time collaborative editing
- Google Docs–style live sync
- Silent conflict resolution
- Large binary storage
- Centralized availability guarantees

These trade-offs are deliberate.

---

## Who Is This For?

CommonPlace is for people who:
- Prefer understanding their systems over convenience
- Want full ownership of their data
- Are comfortable with Git concepts
- Care about long-term correctness and auditability

---

## Project Status

- Architecture: **fully defined**
- Ideation: **complete**
- Implementation: **in progress**

This repository defines the foundation. Higher-level features (search, AI, visualization) are layered on top — not baked in.

---

## License

TBD (recommended: MIT or Apache-2.0)

---

## One-Line Summary

> CommonPlace is a decentralized, Git-backed personal knowledge system where every device is an equal peer and no server is required.
