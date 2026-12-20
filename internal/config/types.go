// Package config handles loading and validating agent configuration.
package config

// Config is the root configuration struct.
type Config struct {
	Paths Paths `yaml:"-"`

	Providers    []ProviderConfig   `yaml:"providers"`
	Models       []ModelEntry       `yaml:"models"`
	Toolsets     []Toolset          `yaml:"toolsets"`
	Agent        Agent              `yaml:"agent"`
	Supervisor   Supervisor         `yaml:"supervisor"`
	Autocomplete AutocompleteConfig `yaml:"autocomplete"`
	Prompts      Prompts            `yaml:"prompts"`
	Instructions Instructions       `yaml:"instructions"`
	Skills       Skills             `yaml:"skills"`
	Rules        Rules              `yaml:"rules"`
	MCP          MCP                `yaml:"mcp"`
	Tools        Tools              `yaml:"tools"`
	Subagents    Subagents          `yaml:"subagents"`
	Hooks        Hooks              `yaml:"hooks"`
	Swarm        SwarmConfig        `yaml:"swarm"`
	Logger       Logger             `yaml:"logger"`
	Sessions     Sessions           `yaml:"sessions"`
	Memory       MemoryConfig       `yaml:"memory"`
	Compaction   CompactionConfig   `yaml:"compaction"`
	Title        TitleConfig        `yaml:"title"`
	Decisions    DecisionsConfig    `yaml:"decisions"`
	HTTPServer   HTTPServerConfig   `yaml:"httpserver"`
	Scheduler    SchedulerConfig    `yaml:"scheduler"`
	Gateways     GatewayConfig      `yaml:"gateways"`
	Metrics      MetricsConfig      `yaml:"metrics"`
	UI           UIConfig           `yaml:"ui"`
	Browser      BrowserConfig      `yaml:"browser"`
	VCS          VCSConfig          `yaml:"vcs"`
	Debug        Debug              `yaml:"debug"`
}
