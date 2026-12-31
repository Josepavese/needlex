package config

type Config struct {
	Decision    DecisionConfig  `json:"decision,omitempty"`
	Runtime     RuntimeConfig   `json:"runtime"`
	Fetch       FetchConfig     `json:"fetch,omitempty"`
	Policy      PolicyConfig    `json:"policy"`
	Budget      BudgetConfig    `json:"budget"`
	Models      ModelsConfig    `json:"models"`
	Discovery   DiscoveryConfig `json:"discovery,omitempty"`
	Semantic    SemanticConfig  `json:"semantic,omitempty"`
	Memory      MemoryConfig    `json:"memory,omitempty"`
	Agent       AgentConfig     `json:"agent,omitempty"`
	Render      RenderConfig    `json:"render,omitempty"`
	Document    DocumentConfig  `json:"document,omitempty"`
	Network     NetworkConfig   `json:"network,omitempty"`
	SessionFile string          `json:"session_file,omitempty"`
}

// NetworkConfig selects the network destinations acquisition transports may use.
type NetworkConfig struct {
	Policy string `json:"policy,omitempty"`
}

type RuntimeConfig struct {
	MaxPages  int   `json:"max_pages"`
	MaxDepth  int   `json:"max_depth"`
	TimeoutMS int64 `json:"timeout_ms"`
	MaxBytes  int64 `json:"max_bytes"`
	LaneMax   int   `json:"lane_max"`
}

type DocumentConfig struct {
	MaxPages       int   `json:"max_pages,omitempty"`
	MaxOutputChars int   `json:"max_output_chars,omitempty"`
	TimeoutMS      int64 `json:"timeout_ms,omitempty"`
}

type FetchConfig struct {
	Profile               string `json:"profile,omitempty"`
	RetryProfile          string `json:"retry_profile,omitempty"`
	BlockedRetryBackoffMS int64  `json:"blocked_retry_backoff_ms,omitempty"`
	BlockedRetryJitterMS  int64  `json:"blocked_retry_jitter_ms,omitempty"`
	TimeoutRetryBackoffMS int64  `json:"timeout_retry_backoff_ms,omitempty"`
	TimeoutRetryJitterMS  int64  `json:"timeout_retry_jitter_ms,omitempty"`
	PerHostMinGapMS       int64  `json:"per_host_min_gap_ms,omitempty"`
	PerHostJitterMS       int64  `json:"per_host_jitter_ms,omitempty"`
}

type PolicyConfig struct {
	ThresholdConflict   float64 `json:"threshold_conflict"`
	ThresholdAmbiguity  float64 `json:"threshold_ambiguity"`
	ThresholdCoverage   float64 `json:"threshold_coverage"`
	ThresholdConfidence float64 `json:"threshold_confidence"`
}

type BudgetConfig struct {
	MaxTokens    int   `json:"max_tokens"`
	MaxLatencyMS int64 `json:"max_latency_ms"`
}

type ModelsConfig struct {
	Backend             string `json:"backend,omitempty"`
	BaseURL             string `json:"base_url,omitempty"`
	APIKey              string `json:"api_key,omitempty"`
	Router              string `json:"router"`
	Judge               string `json:"judge"`
	Extractor           string `json:"extractor"`
	Formatter           string `json:"formatter"`
	MicroTimeoutMS      int64  `json:"micro_timeout_ms,omitempty"`
	StructuredTimeoutMS int64  `json:"structured_timeout_ms,omitempty"`
	SpecialistTimeoutMS int64  `json:"specialist_timeout_ms,omitempty"`
}

type DiscoveryConfig struct {
	ProviderChain                 string `json:"provider_chain,omitempty"`
	BraveAPIKey                   string `json:"brave_api_key,omitempty"`
	ProviderFailureCooldownMS     int64  `json:"provider_failure_cooldown_ms,omitempty"`
	ProviderBlockedCooldownMS     int64  `json:"provider_blocked_cooldown_ms,omitempty"`
	ProviderTimeoutCooldownMS     int64  `json:"provider_timeout_cooldown_ms,omitempty"`
	ProviderUnavailableCooldownMS int64  `json:"provider_unavailable_cooldown_ms,omitempty"`
}

