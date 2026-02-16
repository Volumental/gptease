# CLAUDE.md

GPTease is a small Go library wrapping [go-openai](https://github.com/sashabaranov/go-openai) for ergonomic OpenAI API usage. It favors simplicity over feature parity.

## Key design decisions

- **Zero-config client**: `DefaultClient()` reads `OPENAI_API_KEY` from the environment via `sync.Once`. `SetDefaultClient()` overrides it but must be called before any use.
- **Dialogue is a public slice**: `Chat.Dialogue` can be manipulated directly. Helper methods (`UserSaid`, `AssistantSaid`, `ExampleExchange`, `Instruction`) are convenience — not gatekeepers.
- **Tool loop is internal**: `Talk()` handles tool-call rounds automatically in a loop, appending results to the dialogue until the model produces a final text response.
- **`MakeTool` relies on reflection**: It inspects the function signature `func(argStruct) (retType, error)` and the arg struct's field tags to generate JSON Schema. Supported tags: `json` (name + omitempty for optional), `desc`, `enum`. Unsupported field types panic at tool creation time.
- **`readSpec` is shared**: Both `MakeTool` (tool parameters) and `TalkWithFormat` (structured output schema) use the same `readSpec` function to turn Go types into JSON Schema.
