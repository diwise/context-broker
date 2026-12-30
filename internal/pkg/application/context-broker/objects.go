package contextbroker

import (
	"context"
	"fmt"
	"hash/maphash"
	"maps"
	"slices"
	"strings"

	"github.com/diwise/context-broker/pkg/ngsild/errors"
	"github.com/diwise/context-broker/pkg/ngsild/types"
	"github.com/diwise/context-broker/pkg/ngsild/types/properties"
)

type object = map[string]any

// ngsildNull is used instead of null, which is not a value in JSON-LD.
const ngsildNull string = "urn:ngsi-ld:null"

// objectLocks makes the merges of objects in the same entity wait for each other. The entity is read before it is written, so
// a change by another client between those requests could be lost.
type objectLocks struct {
	seed  maphash.Seed
	locks [64]chan struct{}
}

func newObjectLocks() *objectLocks {
	l := &objectLocks{seed: maphash.MakeSeed()}
	for i := range l.locks {
		l.locks[i] = make(chan struct{}, 1)
	}
	return l
}

func (l *objectLocks) lock(ctx context.Context, tenant, entityID string) (unlock func(), err error) {
	lock := l.locks[maphash.String(l.seed, tenant+" "+entityID)%uint64(len(l.locks))]
	select {
	case lock <- struct{}{}:
		return func() { <-lock }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func hasObject(fragment types.EntityFragment) (found bool) {
	fragment.ForEachAttribute(func(_, _ string, contents any) {
		_, ok := contents.(*properties.ObjectProperty)
		found = found || ok
	})

	return found
}

// prepareObjects returns an error if a property has an object that is not supported. In lists, such objects are removed.
// Null is only kept if the fragment is merged with an entity, where it removes a key from the stored object.
func prepareObjects(fragment types.EntityFragment, merge bool) (err error) {
	fragment.ForEachAttribute(func(_, name string, contents any) {
		switch property := contents.(type) {
		case *properties.ObjectProperty:
			if objectErr := checkValue(property.Val, merge); objectErr != nil {
				err = errors.NewBadRequestDataError(fmt.Sprintf("unsupported value of %s: %s", name, objectErr))
			} else if !merge {
				property.Val = mergeObjects(nil, property.Val)
			}
		case *properties.ListProperty:
			property.Val = supportedItems(property.Val)
		}
	})

	return err
}

// checkValue returns an error if there is an object with a key that has a meaning in JSON-LD, unless the object is a date
// and time. Orion-LD stores such objects, but many of them make Mintaka fail to answer with any of the history of the
// entity. Orion-LD does not store empty keys.
func checkValue(value any, merge bool) error {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			if err := checkValue(item, false); err != nil {
				return err
			}
		}
	case object:
		if _, ok := v["@value"].(string); ok && v["@type"] == "DateTime" && len(v) == 2 {
			return nil
		}

		for _, key := range slices.Sorted(maps.Keys(v)) {
			if key == "" || strings.HasPrefix(key, "@") {
				return fmt.Errorf("objects with the key %q are not supported", key)
			}
			if v[key] == ngsildNull && !merge {
				return fmt.Errorf("%s can only be used when an entity is merged", ngsildNull)
			}
			if err := checkValue(v[key], merge); err != nil {
				return err
			}
		}
	}

	return nil
}

func supportedItems(list []any) []any {
	supported := make([]any, 0, len(list))
	for _, item := range list {
		if items, ok := item.([]any); ok {
			supported = append(supported, supportedItems(items))
		} else if checkValue(item, false) == nil {
			supported = append(supported, item)
		}
	}

	return supported
}

// mergeObject makes the attribute ready to be merged with the stored attribute. It returns true if the attribute has to
// replace the stored one instead, since Orion-LD (verified with 1.5.1 and 1.14.0) does not merge these objects correctly:
//
//   - A date and time, and an object with other keys, become one object with the keys of both. After that, none of the
//     history of the entity can be read. A list with one object is stored as that object, and is merged in the same way.
//   - A change inside an object in the object is stored, but with the wrong history. A key with a dot is stored as an
//     object of its own.
//
// If the attribute replaces the stored object, its value is changed to the merged object. That is avoided when Orion-LD
// can do the merge, since a change that another client makes after the entity was read is lost, unless it is made by a
// merge in the same broker (see objectLocks). Orion-LD 1.5.1 also adds backslashes to some characters when a text is
// read, so a text would grow each time it is written back. The wrong history is better than that.
func mergeObject(attribute, stored any, addsMetadata bool) (replace bool) {
	current, currentIsObject := objectOf(stored)

	property, ok := attribute.(*properties.ObjectProperty)
	if !ok {
		change, changeIsObject := objectOf(attribute)
		if list, ok := attribute.(*properties.ListProperty); ok && len(list.Val) == 1 {
			change, changeIsObject = list.Val[0].(object)
		}
		return addsMetadata || currentIsObject && changeIsObject && !(isTyped(current) && isTyped(change))
	}

	if !currentIsObject || isTyped(current) {
		property.Val = mergeObjects(nil, property.Val)
		return addsMetadata || currentIsObject
	}

	if addsMetadata || storedWrong(current, property.Val) || changesInside(current, property.Val) && !hasBackslash(current) {
		property.Val = mergeObjects(current, property.Val)
		return true
	}

	for key, value := range property.Val {
		if _, exists := current[key].(object); exists {
			continue
		}
		if added, ok := value.(object); ok {
			property.Val[key] = mergeObjects(nil, added)
		}
	}

	return false
}

func objectOf(attribute any) (object, bool) {
	switch property := attribute.(type) {
	case *properties.ObjectProperty:
		return property.Val, true
	case *properties.DateTimeProperty:
		return object{"@type": property.Val.Type, "@value": property.Val.Value}, true
	default:
		return nil, false
	}
}

// isTyped returns true if the object is a value with a type, such as a date and time, and has no keys of its own.
func isTyped(o object) bool {
	_, ok := o["@value"]
	return ok
}

// storedWrong returns true if Orion-LD would not store the changes as they are.
func storedWrong(current, changes object) bool {
	for key, value := range changes {
		if strings.Contains(key, ".") {
			return true
		}
		before, exists := current[key].(object)
		after, ok := value.(object)
		if exists && ok && (isTyped(before) != isTyped(after) || storedWrong(before, after)) {
			return true
		}
	}

	return false
}

func changesInside(current, changes object) bool {
	for key, value := range changes {
		_, exists := current[key].(object)
		_, ok := value.(object)
		if exists && ok {
			return true
		}
	}

	return false
}

func hasBackslash(value any) bool {
	switch v := value.(type) {
	case string:
		return strings.Contains(v, `\`)
	case []any:
		return slices.ContainsFunc(v, hasBackslash)
	case object:
		for key, item := range v {
			if hasBackslash(key) || hasBackslash(item) {
				return true
			}
		}
	}

	return false
}

// mergeObjects returns the current object with the changes, as described by JSON Merge Patch (RFC 7396). A value with a
// type is replaced, since it is not an object with keys of its own.
func mergeObjects(current, changes object) object {
	merged := make(object, len(current)+len(changes))
	maps.Copy(merged, current)

	for key, value := range changes {
		if value == nil || value == ngsildNull {
			delete(merged, key)
			continue
		}
		if change, ok := value.(object); ok && !isTyped(change) {
			before, _ := merged[key].(object)
			if isTyped(before) {
				before = nil
			}
			value = mergeObjects(before, change)
		}
		merged[key] = value
	}

	return merged
}
