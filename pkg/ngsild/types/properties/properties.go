package properties

import (
	"fmt"
	"strconv"

	"github.com/diwise/context-broker/pkg/ngsild/types"
	"github.com/diwise/context-broker/pkg/ngsild/types/relationships"
)

const (
	DateCreated  string = "dateCreated"
	DateModified string = "dateModified"
	DateObserved string = "dateObserved"

	Description string = "description"
	Location    string = "location"
	Name        string = "name"
)

// NumberProperty holds a float64 Value
type NumberProperty struct {
	PropertyImpl
	Val         float64            `json:"value"`
	ObservedAt_ *string            `json:"observedAt,omitempty"`
	ObservedBy  types.Relationship `json:"observedBy,omitempty"`
	UnitCode    *string            `json:"unitCode,omitempty"`
}

func (np *NumberProperty) Type() string {
	return np.PropertyImpl.Type
}

func (np *NumberProperty) Value() any {
	return np.Val
}

func (np *NumberProperty) ObservedAt() string {
	if np.ObservedAt_ != nil {
		return *np.ObservedAt_
	}
	return ""
}

// NewNumberProperty is a convenience function for creating NumberProperty instances
func NewNumberProperty(value float64) *NumberProperty {
	return &NumberProperty{
		PropertyImpl: PropertyImpl{Type: "Property"},
		Val:          value,
	}
}

// BooleanProperty stores the values true and false
type BooleanProperty struct {
	PropertyImpl
	Val         bool               `json:"value"`
	ObservedAt_ *string            `json:"observedAt,omitempty"`
	ObservedBy  types.Relationship `json:"observedBy,omitempty"`
}

type BooleanPropertyDecoratorFunc func(bp *BooleanProperty)

func BoolObservedAt(timestamp string) BooleanPropertyDecoratorFunc {
	return func(bp *BooleanProperty) {
		bp.ObservedAt_ = &timestamp
	}
}

func BoolObservedBy(object string) BooleanPropertyDecoratorFunc {
	return func(bp *BooleanProperty) {
		bp.ObservedBy = relationships.NewSingleObjectRelationship(object)
	}
}

func (bp *BooleanProperty) Type() string {
	return bp.PropertyImpl.Type
}

func (bp *BooleanProperty) Value() any {
	return bp.Val
}

func (bp *BooleanProperty) ObservedAt() string {
	if bp.ObservedAt_ != nil {
		return *bp.ObservedAt_
	}
	return ""
}

// NewBooleanProperty accepts a value as a bool and returns a new BooleanProperty
func NewBooleanProperty(value bool) *BooleanProperty {
	return &BooleanProperty{
		PropertyImpl: PropertyImpl{Type: "Property"},
		Val:          value,
	}
}

// Property contains the mandatory Type property
type PropertyImpl struct {
	Type string `json:"type"`
}

// DateTimeProperty stores date and time values (surprise, surprise ...)
type DateTimeProperty struct {
	PropertyImpl
	Val struct {
		Type  string `json:"@type"`
		Value string `json:"@value"`
	} `json:"value"`
	ObservedAt_ *string `json:"observedAt,omitempty"` // Only set in the history of an entity
}

type NumberPropertyDecoratorFunc func(np *NumberProperty)

func ObservedAt(timestamp string) NumberPropertyDecoratorFunc {
	return func(np *NumberProperty) {
		np.ObservedAt_ = &timestamp
	}
}

func ObservedBy(object string) NumberPropertyDecoratorFunc {
	return func(np *NumberProperty) {
		np.ObservedBy = relationships.NewSingleObjectRelationship(object)
	}
}

func UnitCode(code string) NumberPropertyDecoratorFunc {
	return func(np *NumberProperty) {
		np.UnitCode = &code
	}
}

// NewDateTimeProperty creates a property from a UTC time stamp
func NewDateTimeProperty(value string) *DateTimeProperty {
	dtp := &DateTimeProperty{
		PropertyImpl: PropertyImpl{Type: "Property"},
	}

	dtp.Val.Type = "DateTime"
	dtp.Val.Value = value

	return dtp
}

func (dtp *DateTimeProperty) Type() string {
	return dtp.PropertyImpl.Type
}

func (dtp *DateTimeProperty) Value() any {
	return dtp.Val
}

