# Troubleshoot model and assistant errors

## Missing model, API key or model list

Open Settings → AI Q&A and check the backend. For API mode, verify the service URL, model name and saved key. If the service cannot list models, enter the exact model ID manually. Never paste a key into chat or a bug report.

## HTTP 401, 403, 404 or 429

For 401 check the key. For 403 check model access. For 404 verify the API base URL, model ID and protocol. Avoid duplicating the request endpoint. For 429 check quota or rate limits and wait for the service to allow retries.

## Timeouts, connection failures or missing tool calls

Check the service is running, verify your network and proxy, then retry with a short question. Choose a model with tool support and the correct API protocol. ArcMD Help is available offline while you troubleshoot.
