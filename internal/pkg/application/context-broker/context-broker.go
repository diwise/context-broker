package contextbroker

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/diwise/context-broker/internal/pkg/application/cim"
	"github.com/diwise/context-broker/internal/pkg/application/config"
	"github.com/diwise/context-broker/internal/pkg/application/subscriptions"
	"github.com/diwise/context-broker/pkg/ngsild"
	"github.com/diwise/context-broker/pkg/ngsild/client"
	"github.com/diwise/context-broker/pkg/ngsild/errors"
	"github.com/diwise/context-broker/pkg/ngsild/types"
	"github.com/diwise/context-broker/pkg/ngsild/types/entities"
	"github.com/diwise/context-broker/pkg/ngsild/types/properties"
	"github.com/diwise/service-chassis/pkg/infrastructure/env"
)

type contextBrokerApp struct {
	tenants     map[string][]config.ContextSourceConfig
	notifier    subscriptions.Notifier
	debugClient string
	objectLocks *objectLocks
}

func New(ctx context.Context, cfg config.Config) (cim.ContextInformationManager, error) {

	notifier, _ := subscriptions.NewNotifier(ctx, cfg)

	app := &contextBrokerApp{
		tenants:     make(map[string][]config.ContextSourceConfig),
		notifier:    notifier,
		debugClient: env.GetVariableOrDefault(ctx, "CONTEXT_BROKER_CLIENT_DEBUG", "false"),
		objectLocks: newObjectLocks(),
	}

	for _, tenant := range cfg.Tenants {
		app.tenants[tenant.ID] = tenant.ContextSources
	}

	return app, nil
}

func (app *contextBrokerApp) CreateEntity(ctx context.Context, tenant string, entity types.Entity, headers map[string][]string) (*ngsild.CreateEntityResult, error) {
	sources, ok := app.tenants[tenant]
	if !ok {
		return nil, errors.NewUnknownTenantError(tenant)
	}

	if err := prepareObjects(entity, false); err != nil {
		return nil, err
	}

	entityID := entity.ID()
	entityType := entity.Type()

	for _, src := range sources {
		for _, reginfo := range src.Information {
			for _, entityInfo := range reginfo.Entities {
				if entityInfo.Type != entityType {
					continue
				}

				regexpForID, err := regexp.CompilePOSIX(entityInfo.IDPattern)
				if err != nil {
					continue
				}

				if !regexpForID.MatchString(entityID) {
					continue
				}

				cbClient := client.NewContextBrokerClient(src.Endpoint, client.Debug(app.debugClient))
				result, err := cbClient.CreateEntity(ctx, entity, headers)
				if err != nil {
					return nil, err
				}

				if app.notifier != nil {
					app.notifier.EntityCreated(ctx, entity, tenant)
				}

				return result, nil
			}
		}
	}

	return nil, errors.NewNotFoundError(fmt.Sprintf("no context source found that could create type %s with id %s", entityType, entityID))
}

func notInSlice(find string, slice []string) bool {
	return !slices.Contains(slice, find)
}

func (app *contextBrokerApp) QueryEntities(ctx context.Context, tenant string, entityTypes, entityAttributes []string, query string, headers map[string][]string) (*ngsild.QueryEntitiesResult, error) {
	sources, ok := app.tenants[tenant]
	if !ok {
		return nil, errors.NewUnknownTenantError(tenant)
	}

	for _, src := range sources {
		for _, reginfo := range src.Information {
			for _, entityInfo := range reginfo.Entities {
				if notInSlice(entityInfo.Type, entityTypes) {
					continue
				}

				cbClient := client.NewContextBrokerClient(src.Endpoint, client.Debug(app.debugClient))
				return cbClient.QueryEntities(ctx, entityTypes, entityAttributes, query, headers)
			}
		}
	}

	return nil, errors.NewNotFoundError(fmt.Sprintf("no context source found that could handle query %s", query))
}

