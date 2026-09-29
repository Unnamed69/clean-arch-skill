// CA-07 sibling repositories: repositories/<a>/ importing repositories/<b>/ (b != a) fails; an
// own sub-package, a provider import and the shared RepositoriesDir root pass.
package selftest

import "testing"

const (
	opensearchRepo = `package opensearch

type SearchRepository struct{}

func (SearchRepository) Ping() {}
`
	postgresClientProvider = `package postgres

type ClientProvider struct{}

func (ClientProvider) Ping() {}
`
)

func postgresRepo(importPath string) string {
	return `package postgres

import dep "` + importPath + `"

type LogRepository struct {
	dep any
}

func (LogRepository) Ping() {}

var _ = dep.Marker{}
`
}

func TestCA07RepositoryImportingSiblingRepositoryFails(t *testing.T) {
	root := cleanCopy(t, "")
	plant(t, root, map[string]string{
		"internal/infrastructure/repositories/opensearch/search_repository.go": opensearchRepo + "\ntype Marker struct{}\n",
		"internal/infrastructure/repositories/postgres/log_repository.go":      postgresRepo("fixture/internal/infrastructure/repositories/opensearch"),
	})
	found := runAll(t, root)
	want := "repository `postgres` imports sibling repository `opensearch`"
	if len(found) != 1 || found[0].RuleID != "CA-07" || found[0].Line != 3 || found[0].What != want {
		t.Errorf("expected one CA-07 %q, got %v", want, findingTuples(found))
	}
}

func TestCA07RepositoryImportingOwnSubPackagePasses(t *testing.T) {
	root := cleanCopy(t, "")
	plant(t, root, map[string]string{
		"internal/infrastructure/repositories/postgres/rows/rows.go":      "package rows\n\ntype Marker struct{}\n",
		"internal/infrastructure/repositories/postgres/log_repository.go": postgresRepo("fixture/internal/infrastructure/repositories/postgres/rows"),
	})
	if found := runAll(t, root); len(found) != 0 {
		t.Errorf("expected zero findings, got %v", findingTuples(found))
	}
}

func TestCA07RepositoryImportingProviderPasses(t *testing.T) {
	root := cleanCopy(t, "")
	plant(t, root, map[string]string{
		"internal/infrastructure/providers/postgres/client_provider.go":   postgresClientProvider + "\ntype Marker struct{}\n",
		"internal/infrastructure/repositories/postgres/log_repository.go": postgresRepo("fixture/internal/infrastructure/providers/postgres"),
	})
	if found := runAll(t, root); len(found) != 0 {
		t.Errorf("expected zero findings, got %v", findingTuples(found))
	}
}

// Files directly in RepositoriesDir belong to no repository: importing a sub-package from the
// root, or the root from a sub-package, is never a sibling import.
func TestCA07RepositoriesRootImportingSubPackagePasses(t *testing.T) {
	root := cleanCopy(t, "")
	plant(t, root, map[string]string{
		"internal/infrastructure/repositories/opensearch/search_repository.go": opensearchRepo + "\ntype Marker struct{}\n",
		"internal/infrastructure/repositories/composite.go": `package repositories

import dep "fixture/internal/infrastructure/repositories/opensearch"

type CompositeRepository struct {
	dep any
}

func (CompositeRepository) Ping() {}

var _ = dep.Marker{}
`,
	})
	if found := runAll(t, root); len(found) != 0 {
		t.Errorf("expected zero findings, got %v", findingTuples(found))
	}
}

func TestCA07SubPackageImportingRepositoriesRootPasses(t *testing.T) {
	root := cleanCopy(t, "")
	plant(t, root, map[string]string{
		"internal/infrastructure/repositories/marker.go":                  "package repositories\n\ntype Marker struct{}\n",
		"internal/infrastructure/repositories/postgres/log_repository.go": postgresRepo("fixture/internal/infrastructure/repositories"),
	})
	if found := runAll(t, root); len(found) != 0 {
		t.Errorf("expected zero findings, got %v", findingTuples(found))
	}
}
