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

package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/tofee-iac/tofee/pkg/tofee"
	"github.com/tofee-iac/tofee/pkg/workflows"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
)

type ErrorResponse struct {
	StatusCode int    `json:"statusCode"`
	Message    string `json:"message"`
	Error      error  `json:"-"`
}

func (e *ErrorResponse) Response(w http.ResponseWriter) {
	if e.Error != nil {
		log.Error().Err(e.Error).Msg(e.Message)
	}

	if e.StatusCode == 0 {
		e.StatusCode = http.StatusInternalServerError
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(e.StatusCode)

	if err := json.NewEncoder(w).Encode(e); err != nil {
		log.Error().Err(err).Msg("Failed to write error response")
	}
}

type StateBackend struct {
	Address string
	Errors  <-chan error

	server         *http.Server
	temporalClient client.Client
}

func NewStateBackend(ctx context.Context, temporalClient client.Client, port int) (*StateBackend, error) {
	mux := http.NewServeMux()

	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, fmt.Errorf("error listening for state requests: %w", err)
	}

	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)

	s := &StateBackend{
		Address:        "http://" + listener.Addr().String(),
		Errors:         errCh,
		server:         server,
		temporalClient: temporalClient,
	}

	mux.HandleFunc("GET /state/{workspace}", s.readState)
	mux.HandleFunc("POST /state/{workspace}", s.writeState)
	mux.HandleFunc("DELETE /state/{workspace}", s.deleteState)
	mux.HandleFunc("LOCK /state/{workspace}", s.lockState)
	mux.HandleFunc("UNLOCK /state/{workspace}", s.unlockState)

	go func() {
		defer close(errCh)

		if err := server.Serve(listener); err != nil &&
			!errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("serve state backend: %w", err)
		}
	}()

	return s, nil
}

func (s *StateBackend) Shutdown(ctx context.Context) error {
	return s.server.Shutdown(ctx)
}

