package config

func defaults() Config {
	return Config{
		API: Listener{Listen: "127.0.0.1:8080"}, Management: Listener{Listen: "127.0.0.1:9090"}, Logging: Logging{Level: "info"},
		Request:   Request{BodyMaxBytes: 262144, HeadersMaxBytes: 16384, JsonMaxDepth: 32, HeaderTimeoutMs: 5000, BodyTimeoutMs: 5000, TimeoutMs: 60000, ClientTimeoutMinMs: 100},
		Attempt:   Attempt{TimeoutMs: 45000},
		Transport: Transport{DialTimeoutMs: 3000, TlsTimeoutMs: 3000, HeaderTimeoutMs: 15000},
		Stream:    Stream{FirstMeaningfulMs: 15000, IdleMs: 15000, WriteIdleMs: 10000, UsageTailMs: 2000, LineMaxBytes: 65536, FrameMaxBytes: 262144, BufferMaxBytes: 262144, QueueMaxEvents: 16, QueueMaxBytes: 262144},
		Response:  Response{NonstreamMaxBytes: 1048576},
		Admission: Admission{ActiveGlobal: 32, PerDeployment: 8, ActiveTenant: 8, HeaderSlots: 64, QueueGlobal: 16, QueueTenant: 4, QueueWaitMs: 100},
		Limits:    Limits{RpmPerKey: 60},
		Catalog:   Catalog{MaxDeployments: 128, MaxAliases: 128},
		Policy:    Policy{MaxRules: 64, FallbackDepth: 8},
		Store:     Store{WriterQueue: 64, Readers: 4, BusyTimeoutMs: 100},
		Shutdown:  Shutdown{DrainMs: 30000, CleanupMs: 2000, TotalMs: 35000},
		Cache:     Cache{TtlMs: 60000, MaxBytes: 33554432},
		Retries:   Retries{MaxAttempts: 2, ReplayPolicy: "safe_only"},
	}
}

