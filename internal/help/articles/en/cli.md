# Terminal commands, CLI and MCP

## Use arcmd in a terminal

In Settings → AI Q&A, find the arcmd command-line tool under local agent integration. Choose Register to PATH, reopen the terminal and run arcmd help. If the command is missing, check that the directory shown in Settings is on PATH.

## Look up commands and offline help

Run arcmd help ask to see question options. Use arcmd ask -local-help "recover deleted notes" to search the manual offline. Run arcmd schema for command definitions. Before making changes, check the space, file path and available dry-run options.

## Connect an external agent over MCP

Copy the MCP configuration from local agent integration, add it to your client and reconnect. This service can expose read and write tools. Connect only trusted clients and check their approval settings.