func (dtp *DateTimeProperty) ObservedAt() string {
	if dtp.ObservedAt_ != nil {
		return *dtp.ObservedAt_
	}
	return ""
}

// TextProperty stores values of type text
type TextProperty struct {
	PropertyImpl
	Val         string  `json:"value"`
	ObservedAt_ *string `json:"observedAt,omitempty"`
}

type TextPropertyDecoratorFunc func(np *TextProperty)

func TxtObservedAt(timestamp string) TextPropertyDecoratorFunc {
	return func(tp *TextProperty) {
		tp.ObservedAt_ = &timestamp
	}
}

func (tp *TextProperty) Type() string {
	return tp.PropertyImpl.Type
}

func (tp *TextProperty) Value() any {
	return tp.Val
}

func (tp *TextProperty) ObservedAt() string {
	if tp.ObservedAt_ != nil {
		return *tp.ObservedAt_
	}
	return ""
}

// TextListProperty stores values of type text list
type TextListProperty struct {
	PropertyImpl
	Val         []string `json:"value"`
	ObservedAt_ *string  `json:"observedAt,omitempty"`
}

func (tlp *TextListProperty) Type() string {
	return tlp.PropertyImpl.Type
}

func (tlp *TextListProperty) Value() any {
	return tlp.Val
}

func (tlp *TextListProperty) ObservedAt() string {
	if tlp.ObservedAt_ != nil {
		return *tlp.ObservedAt_
	}
	return ""
}

// NewTextListProperty accepts a value as a string array and returns a new TextListProperty
func NewTextListProperty(value []string) *TextListProperty {
	return &TextListProperty{
		PropertyImpl: PropertyImpl{Type: "Property"},
		Val:          value,
	}
}

// ListProperty stores lists with other values than just texts
type ListProperty struct {
	PropertyImpl
	Val         []any              `json:"value"`
	ObservedAt_ *string            `json:"observedAt,omitempty"`
	ObservedBy  types.Relationship `json:"observedBy,omitempty"`
	UnitCode    *string            `json:"unitCode,omitempty"`
}

func (lp *ListProperty) Type() string {
	return lp.PropertyImpl.Type
}

func (lp *ListProperty) Value() any {
	return lp.Val
}

func (lp *ListProperty) ObservedAt() string {
	if lp.ObservedAt_ != nil {
		return *lp.ObservedAt_
	}
	return ""
}

// NewListProperty accepts a list of values that can be encoded as JSON and returns a new ListProperty
func NewListProperty(value []any) *ListProperty {
	return &ListProperty{
		PropertyImpl: PropertyImpl{Type: "Property"},
		Val:          value,
	}
}

// NewNumberPropertyFromString accepts a value as a string and returns a new NumberProperty
func NewNumberPropertyFromString(value string) *NumberProperty {
	number, _ := strconv.ParseFloat(value, 64)
	return NewNumberProperty(number)
}

// NewTextProperty accepts a value as a string and returns a new TextProperty
func NewTextProperty(value string) *TextProperty {
	return &TextProperty{
		PropertyImpl: PropertyImpl{Type: "Property"},
		Val:          value,
	}
}

func UnmarshalP(body map[string]any) (types.Property, error) {
	value, ok := body["value"]
	if !ok {
		return nil, fmt.Errorf("properties without a value attribute are not supported")
	}

	if value == nil {
		// nil values are not allowed, but can happen anyway ...
		// here we handle them by returning an empty slice of strings instead
		return NewTextListProperty([]string{}), nil
	}

	switch typedValue := value.(type) {
	case float64:
		np := NewNumberProperty(typedValue)
		// Parse property metadata
		if obsA, ok := body["observedAt"]; ok {
			if observedAt, ok := obsA.(string); ok {
				np.ObservedAt_ = &observedAt
			}
		}
		if unit, ok := body["unitCode"]; ok {
			if unitCode, ok := unit.(string); ok {
				np.UnitCode = &unitCode
			}
		}
		if obsB, ok := body["observedBy"]; ok {
			if observedBy, ok := obsB.(map[string]any); ok {
				r, err := relationships.UnmarshalR(observedBy)
				if err != nil {
					return nil, fmt.Errorf("observedBy is not a valid relationship: %w", err)
				}
				np.ObservedBy = r
			}
		}
		return np, nil
	case string:
		tp := NewTextProperty(sanitizeString(typedValue))

		if obsA, ok := body["observedAt"]; ok {
			if observedAt, ok := obsA.(string); ok {
				tp.ObservedAt_ = &observedAt
			}
		}
		return tp, nil
	case bool:
		bp := NewBooleanProperty(typedValue)

		if observedAt, ok := body["observedAt"].(string); ok {
			bp.ObservedAt_ = &observedAt
		}
		if observedBy, ok := body["observedBy"].(map[string]any); ok {
			r, err := relationships.UnmarshalR(observedBy)
			if err != nil {
				return nil, fmt.Errorf("observedBy is not a valid relationship: %w", err)
			}
			bp.ObservedBy = r
		}
		return bp, nil
	case map[string]any:
		return unmarshalPropertyObject(typedValue)
	case []any:
		return unmarshalList(typedValue, body)
	default:
		return NewTextProperty(fmt.Sprintf("support for type %T not implemented", typedValue)), nil
	}
}

