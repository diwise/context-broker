package ngsild

import (
	"encoding/json"
	"time"

	"github.com/diwise/context-broker/pkg/ngsild/types"
)

type CreateEntityResult struct {
	location string
}

func NewCreateEntityResult(location string) *CreateEntityResult {
	return &CreateEntityResult{
		location: location,
	}
}

func (r CreateEntityResult) Location() string {
	return r.location
}

type RetrieveTemporalEvolutionOfEntityResult struct {
	Found         types.EntityTemporal
	ContentRange  *ContentRange
	PartialResult bool
}

type ContentRange struct {
	StartTime *time.Time
	EndTime   *time.Time
}

func NewRetrieveTemporalEvolutionOfEntityResult(entity types.EntityTemporal) *RetrieveTemporalEvolutionOfEntityResult {
	return &RetrieveTemporalEvolutionOfEntityResult{
		Found:        entity,
		ContentRange: nil,
	}
}

type QueryEntitiesResult struct {
	Found         chan (types.Entity)
	TotalCount    int64
	Count         int
	Offset        int
	Limit         int
	PartialResult bool
}

func NewQueryEntitiesResult() *QueryEntitiesResult {
	qer := &QueryEntitiesResult{
		Found:         make(chan types.Entity),
		TotalCount:    -1,
		Count:         0,
		Offset:        0,
		Limit:         20, // default value
		PartialResult: false,
	}
	return qer
}

type QueryTemporalEntitiesResult struct {
	Found      chan (types.EntityTemporal)
	TotalCount int64
}

func NewQueryTemporalEntitiesResult() *QueryTemporalEntitiesResult {
	qer := &QueryTemporalEntitiesResult{
		Found:      make(chan types.EntityTemporal),
		TotalCount: -1,
	}
	return qer
}

type MergeEntityResult struct {
}

func NewMergeEntityResult(body []byte) (*MergeEntityResult, error) {
	mer := &MergeEntityResult{}
	return mer, nil
}

type UpdateEntityAttributesResult struct {
	Updated    []string `json:"updated"`
	NotUpdated []struct {
		AttributeName string `json:"attributeName"`
		Reason        string `json:"reason"`
	} `json:"notUpdated"`
}

func (uear *UpdateEntityAttributesResult) Bytes() []byte {
	b, _ := json.Marshal(uear)
	return b
}

func (uear *UpdateEntityAttributesResult) IsMultiStatus() bool {
	return len(uear.NotUpdated) > 0
}

func NewUpdateEntityAttributesResult(body []byte) (*UpdateEntityAttributesResult, error) {
	uear := &UpdateEntityAttributesResult{}
	if len(body) == 0 {
		return uear, nil
	}

	contents := struct {
		Updated    []string `json:"updated"`
		NotUpdated []struct {
			AttributeName string `json:"attributeName"`
			Reason        string `json:"reason"`

			// Orion-LD groups the attributes by reason instead
			Attributes []string `json:"attributes"`
			Title      string   `json:"title"`
			Detail     string   `json:"detail"`
		} `json:"notUpdated"`
	}{}

	err := json.Unmarshal(body, &contents)
	if err != nil {
		return nil, err
	}

	uear.Updated = contents.Updated

	for _, nu := range contents.NotUpdated {
		names, reason := nu.Attributes, nu.Reason
		if len(names) == 0 {
			names = []string{nu.AttributeName}
		}
		if reason == "" {
			reason = nu.Title
			if nu.Detail != "" {
				reason += ": " + nu.Detail
			}
		}

		for _, name := range names {
			uear.NotUpdated = append(uear.NotUpdated, struct {
				AttributeName string `json:"attributeName"`
				Reason        string `json:"reason"`
			}{name, reason})
		}
	}

	return uear, nil
}

type DeleteEntityResult struct {
}

func NewDeleteEntityResult() *DeleteEntityResult {
	del := &DeleteEntityResult{}
	return del
}