type SemanticConfig struct {
	EmbeddingURL        string                       `json:"embedding_url,omitempty"`
	ProviderModel       string                       `json:"provider_model,omitempty"`
	VectorSpace         string                       `json:"vector_space,omitempty"`
	TimeoutMS           int64                        `json:"timeout_ms,omitempty"`
	FailureCooldownMS   int64                        `json:"failure_cooldown_ms,omitempty"`
	SimilarityThreshold float64                      `json:"similarity_threshold,omitempty"`
	DominanceDelta      float64                      `json:"dominance_delta,omitempty"`
	MaxCandidates       int                          `json:"max_candidates,omitempty"`
	EmbeddingCache      SemanticEmbeddingCacheConfig `json:"embedding_cache,omitempty"`
}

type SemanticEmbeddingCacheConfig struct {
	Enabled      *bool  `json:"enabled,omitempty"`
	Dir          string `json:"dir,omitempty"`
	MaxEntries   int    `json:"max_entries,omitempty"`
	MaxBytes     int64  `json:"max_bytes,omitempty"`
	TTL          string `json:"ttl,omitempty"`
	NegativeTTL  string `json:"negative_ttl,omitempty"`
	StaleIfError *bool  `json:"stale_if_error,omitempty"`
}

type MemoryConfig struct {
	Enabled       bool   `json:"enabled,omitempty"`
	Backend       string `json:"backend,omitempty"`
	Path          string `json:"path,omitempty"`
	MaxDocuments  int    `json:"max_documents,omitempty"`
	MaxEdges      int    `json:"max_edges,omitempty"`
	MaxEmbeddings int    `json:"max_embeddings,omitempty"`
	VectorMode    string `json:"vector_mode,omitempty"`
	VectorEngine  string `json:"vector_engine,omitempty"`
	PrunePolicy   string `json:"prune_policy,omitempty"`
}

type AgentConfig struct {
	ReadableEnabled bool `json:"readable_enabled,omitempty"`
	MaxCandidates   int  `json:"max_candidates,omitempty"`
}

type RenderConfig struct {
	BrowserIdleTimeoutMS    int64              `json:"browser_idle_timeout_ms,omitempty"`
	BrowserMaxUses          int                `json:"browser_max_uses,omitempty"`
	Enabled                 bool               `json:"enabled,omitempty"`
	Provider                string             `json:"provider,omitempty"`
	BrowserPath             string             `json:"browser_path,omitempty"`
	TimeoutMS               int64              `json:"timeout_ms,omitempty"`
	MaxConcurrency          int                `json:"max_concurrency,omitempty"`
	NetworkIdleMS           int64              `json:"network_idle_ms,omitempty"`
	NetworkMaxBytes         int64              `json:"network_max_bytes,omitempty"`
	NetworkResourceMaxBytes int64              `json:"network_resource_max_bytes,omitempty"`
	NetworkMaxResources     int                `json:"network_max_resources,omitempty"`
	NetworkMaxMessages      int                `json:"network_max_messages,omitempty"`
	Visual                  RenderVisualConfig `json:"visual,omitempty"`
}

// RenderVisualConfig bounds the visual evidence a render may produce. Capture
// is opt-in per call; these limits keep one full-page image, its tiles and the
// browser-side rasterization inside a measured budget instead of turning an
// image request into an unbounded allocation.
type RenderVisualConfig struct {
	Enabled     bool  `json:"enabled,omitempty"`
	Annotate    bool  `json:"annotate,omitempty"`
	MaxPixels   int64 `json:"max_pixels,omitempty"`
	MaxHeight   int   `json:"max_height,omitempty"`
	MaxBytes    int64 `json:"max_bytes,omitempty"`
	TileHeight  int   `json:"tile_height,omitempty"`
	MaxTiles    int   `json:"max_tiles,omitempty"`
	MaxElements int   `json:"max_elements,omitempty"`
	// MaxLayoutSamples bounds each layout projection list (sections, distinct
	// assets and placements per asset) so a dense page stays a compact receipt.
	MaxLayoutSamples int `json:"max_layout_samples,omitempty"`
	// MaxLayoutHeadings bounds the heading list independently; the default
	// keeps the historical 12-heading projection while an explicit higher
	// bound can cover the whole document.
	MaxLayoutHeadings int `json:"max_layout_headings,omitempty"`
	// ReadyTimeoutMS bounds the opt-in paint-readiness wait requested with a
	// visual_ready condition. The remaining render deadline always caps it.
	ReadyTimeoutMS int64 `json:"ready_timeout_ms,omitempty"`
}

// Hard ceilings for caller-configured layout projection lists. They keep the
// projection bounded even when a caller asks for full-document coverage.
const (
	MaxVisualLayoutSamples  = 200
	MaxVisualLayoutHeadings = 500
)
