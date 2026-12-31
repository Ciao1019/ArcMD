# Connect a local agent and troubleshoot ACP

## Select a local agent

In Settings → AI Q&A choose Local Agent (ACP) and a trusted preset. Follow its installation and login hints and scan again. If the preset uses npx, first launch may download a package.

## CLI missing or startup fails

Check that the program runs and is signed in from your terminal. Verify the command and arguments in advanced settings. A desktop app may see a different PATH. Try the absolute path to the ACP-compatible executable. Keep tokens and environment variables out of chat.

## Permissions and temporary help sessions

Help-only questions start a fresh session in an empty working directory. ArcMD provides only manual search and reading tools. The agent can still access files, run commands or connect to services under its own permissions. Use only trusted programs. Press F1 for offline reading.
