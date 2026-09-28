// wire.go is the ONE file CA-15 scans (RP-5's WiringModule): the only place that imports both
// example.com/app/internal/infrastructure/... and example.com/app/internal/interfaces/....
// ContainerBuilder.Wire() is a plain func: no goroutine, no Open/Ping/Connect/Dial/Start/http.Get
// call, so the object graph's own shape can be built and asserted on in a test with no live
// dependency (see the container test in internal/bootstrap).
package bootstrap

import (
	"example.com/app/internal/infrastructure"
	provnotifier "example.com/app/internal/infrastructure/providers/notifier"
	provstore "example.com/app/internal/infrastructure/providers/store"
	reponotifier "example.com/app/internal/infrastructure/repositories/notifier"
	repostore "example.com/app/internal/infrastructure/repositories/store"
	"example.com/app/internal/interfaces/http/handlers"
	"example.com/app/internal/usecases/greetings"
	"example.com/app/internal/usecases/greetings/policies"
	"example.com/app/internal/usecases/ports"
)

// ContainerBuilder holds only the settings; every collaborator it builds is fresh, per Wire()
// call, so a test can build the graph as many times as it likes with no shared state.
type ContainerBuilder struct {
	settings infrastructure.Settings
}

// NewContainerBuilder is the constructor (CA-05).
func NewContainerBuilder(settings infrastructure.Settings) *ContainerBuilder {
	return &ContainerBuilder{settings: settings}
}

// Wire constructs the whole graph. It opens nothing, dials nothing, starts nothing — that is
// Container.Start's job. Boot order is close order reversed: each provider joins `providers` the
// instant it is constructed, and nothing below opens it.
func (b *ContainerBuilder) Wire() *Container {
	settings := b.settings

	var providers []Lifecycle

	storeProvider := provstore.NewInMemoryStoreProvider(settings)
	providers = append(providers, storeProvider)
	store := repostore.NewGreetingRepository(storeProvider)

	notifier, providers := b.notifier(settings, providers)
	renderer := policies.NewGreetingRenderer(settings.GreetingMaxNameLength)
	createGreeting := greetings.NewCreateGreeting(store, notifier, renderer)

	hs := []handlers.Handler{handlers.NewGreetingHandler(createGreeting)}

	return NewContainer(providers, createGreeting, hs)
}

// notifier is the ONE read of NotificationsEnabled in the whole process (CA-13). Off is not "no
// collaborator", it is NoNotifier — so CreateGreeting has no branch to take. On the enabled path
// the HTTP provider is constructed here and appended to providers; with the flag off it is never
// constructed, so the default template touches no network at all.
func (b *ContainerBuilder) notifier(settings infrastructure.Settings, providers []Lifecycle) (ports.Notifier, []Lifecycle) {
	if !settings.NotificationsEnabled {
		return ports.NoNotifier{}, providers
	}
	provider := provnotifier.NewHTTPNotifierProvider(settings)
	providers = append(providers, provider)
	return reponotifier.NewHTTPNotifierRepository(provider), providers
}