func (app *contextBrokerApp) RetrieveEntity(ctx context.Context, tenant, entityID string, headers map[string][]string) (types.Entity, error) {
	sources, ok := app.tenants[tenant]
	if !ok {
		return nil, errors.NewUnknownTenantError(tenant)
	}

	for _, src := range sources {
		for _, reginfo := range src.Information {
			for _, entityInfo := range reginfo.Entities {

				regexpForID, err := regexp.CompilePOSIX(entityInfo.IDPattern)
				if err != nil {
					continue
				}

				if !regexpForID.MatchString(entityID) {
					continue
				}

				cbClient := client.NewContextBrokerClient(src.Endpoint, client.Debug(app.debugClient))
				return cbClient.RetrieveEntity(ctx, entityID, headers)
			}
		}
	}

	return nil, errors.NewNotFoundError(fmt.Sprintf("no context source found that could provide entity %s", entityID))
}

func (app *contextBrokerApp) QueryTemporalEvolutionOfEntities(ctx context.Context, tenant string, entityIDs, entityTypes []string, params cim.TemporalQueryParams, headers map[string][]string) (*ngsild.QueryTemporalEntitiesResult, error) {
	sources, ok := app.tenants[tenant]
	if !ok {
		return nil, errors.NewUnknownTenantError(tenant)
	}

	matchesIDPattern := func(ids []string, reg *regexp.Regexp) bool {
		if slices.ContainsFunc(ids, reg.MatchString) {
			return true
		}

		return (len(ids) == 0) // true if there were no ids to match, false otherwise
	}

	for _, src := range sources {
		for _, reginfo := range src.Information {
			for _, entityInfo := range reginfo.Entities {

				if !src.Temporal.Enabled {
					continue
				}

				if len(entityTypes) > 0 && notInSlice(entityInfo.Type, entityTypes) {
					continue
				}

				regexpForID, err := regexp.CompilePOSIX(entityInfo.IDPattern)
				if err != nil {
					continue
				}

				// TODO: This might be a partial match and require dispatching the
				// query to more than one context source. This implementation will
				// only query the first match though, so do not mix ids from different
				// entity types!
				if !matchesIDPattern(entityIDs, regexpForID) {
					continue
				}

				cbClient := client.NewContextBrokerClient(src.TemporalEndpoint(), client.Debug(app.debugClient))
				queryParams := make([]client.RequestDecoratorFunc, 0, 10)

				if len(entityIDs) > 0 {
					queryParams = append(queryParams, client.IDs(entityIDs))
				}

				if len(entityTypes) > 0 {
					queryParams = append(queryParams, client.Types(entityTypes))
				}

				attrs, ok := params.Attributes()
				if ok {
					queryParams = append(queryParams, client.Attributes(attrs))
				}

				temprel, ok := params.TemporalRelation()
				if ok {
					if temprel == "after" {
						t, _ := params.TimeAt()
						queryParams = append(queryParams, client.After(t))
					} else if temprel == "between" {
						st, _ := params.TimeAt()
						et, _ := params.EndTimeAt()
						queryParams = append(queryParams, client.Between(st, et))
					} else if temprel == "before" {
						t, _ := params.TimeAt()
						queryParams = append(queryParams, client.Before(t))
					}
				}

				count, ok := params.LastN()
				if ok {
					queryParams = append(queryParams, client.LastN(count))
				}

				return cbClient.QueryTemporalEvolutionOfEntities(ctx, headers, queryParams...)
			}
		}
	}

	return nil, errors.NewNotFoundError("no context source found that could provide temporal evolution of entities")
}

