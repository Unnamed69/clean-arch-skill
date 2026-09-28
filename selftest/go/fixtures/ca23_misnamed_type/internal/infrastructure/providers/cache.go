package providers

// CacheStore lives under providers/ but is not named like a provider.
type CacheStore struct{}

func (CacheStore) Ping() {}
