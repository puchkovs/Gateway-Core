// Package config provides bounded offline structural configuration validation.
package config

type Config struct {
	Tenants       []Tenant     `json:"tenants"`
	Principals    []Principal  `json:"principals"`
	SchemaVersion int          `json:"schema_version"`
	API           Listener     `json:"api"`
	Management    Listener     `json:"management"`
	Request       Request      `json:"request"`
	Attempt       Attempt      `json:"attempt"`
	Transport     Transport    `json:"transport"`
	Stream        Stream       `json:"stream"`
	Response      Response     `json:"response"`
	Admission     Admission    `json:"admission"`
	Limits        Limits       `json:"limits"`
	Catalog       Catalog      `json:"catalog"`
	Policy        Policy       `json:"policy"`
	Store         Store        `json:"store"`
	Shutdown      Shutdown     `json:"shutdown"`
	Cache         Cache        `json:"cache"`
	Retries       Retries      `json:"retries"`
	Logging       Logging      `json:"logging"`
	Secrets       Secrets      `json:"secrets"`
	Keys          []Key        `json:"keys"`
	Providers     []Provider   `json:"providers"`
	Deployments   []Deployment `json:"deployments"`
	Aliases       []Alias      `json:"aliases"`
}
type Listener struct {
	Listen string `json:"listen"`
}
type Logging struct {
	Level string `json:"level"`
}
type SecretRef struct {
	Env  string `json:"env"`
	File string `json:"file"`
}
type Secrets struct {
	ClientKeyPepper *SecretRef `json:"client_key_pepper"`
}
type Key struct {
	Principal        string   `json:"principal"`
	Operations       []string `json:"operations"`
	AllowDeployments []string `json:"allow_deployments"`
	ID               string   `json:"id"`
	Tenant           string   `json:"tenant"`
	Hash             string   `json:"hash"`
	PepperVersion    int      `json:"pepper_version"`
	AllowAliases     []string `json:"allow_aliases"`
}
type NetworkPolicy struct {
	AllowExact []string `json:"allow_exact"`
}
type Provider struct {
	ID            string        `json:"id"`
	Adapter       string        `json:"adapter"`
	BaseURL       string        `json:"base_url"`
	NetworkPolicy NetworkPolicy `json:"network_policy"`
	Credential    *SecretRef    `json:"credential"`
}
type Deployment struct {
	OpenAIOutputCapField string   `json:"openai_output_cap_field,omitempty"`
	ID                   string   `json:"id"`
	Provider             string   `json:"provider"`
	Model                string   `json:"model"`
	Capabilities         []string `json:"capabilities"`
	OutputCapMax         int      `json:"output_cap_max"`
}
type Target struct {
	Deployment string `json:"deployment"`
	Priority   int    `json:"priority"`
}
type Alias struct {
	ID       string   `json:"id"`
	Revision int      `json:"revision"`
	Strategy string   `json:"strategy"`
	Targets  []Target `json:"targets"`
}
type Request struct {
	BodyMaxBytes       int `json:"body_max_bytes"`
	HeadersMaxBytes    int `json:"headers_max_bytes"`
	JsonMaxDepth       int `json:"json_max_depth"`
	HeaderTimeoutMs    int `json:"header_timeout_ms"`
	BodyTimeoutMs      int `json:"body_timeout_ms"`
	TimeoutMs          int `json:"timeout_ms"`
	ClientTimeoutMinMs int `json:"client_timeout_min_ms"`
}
type Attempt struct {
	TimeoutMs int `json:"timeout_ms"`
}
type Transport struct {
	DialTimeoutMs   int `json:"dial_timeout_ms"`
	TlsTimeoutMs    int `json:"tls_timeout_ms"`
	HeaderTimeoutMs int `json:"header_timeout_ms"`
}
type Stream struct {
	FirstMeaningfulMs int `json:"first_meaningful_ms"`
	IdleMs            int `json:"idle_ms"`
	WriteIdleMs       int `json:"write_idle_ms"`
	UsageTailMs       int `json:"usage_tail_ms"`
	LineMaxBytes      int `json:"line_max_bytes"`
	FrameMaxBytes     int `json:"frame_max_bytes"`
	BufferMaxBytes    int `json:"buffer_max_bytes"`
	QueueMaxEvents    int `json:"queue_max_events"`
	QueueMaxBytes     int `json:"queue_max_bytes"`
}
type Response struct {
	NonstreamMaxBytes int `json:"nonstream_max_bytes"`
}
type Admission struct {
	ActiveGlobal  int `json:"active_global"`
	PerDeployment int `json:"per_deployment"`
	ActiveTenant  int `json:"active_tenant"`
	HeaderSlots   int `json:"header_slots"`
	QueueGlobal   int `json:"queue_global"`
	QueueTenant   int `json:"queue_tenant"`
	QueueWaitMs   int `json:"queue_wait_ms"`
}
type Limits struct {
	RpmPerKey int `json:"rpm_per_key"`
}
type Catalog struct {
	MaxDeployments int `json:"max_deployments"`
	MaxAliases     int `json:"max_aliases"`
}
type Policy struct {
	MaxRules      int `json:"max_rules"`
	FallbackDepth int `json:"fallback_depth"`
}
type Store struct {
	WriterQueue   int `json:"writer_queue"`
	Readers       int `json:"readers"`
	BusyTimeoutMs int `json:"busy_timeout_ms"`
}
type Shutdown struct {
	DrainMs   int `json:"drain_ms"`
	CleanupMs int `json:"cleanup_ms"`
	TotalMs   int `json:"total_ms"`
}
type Cache struct {
	TtlMs    int  `json:"ttl_ms"`
	MaxBytes int  `json:"max_bytes"`
	Enabled  bool `json:"enabled"`
}
type Retries struct {
	MaxAttempts  int    `json:"max_attempts"`
	ReplayPolicy string `json:"replay_policy"`
}

type Tenant struct {
	ID               string   `json:"id"`
	Enabled          bool     `json:"enabled"`
	AllowAliases     []string `json:"allow_aliases"`
	Operations       []string `json:"operations"`
	AllowDeployments []string `json:"allow_deployments"`
}
type Principal struct {
	ID               string   `json:"id"`
	Tenant           string   `json:"tenant"`
	AllowAliases     []string `json:"allow_aliases"`
	Operations       []string `json:"operations"`
	AllowDeployments []string `json:"allow_deployments"`
}
