# AI services (apis/)

Athanor drives Claude Code. With a Claude subscription or a Claude API key, nothing here is used. To run Claude Code on another AI, Settings › AI › AI connections › *Other AI service* takes one of these files and your key. The key stays in Athanor's protected field, never in these files.

Each file describes one service:

- its address;
- its format:
  - `anthropic`: the service speaks Claude's Messages format, and Claude Code talks to it directly;
  - `openai`: the service speaks OpenAI's Chat Completions, and Athanor translates on your computer with [CLASP](https://github.com/jedarden/CLASP)'s translator;
- the model it gives for each of Claude's levels (`opus`, `sonnet`, `haiku`);
- its prices, for the spend shown in Overview;
- the words of its errors: a refused key or no credit turns the connection red, the project's next connection takes over, and the key is tried again at the next cycle;
- the Claude Code settings it recommends.

[`_example.json`](_example.json) explains every field.

| File | Service | Format |
|---|---|---|
| `deepseek.json` | DeepSeek | anthropic |
| `kimi.json` | Kimi (Moonshot) | anthropic |
| `glm.json` | GLM (Z.ai) | anthropic |
| `minimax.json` | MiniMax | anthropic |
| `qwen.json` | Qwen (Alibaba Model Studio) | anthropic |
| `opencode.json`, `opencode-go.json` | OpenCode, OpenCode Go | anthropic |
| `openrouter-claude.json` | OpenRouter, Claude's models | anthropic |
| `openrouter.json` | OpenRouter, every other model | openai |
| `openai.json` | OpenAI (GPT) | openai |
| `gemini.json` | Google Gemini | openai |
| `groq.json` | Groq | openai |
| `xai.json` | xAI (Grok) | openai |
| `ollama.json`, `lmstudio.json` | Ollama, LM Studio, on your computer | anthropic |

**Your own changes** go in `local/apis/` of Athanor's folder, never here:

- a file there with the same name replaces this one (another model, another region's address);
- a new name adds a service;
- *Custom service…* in Settings writes one there for you, from an address and its models;
- an update rewrites `apis/` but never touches `local/apis/`.

**A service changed?** Model names, prices and addresses move fast. An issue or a pull request that fixes a file here helps everyone; please link the service's page that says so.

**Limits.**
- Claude Code stays the engine: its tools, MCP servers, skills and sub-agents work the same. Their quality depends on the model.
- A service without its own web search gets a web search MCP (Exa) in place of Claude Code's WebSearch.
- The quota windows and the smart quota are Claude's subscriptions'. An AI service has its key's budget and spend instead.
