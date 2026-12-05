# Provider compatibility

| Profile | Endpoint | Local verification | Live verification |
|---|---|---|---|
| Mock | /mock/chat | Counted JSON and SSE executable fixture | Not applicable |
| Ollama text | /api/chat | Counted JSON and NDJSON executable fixture | NOT_RUN |
| OpenAI gc-chat-1 text | /v1/chat/completions | Counted TLS executable fixture with namespace-local certificate | NOT_RUN |

Status is scoped to gc-chat-1, non-streaming and text streaming. Unsupported
OpenAI fields and Responses are outside this profile. Model identifiers,
credential handling and egress binding remain operator configuration.

Use a separately authorized opt-in invocation for live verification. For
Ollama, select an already installed model and exact loopback port. For OpenAI,
provide the deployment's secret through the declared environment variable and
choose the supported token cap field. Only run the paid command after approving
spend. The script discards model output.

```sh
python3 scripts/live_alpha.py --provider ollama --model INSTALLED_MODEL
# GC_PROVIDER_TOKEN must already be set through the operator secret mechanism.
python3 scripts/live_alpha.py --provider openai --model APPROVED_MODEL --allow-paid
```