func (s *StateBackend) deleteState(w http.ResponseWriter, r *http.Request) {
	workspace := r.PathValue("workspace")
	workflowID := tofee.GetWorkflowIDFromWorkspaceName(workspace)

	handler, err := s.temporalClient.UpdateWorkflow(
		r.Context(),
		client.UpdateWorkflowOptions{
			WorkflowID:   workflowID,
			UpdateName:   workflows.StackWorkflowDeleteStateUpdate,
			WaitForStage: client.WorkflowUpdateStageAccepted,
		},
	)
	if err != nil {
		if _, ok := errors.AsType[*serviceerror.NotFound](err); ok {
			w.WriteHeader(http.StatusOK)
			return
		}

		(&ErrorResponse{
			StatusCode: http.StatusInternalServerError,
			Message:    "Cannot delete state",
			Error:      err,
		}).Response(w)
		return
	}

	var deleted bool
	if err := handler.Get(r.Context(), &deleted); err != nil {
		(&ErrorResponse{
			StatusCode: http.StatusInternalServerError,
			Message:    "Error deleting state",
			Error:      err,
		}).Response(w)
		return
	}

	if !deleted {
		(&ErrorResponse{
			StatusCode: http.StatusConflict,
			Message:    "Cannot delete state while a lock is held",
		}).Response(w)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (s *StateBackend) lockState(w http.ResponseWriter, r *http.Request) {
	workspace := r.PathValue("workspace")
	workflowID := tofee.GetWorkflowIDFromWorkspaceName(workspace)

	defer func() {
		if err := r.Body.Close(); err != nil {
			log.Warn().Err(err).Msg("Error cleaning up body close")
		}
	}()

	lockInfo, err := io.ReadAll(r.Body)
	if err != nil {
		(&ErrorResponse{
			StatusCode: http.StatusBadRequest,
			Message:    "Cannot read lock information",
			Error:      err,
		}).Response(w)
		return
	}

	var request workflows.LockRequest
	if err := json.Unmarshal(lockInfo, &request); err != nil {
		(&ErrorResponse{
			StatusCode: http.StatusBadRequest,
			Message:    "Invalid lock information",
			Error:      err,
		}).Response(w)
		return
	}

	if request.ID == "" {
		(&ErrorResponse{
			StatusCode: http.StatusBadRequest,
			Message:    "Lock ID is required",
		}).Response(w)
		return
	}

	handler, err := s.temporalClient.UpdateWorkflow(
		r.Context(),
		client.UpdateWorkflowOptions{
			WorkflowID:   workflowID,
			UpdateName:   workflows.StackWorkflowLockStateUpdate,
			WaitForStage: client.WorkflowUpdateStageCompleted,
			Args:         []any{request},
		},
	)
	if err != nil {
		if _, ok := errors.AsType[*serviceerror.NotFound](err); ok {
			(&ErrorResponse{
				StatusCode: http.StatusNotFound,
				Message:    ErrWorkspaceNotFound,
			}).Response(w)
			return
		}

		(&ErrorResponse{
			StatusCode: http.StatusInternalServerError,
			Message:    "Cannot acquire state lock",
			Error:      err,
		}).Response(w)
		return
	}

	var result workflows.LockResult
	if err := handler.Get(r.Context(), &result); err != nil {
		(&ErrorResponse{
			StatusCode: http.StatusInternalServerError,
			Message:    "Error acquiring state lock",
			Error:      err,
		}).Response(w)
		return
	}

	if result.Acquired {
		w.WriteHeader(http.StatusOK)
		return
	}

	if result.ExistingLock == nil || result.ExistingLock.ID == "" {
		(&ErrorResponse{
			StatusCode: http.StatusInternalServerError,
			Message:    "Missing or invalid existing lock information",
		}).Response(w)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusLocked)

	if err := json.NewEncoder(w).Encode(result.ExistingLock); err != nil {
		log.Error().
			Err(err).
			Str("workspace", workspace).
			Msg("Failed to write lock conflict response")
	}
}

func (s *StateBackend) readState(w http.ResponseWriter, r *http.Request) {
	workspace := r.PathValue("workspace")
	workflowID := tofee.GetWorkflowIDFromWorkspaceName(workspace)

	response, err := s.temporalClient.QueryWorkflowWithOptions(r.Context(), &client.QueryWorkflowWithOptionsRequest{
		WorkflowID:           workflowID,
		QueryType:            workflows.StackWorkflowReadStateQuery,
		QueryRejectCondition: enums.QUERY_REJECT_CONDITION_NOT_OPEN,
	})
	if err != nil {
		if _, ok := errors.AsType[*serviceerror.NotFound](err); ok {
			(&ErrorResponse{
				StatusCode: http.StatusNotFound,
				Message:    "State not found",
			}).Response(w)
			return
		}

		(&ErrorResponse{
			StatusCode: http.StatusInternalServerError,
			Message:    "Error querying state",
			Error:      err,
		}).Response(w)
		return
	}
	if rejected := response.QueryRejected; rejected != nil {
		(&ErrorResponse{
			StatusCode: http.StatusNotFound,
			Message: fmt.Sprintf(
				"Workspace workflow is not running: %s",
				rejected.GetStatus(),
			),
		}).Response(w)
		return
	}

	handler := response.QueryResult

	var state []byte
	if err := handler.Get(&state); err != nil {
		(&ErrorResponse{
			StatusCode: http.StatusInternalServerError,
			Message:    "Error decoding state",
			Error:      err,
		}).Response(w)
		return
	}

	if len(state) == 0 {
		(&ErrorResponse{
			StatusCode: http.StatusNotFound,
			Message:    "State is empty",
		}).Response(w)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	if _, err := w.Write(state); err != nil {
		log.Error().
			Err(err).
			Str("workspace", workspace).
			Msg("Failed to write state response")
	}
}

func (s *StateBackend) unlockState(w http.ResponseWriter, r *http.Request) {
	workspace := r.PathValue("workspace")
	workflowID := tofee.GetWorkflowIDFromWorkspaceName(workspace)

	defer func() {
		if err := r.Body.Close(); err != nil {
			log.Warn().Err(err).Msg("Error cleaning up body close")
		}
	}()

	lockInfo, err := io.ReadAll(r.Body)
	if err != nil {
		(&ErrorResponse{
			StatusCode: http.StatusBadRequest,
			Message:    "Cannot read lock information",
			Error:      err,
		}).Response(w)
		return
	}

	var request workflows.LockRequest
	if err := json.Unmarshal(lockInfo, &request); err != nil {
		(&ErrorResponse{
			StatusCode: http.StatusBadRequest,
			Message:    "Invalid lock information",
			Error:      err,
		}).Response(w)
		return
	}

	if request.ID == "" {
		(&ErrorResponse{
			StatusCode: http.StatusBadRequest,
			Message:    "Lock ID is required",
		}).Response(w)
		return
	}

	handler, err := s.temporalClient.UpdateWorkflow(
		r.Context(),
		client.UpdateWorkflowOptions{
			WorkflowID:   workflowID,
			UpdateName:   workflows.StackWorkflowUnlockStateUpdate,
			WaitForStage: client.WorkflowUpdateStageCompleted,
			Args:         []any{request},
		},
	)
	if err != nil {
		if _, ok := errors.AsType[*serviceerror.NotFound](err); ok {
			(&ErrorResponse{
				StatusCode: http.StatusNotFound,
				Message:    ErrWorkspaceNotFound,
			}).Response(w)
			return
		}

		(&ErrorResponse{
			StatusCode: http.StatusInternalServerError,
			Message:    "Cannot release state lock",
			Error:      err,
		}).Response(w)
		return
	}

	var result workflows.UnlockResult
	if err := handler.Get(r.Context(), &result); err != nil {
		(&ErrorResponse{
			StatusCode: http.StatusInternalServerError,
			Message:    "Error releasing state lock",
			Error:      err,
		}).Response(w)
		return
	}

	if !result.Released {
		(&ErrorResponse{
			StatusCode: http.StatusConflict,
			Message:    "Lock ID does not match the current state lock",
		}).Response(w)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (s *StateBackend) writeState(w http.ResponseWriter, r *http.Request) {
	workspace := r.PathValue("workspace")
	workflowID := tofee.GetWorkflowIDFromWorkspaceName(workspace)
	lockID := r.URL.Query().Get("ID")

	defer func() {
		if err := r.Body.Close(); err != nil {
			log.Warn().Err(err).Msg("Error cleaning up body close")
		}
	}()

	state, err := io.ReadAll(r.Body)
	if err != nil {
		(&ErrorResponse{
			StatusCode: http.StatusBadRequest,
			Message:    "Cannot read state",
			Error:      err,
		}).Response(w)
		return
	}

	if len(state) == 0 {
		(&ErrorResponse{
			StatusCode: http.StatusBadRequest,
			Message:    "State must not be empty",
		}).Response(w)
		return
	}

	handler, err := s.temporalClient.UpdateWorkflow(
		r.Context(),
		client.UpdateWorkflowOptions{
			WorkflowID:   workflowID,
			UpdateName:   workflows.StackWorkflowWriteStateUpdate,
			WaitForStage: client.WorkflowUpdateStageAccepted,
			Args:         []any{state, lockID},
		},
	)
	if err != nil {
		if _, ok := errors.AsType[*serviceerror.NotFound](err); ok {
			(&ErrorResponse{
				StatusCode: http.StatusNotFound,
				Message:    ErrWorkspaceNotFound,
			}).Response(w)
			return
		}

		(&ErrorResponse{
			StatusCode: http.StatusInternalServerError,
			Message:    "Cannot write state",
			Error:      err,
		}).Response(w)
		return
	}

	var written bool
	if err := handler.Get(r.Context(), &written); err != nil {
		if _, ok := errors.AsType[*serviceerror.NotFound](err); ok {
			(&ErrorResponse{
				StatusCode: http.StatusNotFound,
				Message:    "Workspace or state update not found",
			}).Response(w)
			return
		}

		(&ErrorResponse{
			StatusCode: http.StatusInternalServerError,
			Message:    "Error persisting state",
			Error:      err,
		}).Response(w)
		return
	}

	if !written {
		(&ErrorResponse{
			StatusCode: http.StatusConflict,
			Message:    "State write rejected: lock is missing or does not match",
		}).Response(w)
		return
	}

	w.WriteHeader(http.StatusOK)
}