func (app *contextBrokerApp) RetrieveTemporalEvolutionOfEntity(ctx context.Context, tenant, entityID string, params cim.TemporalQueryParams, headers map[string][]string) (*ngsild.RetrieveTemporalEvolutionOfEntityResult, error) {
	sources, ok := app.tenants[tenant]
	if !ok {
		return nil, errors.NewUnknownTenantError(tenant)
	}

	for _, src := range sources {
		for _, reginfo := range src.Information {
			for _, entityInfo := range reginfo.Entities {

				regexpForID, err := regexp.CompilePOSIX(entityInfo.IDPattern)
				if err != nil {
					continue
				}

				if !regexpForID.MatchString(entityID) {
					continue
				}

				if !src.Temporal.Enabled {
					return nil, errors.NewNotFoundError("matching context source does not support temporal evolution")
				}

				cbClient := client.NewContextBrokerClient(src.TemporalEndpoint(), client.Debug(app.debugClient))
				queryParams := make([]client.RequestDecoratorFunc, 0, 10)

				attrs, ok := params.Attributes()
				if ok {
					queryParams = append(queryParams, client.Attributes(attrs))
				}

				temprel, ok := params.TemporalRelation()
				if ok {
					if temprel == "after" {
						t, _ := params.TimeAt()
						queryParams = append(queryParams, client.After(t))
					} else if temprel == "between" {
						st, _ := params.TimeAt()
						et, _ := params.EndTimeAt()
						queryParams = append(queryParams, client.Between(st, et))
					} else if temprel == "before" {
						t, _ := params.TimeAt()
						queryParams = append(queryParams, client.Before(t))
					}
				}

				count, ok := params.LastN()
				if ok {
					queryParams = append(queryParams, client.LastN(count))
				}

				return cbClient.RetrieveTemporalEvolutionOfEntity(ctx, entityID, headers, queryParams...)
			}
		}
	}

	return nil, errors.NewNotFoundError(fmt.Sprintf("no context source found that could provide temporal evolution of entity %s", entityID))
}

func (app *contextBrokerApp) RetrieveTypes(ctx context.Context, tenant string, headers map[string][]string) ([]string, error) {
	sources, ok := app.tenants[tenant]
	if !ok {
		return nil, errors.NewUnknownTenantError(tenant)
	}

	availableTypes := map[string]struct{}{}

	for _, src := range sources {
		for _, reginfo := range src.Information {
			for _, entityInfo := range reginfo.Entities {
				availableTypes[entityInfo.Type] = struct{}{}
			}
		}
	}

	typeList := make([]string, 0, len(availableTypes))

	for k := range availableTypes {
		typeList = append(typeList, k)
	}

	sort.Strings(typeList)

	return typeList, nil
}

func (app *contextBrokerApp) MergeEntity(ctx context.Context, tenant, entityID string, fragment types.EntityFragment, headers map[string][]string) (*ngsild.MergeEntityResult, error) {
	sources, ok := app.tenants[tenant]
	if !ok {
		return nil, errors.NewUnknownTenantError(tenant)
	}

	if err := prepareObjects(fragment, true); err != nil {
		return nil, err
	}

	for _, src := range sources {
		for _, reginfo := range src.Information {
			for _, entityInfo := range reginfo.Entities {

				regexpForID, err := regexp.CompilePOSIX(entityInfo.IDPattern)
				if err != nil {
					continue
				}

				if !regexpForID.MatchString(entityID) {
					continue
				}

				cbClient := client.NewContextBrokerClient(src.Endpoint, client.Debug(app.debugClient))

				if hasObject(fragment) {
					unlock, err := app.objectLocks.lock(ctx, tenant, entityID)
					if err != nil {
						return nil, err
					}
					defer unlock()
				}

				current, err := cbClient.RetrieveEntity(ctx, entityID, map[string][]string{
					"Accept": {"application/ld+json"},
					"Link":   {linkHeader(fragment)},
				})
				if err != nil {
					return nil, err
				}

				fragmentImpl, ok := fragment.(*entities.EntityImpl)
				if ok {
					eqFloat64 := func(a, b float64) bool {
						return math.Abs(a-b) <= 0.0001
					}
					eqTime := func(a, b string) bool {
						atime, err := time.Parse(time.RFC3339, a)
						if err != nil {
							return false
						}
						btime, err := time.Parse(time.RFC3339, b)
						if err != nil {
							return false
						}
						return atime.Equal(btime)
					}

					current.ForEachAttribute(func(ct, cn string, cc any) {
						fragmentImpl.RemoveAttribute(func(ft, fn string, fc any) bool {
							if ct == ft && cn == fn {
								switch cc.(type) {
								case *properties.NumberProperty:
									c, cok := cc.(*properties.NumberProperty)
									f, fok := fc.(*properties.NumberProperty)
									return cok && fok && eqFloat64(c.Val, f.Val) && eqTime(c.ObservedAt(), f.ObservedAt())
								case *properties.TextProperty:
									c, cok := cc.(*properties.TextProperty)
									f, fok := fc.(*properties.TextProperty)
									return cok && fok && strings.EqualFold(c.Val, f.Val) && eqTime(c.ObservedAt(), f.ObservedAt())
								case *properties.BooleanProperty:
									c, cok := cc.(*properties.BooleanProperty)
									f, fok := fc.(*properties.BooleanProperty)
									return cok && fok && c.Val == f.Val && eqTime(c.ObservedAt(), f.ObservedAt())
								case *properties.TextListProperty:
									//TODO: impl support for TextListProperty?
									return false
								default:
									return false
								}
							}
							return false
						})
					})
				}

				result, err := mergeEntity(ctx, cbClient, entityID, current, fragment, headers)
				if err != nil {
					return result, err
				}

				app.notifyEntityUpdated(ctx, cbClient, tenant, entityID, headers)

				return result, err
			}
		}
	}

	return nil, errors.NewNotFoundError(fmt.Sprintf("no context source found that could update attributes for entity %s", entityID))
}