func validateBounds(c Config) error {
	if c.Request.BodyMaxBytes < 1 || c.Request.BodyMaxBytes > 262144 {
		return invalid("range")
	}
	if c.Request.HeadersMaxBytes < 1 || c.Request.HeadersMaxBytes > 16384 {
		return invalid("range")
	}
	if c.Request.JsonMaxDepth < 1 || c.Request.JsonMaxDepth > 32 {
		return invalid("range")
	}
	if c.Request.HeaderTimeoutMs < 1 || c.Request.HeaderTimeoutMs > 120000 {
		return invalid("range")
	}
	if c.Request.BodyTimeoutMs < 1 || c.Request.BodyTimeoutMs > 120000 {
		return invalid("range")
	}
	if c.Request.TimeoutMs < 100 || c.Request.TimeoutMs > 120000 {
		return invalid("range")
	}
	if c.Request.ClientTimeoutMinMs < 1 || c.Request.ClientTimeoutMinMs > 120000 {
		return invalid("range")
	}
	if c.Attempt.TimeoutMs < 1 || c.Attempt.TimeoutMs > 120000 {
		return invalid("range")
	}
	if c.Transport.DialTimeoutMs < 1 || c.Transport.DialTimeoutMs > 120000 {
		return invalid("range")
	}
	if c.Transport.TlsTimeoutMs < 1 || c.Transport.TlsTimeoutMs > 120000 {
		return invalid("range")
	}
	if c.Transport.HeaderTimeoutMs < 1 || c.Transport.HeaderTimeoutMs > 120000 {
		return invalid("range")
	}
	if c.Stream.FirstMeaningfulMs < 1 || c.Stream.FirstMeaningfulMs > 120000 {
		return invalid("range")
	}
	if c.Stream.IdleMs < 1 || c.Stream.IdleMs > 120000 {
		return invalid("range")
	}
	if c.Stream.WriteIdleMs < 1 || c.Stream.WriteIdleMs > 120000 {
		return invalid("range")
	}
	if c.Stream.UsageTailMs < 1 || c.Stream.UsageTailMs > 120000 {
		return invalid("range")
	}
	if c.Stream.LineMaxBytes < 1 || c.Stream.LineMaxBytes > 65536 {
		return invalid("range")
	}
	if c.Stream.FrameMaxBytes < 1 || c.Stream.FrameMaxBytes > 262144 {
		return invalid("range")
	}
	if c.Stream.BufferMaxBytes < 1 || c.Stream.BufferMaxBytes > 262144 {
		return invalid("range")
	}
	if c.Stream.QueueMaxEvents < 1 || c.Stream.QueueMaxEvents > 16 {
		return invalid("range")
	}
	if c.Stream.QueueMaxBytes < 1 || c.Stream.QueueMaxBytes > 262144 {
		return invalid("range")
	}
	if c.Response.NonstreamMaxBytes < 1 || c.Response.NonstreamMaxBytes > 1048576 {
		return invalid("range")
	}
	if c.Admission.ActiveGlobal < 1 || c.Admission.ActiveGlobal > 32 {
		return invalid("range")
	}
	if c.Admission.PerDeployment < 1 || c.Admission.PerDeployment > 8 {
		return invalid("range")
	}
	if c.Admission.ActiveTenant < 1 || c.Admission.ActiveTenant > 8 {
		return invalid("range")
	}
	if c.Admission.HeaderSlots < 1 || c.Admission.HeaderSlots > 64 {
		return invalid("range")
	}
	if c.Admission.QueueGlobal < 0 || c.Admission.QueueGlobal > 16 {
		return invalid("range")
	}
	if c.Admission.QueueTenant < 0 || c.Admission.QueueTenant > 4 {
		return invalid("range")
	}
	if c.Admission.QueueWaitMs < 1 || c.Admission.QueueWaitMs > 100 {
		return invalid("range")
	}
	if c.Limits.RpmPerKey < 1 || c.Limits.RpmPerKey > 60 {
		return invalid("range")
	}
	if c.Catalog.MaxDeployments < 1 || c.Catalog.MaxDeployments > 128 {
		return invalid("range")
	}
	if c.Catalog.MaxAliases < 1 || c.Catalog.MaxAliases > 128 {
		return invalid("range")
	}
	if c.Policy.MaxRules < 1 || c.Policy.MaxRules > 64 {
		return invalid("range")
	}
	if c.Policy.FallbackDepth < 1 || c.Policy.FallbackDepth > 8 {
		return invalid("range")
	}
	if c.Store.WriterQueue < 1 || c.Store.WriterQueue > 64 {
		return invalid("range")
	}
	if c.Store.Readers < 1 || c.Store.Readers > 4 {
		return invalid("range")
	}
	if c.Store.BusyTimeoutMs < 1 || c.Store.BusyTimeoutMs > 100 {
		return invalid("range")
	}
	if c.Shutdown.DrainMs < 1 || c.Shutdown.DrainMs > 30000 {
		return invalid("range")
	}
	if c.Shutdown.CleanupMs < 1 || c.Shutdown.CleanupMs > 2000 {
		return invalid("range")
	}
	if c.Shutdown.TotalMs < 1 || c.Shutdown.TotalMs > 35000 {
		return invalid("range")
	}
	if c.Cache.TtlMs < 1 || c.Cache.TtlMs > 300000 {
		return invalid("range")
	}
	if c.Cache.MaxBytes < 1 || c.Cache.MaxBytes > 33554432 {
		return invalid("range")
	}
	if c.Retries.MaxAttempts < 1 || c.Retries.MaxAttempts > 3 {
		return invalid("range")
	}
	if c.Request.ClientTimeoutMinMs > c.Request.TimeoutMs || c.Attempt.TimeoutMs > c.Request.TimeoutMs {
		return invalid("timeout_order")
	}
	if c.Admission.ActiveTenant > c.Admission.ActiveGlobal || c.Admission.PerDeployment > c.Admission.ActiveGlobal || c.Admission.QueueTenant > c.Admission.QueueGlobal || c.Admission.HeaderSlots < c.Admission.ActiveGlobal {
		return invalid("admission_order")
	}
	if c.Shutdown.DrainMs+c.Shutdown.CleanupMs > c.Shutdown.TotalMs {
		return invalid("shutdown_order")
	}
	if c.Stream.LineMaxBytes > c.Stream.FrameMaxBytes || c.Stream.FrameMaxBytes > c.Stream.BufferMaxBytes || c.Stream.FrameMaxBytes > c.Stream.QueueMaxBytes {
		return invalid("stream_order")
	}
	if c.Cache.Enabled {
		return invalid("unsupported_cache")
	}
	if c.Retries.ReplayPolicy != "safe_only" {
		return invalid("unsupported_replay_policy")
	}
	switch c.Logging.Level {
	case "debug", "info", "warn", "error":
	default:
		return invalid("log_level")
	}
	return nil
}
