/*
 * Copyright 2026 Tofee authors <https://github.com/tofee-iac/tofee/graphs/contributors>
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package tofee

import (
	"context"
	"uuid"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/operatorservice/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

type AttributeName string

func (a AttributeName) String() string {
	return string(a)
}

type saMap map[AttributeName]enums.IndexedValueType

type Phase string

func (p Phase) String() string {
	return string(p)
}

const (
	PhaseApplying Phase = "applying"
	PhaseClosed   Phase = "closed"
	PhaseDeleting Phase = "deleting"
	PhaseIdle     Phase = "idle"
	PhasePlanning Phase = "planning"
	PhaseReady    Phase = "ready"
)

const (
	SA_HAS_CHANGES    AttributeName = "TofeeHasChanges"    // Drift mode has changes
	SA_HAS_RESOURCES  AttributeName = "TofeeHasResources"  // Records resources are present
	SA_PHASE          AttributeName = "TofeePhase"         // The phase we're in
	SA_PLAN_MODE      AttributeName = "TofeePlanMode"      // The plan mode
	SA_PLAN_WORKSPACE AttributeName = "TofeePlanWorkspace" // The plan's workspace name
	SA_REVISION_ID    AttributeName = "TofeeRevisionID"    // The current revision ID
)

var searchAttributes saMap = saMap{
	SA_HAS_CHANGES:    enums.INDEXED_VALUE_TYPE_BOOL,
	SA_HAS_RESOURCES:  enums.INDEXED_VALUE_TYPE_BOOL,
	SA_PHASE:          enums.INDEXED_VALUE_TYPE_KEYWORD,
	SA_PLAN_MODE:      enums.INDEXED_VALUE_TYPE_KEYWORD,
	SA_PLAN_WORKSPACE: enums.INDEXED_VALUE_TYPE_KEYWORD,
	SA_REVISION_ID:    enums.INDEXED_VALUE_TYPE_KEYWORD,
}

func EnsureSearchAttributes(ctx context.Context, c client.Client, namespace string) error {
	m := make(map[string]enums.IndexedValueType)
	for k, v := range searchAttributes {
		m[k.String()] = v
	}

	_, err := c.OperatorService().AddSearchAttributes(ctx, &operatorservice.AddSearchAttributesRequest{
		Namespace:        namespace,
		SearchAttributes: m,
	})

	return err
}

func PlanSearchAttributes(planMode, revisionID, workspaceName string) temporal.SearchAttributes {
	return temporal.NewSearchAttributes(
		temporal.NewSearchAttributeKeyKeyword(SA_PLAN_MODE.String()).
			ValueSet(planMode),
		temporal.NewSearchAttributeKeyKeyword(SA_REVISION_ID.String()).
			ValueSet(revisionID),
		temporal.NewSearchAttributeKeyKeyword(SA_PHASE.String()).
			ValueSet(PhasePlanning.String()),
		temporal.NewSearchAttributeKeyKeyword(SA_PLAN_WORKSPACE.String()).
			ValueSet(workspaceName),
	)
}

func UpdatePhase(ctx workflow.Context, phase Phase) error {
	return updateKeyword(ctx, SA_PHASE, phase.String())
}

func UpdateWorkspaceSearchAttributes(
	ctx workflow.Context,
	revisionID *uuid.UUID,
	hasResources bool,
	phase Phase,
) error {
	return workflow.UpsertTypedSearchAttributes(
		ctx,
		temporal.NewSearchAttributeKeyKeyword(SA_REVISION_ID.String()).
			ValueSet(revisionID.String()),
		temporal.NewSearchAttributeKeyBool(SA_HAS_RESOURCES.String()).
			ValueSet(hasResources),
		temporal.NewSearchAttributeKeyKeyword(SA_PHASE.String()).
			ValueSet(phase.String()),
	)
}

func updateKeyword(ctx workflow.Context, key AttributeName, value string) error {
	s := temporal.NewSearchAttributeKeyKeyword(key.String())

	var fn temporal.SearchAttributeUpdate
	if value == "" {
		fn = s.ValueUnset()
	} else {
		fn = s.ValueSet(value)
	}

	return workflow.UpsertTypedSearchAttributes(ctx, fn)
}