// mergeEntity merges the fragment without the requests that Orion-LD cannot handle. A merge that adds an attribute, or adds
// metadata such as observedAt or unitCode that an attribute does not have, is stored without any history, not even of the
// other attributes in the same request (verified with 1.5.1 and 1.14.0). If the attribute has no metadata at all, 1.5.1 crashes.
// Some objects are not merged correctly either, see mergeObject.
//
// Such attributes are written first, in requests of their own. The new ones come before all others since they are the
// ones that the context source may refuse because of their names. If a later request fails, those before it remain. The
// client gets the error and can send the same fragment again.
func mergeEntity(ctx context.Context, source client.ContextBrokerClient, entityID string, current types.Entity, fragment types.EntityFragment, headers map[string][]string) (*ngsild.MergeEntityResult, error) {
	remaining, ok := fragment.(*entities.EntityImpl)
	if !ok {
		return source.MergeEntity(ctx, entityID, fragment, headers)
	}

	stored := map[string]any{}
	current.ForEachAttribute(func(_, name string, contents any) { stored[name] = contents })

	objects, replaced := map[string]bool{}, map[string]bool{}
	remaining.ForEachAttribute(func(_, name string, contents any) {
		_, objects[name] = contents.(*properties.ObjectProperty)
		replaced[name] = mergeObject(contents, stored[name], addsMetadata(contents, stored[name]))
	})

	added := remaining.Extract(func(name string, _ any) bool {
		_, exists := stored[name]
		return !exists
	})
	alone := remaining.Extract(func(name string, _ any) bool { return replaced[name] })

	if len(added.AttributeNames()) > 0 {
		result, err := source.AppendEntityAttributes(ctx, entityID, added, false, headers)
		if err != nil {
			return nil, err
		}

		// An attribute may exist even if we did not find it, if the fragment has its full IRI or if it was just added by
		// another client. An append would replace it and its metadata. An object would lose the keys that are not in the
		// fragment, so the client gets an error instead.
		if result.IsMultiStatus() {
			for _, name := range added.AttributeNames() {
				if slices.Contains(result.Updated, name) {
					continue
				}
				if objects[name] {
					return nil, errors.NewAlreadyExistsError(fmt.Sprintf("the object %s cannot be merged since it was not found with that name when the entity was read, but it exists", name))
				}
				if err := updateAttribute(ctx, source, entityID, name, added, headers); err != nil {
					return nil, err
				}
			}
		}
	}

	for _, name := range alone.AttributeNames() {
		if err := updateAttribute(ctx, source, entityID, name, alone, headers); err != nil {
			return nil, err
		}
	}

	written := len(added.AttributeNames()) + len(alone.AttributeNames())
	if written > 0 && len(remaining.AttributeNames()) == 0 {
		return &ngsild.MergeEntityResult{}, nil
	}

	return source.MergeEntity(ctx, entityID, remaining, headers)
}

