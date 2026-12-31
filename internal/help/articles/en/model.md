# Set up a model, API key and base URL

## Connect a service

Open Settings → AI Q&A and choose a direct API connection. Pick a provider or enter its API base URL. Use HTTPS for remote endpoints. Paste your own API key and click Save. It is stored in the local configuration directory.

## Select a model and protocol

Fetch the available models or manually enter the exact model ID. Use automatic protocol selection or choose Chat Completions, Responses or Anthropic as documented by the provider. Try a short question. Choose a model with tool calling for questions about notes.

## Use a local model server

Start the local service and load a model first. Use the local address, port, path and model name exposed by its compatible API. A local service that permits unauthenticated access can use a blank API key. For a command-line agent, choose ACP.