func unmarshalList(list []any, body map[string]any) (types.Property, error) {
	var observedAt *string
	if timestamp, ok := body["observedAt"].(string); ok {
		observedAt = &timestamp
	}

	list = cleanList(list)
	texts := make([]string, 0, len(list))
	for _, v := range list {
		if text, ok := v.(string); ok {
			texts = append(texts, text)
		}
	}

	if len(texts) == len(list) {
		tlp := NewTextListProperty(texts)
		tlp.ObservedAt_ = observedAt
		return tlp, nil
	}

	lp := NewListProperty(list)
	lp.ObservedAt_ = observedAt

	if unitCode, ok := body["unitCode"].(string); ok {
		lp.UnitCode = &unitCode
	}
	if observedBy, ok := body["observedBy"].(map[string]any); ok {
		r, err := relationships.UnmarshalR(observedBy)
		if err != nil {
			return nil, fmt.Errorf("observedBy is not a valid relationship: %w", err)
		}
		lp.ObservedBy = r
	}

	return lp, nil
}

// cleanList removes null, which is not a value in NGSI-LD and makes Orion-LD 1.5.1 crash if it is alone in a list.
// It also removes objects that are not supported as the value of a property. Orion-LD stores a list with one item as
// that item, so the entity could not be read again.
func cleanList(list []any) []any {
	cleaned := make([]any, 0, len(list))
	for _, v := range list {
		switch typedValue := v.(type) {
		case nil:
		case string:
			cleaned = append(cleaned, sanitizeString(typedValue))
		case []any:
			cleaned = append(cleaned, cleanList(typedValue))
		case map[string]any:
			if _, err := unmarshalPropertyObject(typedValue); err == nil {
				cleaned = append(cleaned, v)
			}
		default:
			cleaned = append(cleaned, v)
		}
	}
	return cleaned
}

func sanitizeString(input string) string {
	if len(input) >= 6 {
		for runeIdx, stopIdx := 0, len(input)-6; runeIdx <= stopIdx; runeIdx++ {
			if input[runeIdx] == '\\' {
				if input[runeIdx+1] == 'u' {
					r, err := strconv.ParseInt(input[runeIdx+2:runeIdx+6], 16, 32)
					if err != nil {
						continue
					}

					return input[:runeIdx] + string(rune(r)) + sanitizeString(input[runeIdx+6:])
				}
			}
		}
	}

	return input
}

func unmarshalPropertyObject(object map[string]any) (types.Property, error) {
	objectType, ok := object["@type"]
	if !ok {
		return nil, fmt.Errorf("property objects without a @type attribute are not supported")
	}

	objectValue, ok := object["@value"]
	if !ok {
		return nil, fmt.Errorf("property objects without a @value attribute are not supported")
	}

	objectTypeStr, ok := objectType.(string)
	if !ok {
		return nil, fmt.Errorf("property object @type not convertible to string")
	}

	switch objectTypeStr {
	case "DateTime":
		dateTimeStr, ok := objectValue.(string)
		if !ok {
			return nil, fmt.Errorf("datetime property @value not convertible to string")
		}
		return NewDateTimeProperty(dateTimeStr), nil
	default:
		return nil, fmt.Errorf("property object of type %s not supported", objectTypeStr)
	}
}