func updateAttribute(ctx context.Context, source client.ContextBrokerClient, entityID, name string, fragment types.EntityFragment, headers map[string][]string) error {
	result, err := source.UpdateEntityAttribute(ctx, entityID, name, fragment, headers)
	if err != nil {
		return err
	}
	if result.IsMultiStatus() {
		return errors.NewBadRequestDataError(fmt.Sprintf("failed to update attribute %s: %s", name, result.Bytes()))
	}

	return nil
}

// addsMetadata returns true if the attribute has any metadata that the stored attribute does not have
func addsMetadata(attribute, stored any) bool {
	observedAt, observedBy, unitCode := metadata(attribute)
	storedObservedAt, storedObservedBy, storedUnitCode := metadata(stored)

	return observedAt && !storedObservedAt || observedBy && !storedObservedBy || unitCode && !storedUnitCode
}

func metadata(attribute any) (observedAt, observedBy, unitCode bool) {
	switch a := attribute.(type) {
	case *properties.NumberProperty:
		return a.ObservedAt_ != nil, a.ObservedBy != nil, a.UnitCode != nil
	case *properties.BooleanProperty:
		return a.ObservedAt_ != nil, a.ObservedBy != nil, false
	case *properties.TextProperty:
		return a.ObservedAt_ != nil, false, false
	case *properties.TextListProperty:
		return a.ObservedAt_ != nil, false, false
	case *properties.ListProperty:
		return a.ObservedAt_ != nil, a.ObservedBy != nil, a.UnitCode != nil
	case *properties.ObjectProperty:
		return a.ObservedAt_ != nil, a.ObservedBy != nil, a.UnitCode != nil
	default:
		return false, false, false
	}
}

// linkHeader refers to the context of the fragment, so that a stored entity has the same names for the same attributes.
func linkHeader(fragment types.EntityFragment) string {
	f, ok := fragment.(*entities.EntityImpl)
	if !ok || len(f.Context()) == 0 || slices.Contains(f.Context(), entities.DefaultContextURL) {
		return entities.LinkHeader
	}

	// The core context applies to all entities and does not say anything about other attributes
	context := f.Context()[0]
	for _, url := range f.Context() {
		if !strings.Contains(url, "ngsi-ld-core-context") {
			context = url
			break
		}
	}

	return strings.Replace(entities.LinkHeader, entities.DefaultContextURL, context, 1)
}

// notifyEntityUpdated spawns a go routine to fetch the updated entity in its entirety
func (app *contextBrokerApp) notifyEntityUpdated(ctx context.Context, cbClient client.ContextBrokerClient, tenant, entityID string, headers map[string][]string) {
	if app.notifier == nil {
		return
	}

	go func() {
		delete(headers, "Content-Type")
		headers["Accept"] = []string{"application/ld+json"}
		headers["Link"] = []string{entities.LinkHeader}

		ctx := context.WithoutCancel(ctx)

		entity, err := cbClient.RetrieveEntity(ctx, entityID, headers)
		if err == nil {
			app.notifier.EntityUpdated(ctx, entity, tenant)
		}
	}()
}

// sourceOfEntity returns a client for the first context source with a matching id pattern
func (app *contextBrokerApp) sourceOfEntity(tenant, entityID string) (client.ContextBrokerClient, error) {
	sources, ok := app.tenants[tenant]
	if !ok {
		return nil, errors.NewUnknownTenantError(tenant)
	}

	for _, src := range sources {
		for _, reginfo := range src.Information {
			for _, entityInfo := range reginfo.Entities {
				regexpForID, err := regexp.CompilePOSIX(entityInfo.IDPattern)
				if err == nil && regexpForID.MatchString(entityID) {
					return client.NewContextBrokerClient(src.Endpoint, client.Debug(app.debugClient)), nil
				}
			}
		}
	}

	return nil, errors.NewNotFoundError(fmt.Sprintf("no context source found that could update attributes for entity %s", entityID))
}

