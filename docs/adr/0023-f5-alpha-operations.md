# ADR-0023 Alpha operator boundary

Status: accepted for v0.1.0-rc.1.

The executable acquires both listeners after startup validation. Process
drain reuses the bounded runtime shutdown contract. Management exposes
authenticated readiness and pull metrics. The collector uses fixed enum
labels, a small fixed histogram set and one nonblocking bounded log queue.
Alpha serve reads the configured version-1 pepper. Key rotation is a
configuration change and restart. Provider-credential checks open no sockets
during startup. Runtime dispatch resolves the same declared references.
Scope stays within the gc-chat-1 profile.
