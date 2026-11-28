# ADR-001: Go for the application

- Status: accepted
- Date: 2026-11-26

## Context
The brief asks for a small backend service in any language that exposes `/health` and `/nodes`. `/nodes` has to talk to the Kubernetes API. The two realistic options were Python and Go.

## Decision
I chose Go over Python for three reasons. First, extensibility: this is a small demo app, but if it were to grow, Go's ecosystem fits Kubernetes much better. client-go, the library kubectl is built on, makes the integration smoother. Second, deployment speed: Go compiles everything into one binary and doesn't need an interpreter, so the image is many times smaller and pulls faster. Third, security: nothing is installed in the image besides the binary, so there are fewer vulnerabilities and less to attack. A Python image can drop the OS tools too (distroless), but it still carries the interpreter.

## Consequences
- The job description lists Python, not Go, and Go is new to me.
- CI needs a compile step (build time is about the same as Python).

## Fixes to remember
- Say "extensibility" (the app can grow), not "scalability" (handling more load).
- Say "smaller attack surface", not "Go is more secure overall".
- Go still uses packages (client-go); they're compiled into the binary at build time.