func (app *contextBrokerApp) UpdateEntityAttribute(ctx context.Context, tenant, entityID, attributeName string, fragment types.EntityFragment, headers map[string][]string) (*ngsild.UpdateEntityAttributesResult, error) {
	cbClient, err := app.sourceOfEntity(tenant, entityID)
	if err != nil {
		return nil, err
	}

	if err := prepareObjects(fragment, false); err != nil {
		return nil, err
	}

	result, err := cbClient.UpdateEntityAttribute(ctx, entityID, attributeName, fragment, headers)
	if err != nil {
		return nil, err
	}

	app.notifyEntityUpdated(ctx, cbClient, tenant, entityID, headers)

	return result, nil
}

func (app *contextBrokerApp) AppendEntityAttributes(ctx context.Context, tenant, entityID string, fragment types.EntityFragment, overwrite bool, headers map[string][]string) (*ngsild.UpdateEntityAttributesResult, error) {
	cbClient, err := app.sourceOfEntity(tenant, entityID)
	if err != nil {
		return nil, err
	}

	if err := prepareObjects(fragment, false); err != nil {
		return nil, err
	}

	result, err := cbClient.AppendEntityAttributes(ctx, entityID, fragment, overwrite, headers)
	if err != nil {
		return nil, err
	}

	app.notifyEntityUpdated(ctx, cbClient, tenant, entityID, headers)

	return result, nil
}

func (app *contextBrokerApp) UpdateEntityAttributes(ctx context.Context, tenant, entityID string, fragment types.EntityFragment, headers map[string][]string) (*ngsild.UpdateEntityAttributesResult, error) {
	sources, ok := app.tenants[tenant]
	if !ok {
		return nil, errors.NewUnknownTenantError(tenant)
	}

	if err := prepareObjects(fragment, false); err != nil {
		return nil, err
	}

	for _, src := range sources {
		for _, reginfo := range src.Information {
			for _, entityInfo := range reginfo.Entities {

				regexpForID, err := regexp.CompilePOSIX(entityInfo.IDPattern)
				if err != nil {
					continue
				}

				if !regexpForID.MatchString(entityID) {
					continue
				}

				cbClient := client.NewContextBrokerClient(src.Endpoint, client.Debug(app.debugClient))
				result, err := cbClient.UpdateEntityAttributes(ctx, entityID, fragment, headers)
				if err != nil {
					return result, err
				}

				app.notifyEntityUpdated(ctx, cbClient, tenant, entityID, headers)

				return result, err
			}
		}
	}

	return nil, errors.NewNotFoundError(fmt.Sprintf("no context source found that could update attributes for entity %s", entityID))
}

func (app *contextBrokerApp) DeleteEntity(ctx context.Context, tenant, entityID string) (*ngsild.DeleteEntityResult, error) {
	sources, ok := app.tenants[tenant]
	if !ok {
		return nil, errors.NewUnknownTenantError(tenant)
	}

	for _, src := range sources {
		for _, reginfo := range src.Information {
			for _, entityInfo := range reginfo.Entities {
				regexpForID, err := regexp.CompilePOSIX(entityInfo.IDPattern)
				if err != nil {
					continue
				}

				if !regexpForID.MatchString(entityID) {
					continue
				}

				cbClient := client.NewContextBrokerClient(src.Endpoint, client.Debug(app.debugClient))
				return cbClient.DeleteEntity(ctx, entityID)
			}
		}
	}

	return nil, errors.NewNotFoundError(fmt.Sprintf("no context source found that could delete entity with id %s", entityID))
}

func (app *contextBrokerApp) Start() error {
	if app.notifier != nil {
		return app.notifier.Start()
	}

	return nil
}

func (app *contextBrokerApp) Stop() error {
	if app.notifier != nil {
		return app.notifier.Stop()
	}

	return nil
}
