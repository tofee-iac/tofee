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

package tofu

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"text/tabwriter"

	"sigs.k8s.io/yaml"
)

type TFState struct {
	Version   int               `json:"version"`
	Resources []TFStateResource `json:"resources"`
	Outputs   Outputs           `json:"outputs"`
}

type TFStateResource struct {
	Module string `json:"module"`
	Mode   string `json:"mode"`
	Type   string `json:"type"`
	Name   string `json:"name"`

	Instances []TFStateResourceInstance `json:"instances"`
}

type TFStateResourceInstance struct {
	IndexKey json.RawMessage `json:"index_key"`
	Deposed  string          `json:"deposed"`

	raw json.RawMessage
}

func (i *TFStateResourceInstance) UnmarshalJSON(data []byte) error {
	type instance TFStateResourceInstance

	var decoded instance
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}

	*i = TFStateResourceInstance(decoded)
	i.raw = append(json.RawMessage(nil), data...)
	return nil
}

type UIOutput string

type PlanResult struct {
	Details    json.RawMessage `json:"details,omitempty"`
	Plan       []byte          `json:"plan"`
	Events     UIEvents        `json:"events"`
	HasChanges bool            `json:"hasChanges"`
}

type UIEvents []UIEvent

type UIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type UIResult struct {
	Details     json.RawMessage `json:"details,omitempty"`
	Operation   string          `json:"operation"`
	Status      string          `json:"status"`
	PlanID      string          `json:"planId,omitempty"`
	Events      UIEvents        `json:"events"`
	Error       *UIError        `json:"error,omitempty"`
	HasChanges  *bool           `json:"hasChanges,omitempty"`
	RefreshOnly bool            `json:"refreshOnly,omitempty"`
}

func (r *UIResult) renderPlain(writer io.Writer, format UIOutput) error {
	if r.Events == nil {
		r.Events = UIEvents{}
	}

	switch format {
	case OutputTable:
		if r.Error != nil {
			return r.renderFailure(writer)
		}

		switch r.Operation {
		case OperationUntaint:
			_, err := fmt.Fprintln(writer, "Resource untainted.")
			return err

		case OperationImport:
			_, err := fmt.Fprintln(writer, "Import completed.")
			return err

		case OperationStateReplaceProvider:
			_, err := fmt.Fprintln(writer, "Provider replacement completed.")
			return err

		case OperationStateMove:
			_, err := fmt.Fprintln(writer, "State move completed.")
			return err

		case OperationStatePush:
			_, err := fmt.Fprintln(writer, "State push completed.")
			return err

		case OperationStateRemove:
			_, err := fmt.Fprintln(
				writer,
				"State removal completed. Remote resources were not destroyed.",
			)
			return err
		}

		return r.renderTable(writer)

	case OutputJSON:
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		return encoder.Encode(r)

	case OutputYAML:
		data, err := yaml.Marshal(r)
		if err != nil {
			return fmt.Errorf("encode YAML output: %w", err)
		}

		_, err = writer.Write(data)
		return err

	default:
		return fmt.Errorf("unsupported output format: %q", format)
	}
}

func operationFailureLabel(operation string) string {
	label := "Operation"
	switch operation {
	case OperationPlan:
		label = "Plan"
	case OperationApply:
		label = "Apply"
	case OperationDestroy:
		label = "Destroy"
	case OperationUntaint:
		label = "Untaint"
	case OperationImport:
		label = "Import"
	case OperationStateReplaceProvider:
		label = "Provider replacement"
	case OperationStateMove:
		label = "State move"
	case OperationStatePush:
		label = "State push"
	case OperationStateRemove:
		label = "State removal"
	}

	return label
}

func (r *UIResult) renderFailure(writer io.Writer) error {
	label := operationFailureLabel(r.Operation)

	data := fmt.Appendf(nil, "%s failed.\n", label)

	hasResourceResults := slices.ContainsFunc(r.Events, func(event UIEvent) bool {
		return event.Hook != nil &&
			(event.Type == MessageApplyComplete || event.Type == MessageApplyErrored)
	})

	if (r.Operation == OperationApply || r.Operation == OperationDestroy) &&
		hasResourceResults {
		data = append(data, '\n')
		data = append(data, r.Events.resourceTable(true)...)
	}

	if r.PlanID != "" {
		data = fmt.Appendf(data, "\nPlan ID: %s\n", r.PlanID)
	}

	data = fmt.Appendf(data, "Reason: %s\n", r.Error.Message)

	return writeUITable(writer, data)
}

func (r *UIResult) renderTable(writer io.Writer) error {
	if r.HasChanges != nil && !*r.HasChanges {
		return writeUITable(writer, []byte("No changes.\n"))
	}
	if r.Operation == OperationPlan && len(r.Details) > 0 {
		return r.renderPlanDetails(writer)
	}
	if r.RefreshOnly {
		return r.renderRefreshOnlyTable(writer)
	}

	return r.renderResourceTable(writer)
}

func (r *UIResult) renderResourceTable(writer io.Writer) error {
	var summary *ChangeSummary
	var applying bool

	for _, event := range r.Events {
		if event.Type == MessageChangeSummary && event.Changes != nil {
			summary = event.Changes
		}

		if event.Type == MessageApplyComplete || event.Type == MessageApplyErrored {
			applying = true
		}
	}

	// A no-op apply may have no resource operation events.
	if summary != nil && (summary.Operation == OperationApply || summary.Operation == OperationDestroy) {
		applying = true
	}

	data := r.Events.resourceTable(applying)

	if summary != nil {
		format := "\nPlan: %d to create, %d to update, %d to destroy.\n"
		if applying {
			format = "\nApply complete! Resources: %d added, %d changed, %d destroyed.\n"
		}

		data = fmt.Appendf(data, format, summary.Add, summary.Change, summary.Remove)
	}

	data, err := r.Events.appendOutputsTable(data, applying)
	if err != nil {
		return err
	}

	if r.PlanID != "" {
		data = fmt.Appendf(data, "\nPlan ID: %s\n", r.PlanID)
	}

	return writeUITable(writer, data)
}

func (r *UIResult) renderRefreshOnlyTable(writer io.Writer) error {
	applying := r.Operation == OperationApply
	var data []byte

	if applying {
		data = []byte("Workspace state refreshed. No infrastructure resources were changed.\n")
	} else {
		for _, event := range r.Events {
			if event.Type != MessageResourceDrift || event.Change == nil {
				continue
			}

			if len(data) == 0 {
				data = []byte("RESOURCE\tOBSERVED CHANGE\n")
			}

			data = fmt.Appendf(
				data,
				"%s\t%s\n",
				event.Change.Resource.Address,
				event.Change.Action,
			)
		}

		if len(data) > 0 {
			data = append(data, '\n')
		}
		data = append(
			data,
			"Refresh-only plan: update recorded state and outputs. No infrastructure changes.\n"...,
		)
	}

	data, err := r.Events.appendOutputsTable(data, applying)
	if err != nil {
		return err
	}

	if r.PlanID != "" {
		data = fmt.Appendf(data, "\nPlan ID: %s\n", r.PlanID)
	}

	return writeUITable(writer, data)
}

func (e UIEvents) resourceTable(applying bool) []byte {
	data := []byte("RESOURCE\tCURRENT ID\tACTION\n")
	if applying {
		data = []byte("RESOURCE\tID\tACTION\tSTATUS\n")
	}

	ids := make(map[string]string)

	for _, event := range e {
		if !applying && event.Hook != nil && event.Hook.IDValue != "" {
			ids[event.Hook.Resource.Address] = event.Hook.IDValue
		}

		var change *ResourceChange
		var status string

		switch event.Type {
		case MessagePlannedChange:
			if applying {
				continue
			}
			change = event.Change

		case MessageApplyComplete, MessageApplyErrored:
			if !applying {
				continue
			}

			change = event.Hook
			status = StatusComplete
			if event.Type == MessageApplyErrored {
				status = StatusFailed
			}

		default:
			continue
		}

		if change == nil {
			continue
		}

		if applying {
			data = fmt.Appendf(data, "%s\t%s\t%s\t%s\n",
				change.Resource.Address,
				change.IDValue,
				change.Action,
				status,
			)
		} else {
			data = fmt.Appendf(data, "%s\t%s\t%s\n",
				change.Resource.Address,
				ids[change.Resource.Address],
				change.Action,
			)
		}
	}

	return data
}

type uiOutputValue struct {
	Action    string          `json:"action"`
	Sensitive bool            `json:"sensitive"`
	Value     json.RawMessage `json:"value"`
}

func (v uiOutputValue) displayValue() string {
	if v.Sensitive {
		return "(sensitive value)"
	}
	if len(v.Value) == 0 {
		return "(unknown)"
	}

	if v.Value[0] == '"' {
		var text string
		if err := json.Unmarshal(v.Value, &text); err == nil {
			return text
		}
	}

	// Numbers, booleans, null, collections and objects remain JSON.
	return string(v.Value)
}

func (e UIEvents) appendOutputsTable(data []byte, applying bool) ([]byte, error) {
	var outputs map[string]uiOutputValue

	for _, event := range e {
		if event.Type != MessageOutputs || len(event.Outputs) == 0 {
			continue
		}

		if err := json.Unmarshal(event.Outputs, &outputs); err != nil {
			return nil, fmt.Errorf("decode outputs: %w", err)
		}
	}

	if len(outputs) == 0 {
		return data, nil
	}

	names := make([]string, 0, len(outputs))
	for name := range outputs {
		names = append(names, name)
	}
	slices.Sort(names)

	if applying {
		data = append(data, "\nOUTPUT\tVALUE\n"...)
	} else {
		data = append(data, "\nOUTPUT\tACTION\tSENSITIVE\n"...)
	}

	for _, name := range names {
		output := outputs[name]

		if applying {
			data = fmt.Appendf(data, "%s\t%s\n", name, output.displayValue())
		} else {
			data = fmt.Appendf(data, "%s\t%s\t%t\n",
				name, output.Action, output.Sensitive)
		}
	}

	return data, nil
}

type UIEvent struct {
	Type       string          `json:"type"`
	Message    string          `json:"@message"`
	Change     *ResourceChange `json:"change,omitempty"`
	Hook       *ResourceChange `json:"hook,omitempty"`
	Changes    *ChangeSummary  `json:"changes,omitempty"`
	Diagnostic json.RawMessage `json:"diagnostic,omitempty"`
	Outputs    json.RawMessage `json:"outputs,omitempty"`
}

type ResourceChange struct {
	Resource ResourceAddress `json:"resource"`
	Action   string          `json:"action"`
	IDValue  string          `json:"id_value,omitempty"`
}

type ResourceAddress struct {
	Address string `json:"addr"`
}

type ChangeSummary struct {
	Add       int    `json:"add"`
	Change    int    `json:"change"`
	Remove    int    `json:"remove"`
	Operation string `json:"operation"`
}

func decodeUIEvents(reader io.Reader) (UIEvents, error) {
	decoder := json.NewDecoder(reader)
	var events UIEvents

	for {
		var event UIEvent
		if err := decoder.Decode(&event); err != nil {
			if errors.Is(err, io.EOF) {
				return events, nil
			}

			return events, fmt.Errorf("decode tofu event: %w", err)
		}

		events = append(events, event)
	}
}

func writeUITable(writer io.Writer, data []byte) error {
	table := tabwriter.NewWriter(writer, 0, 4, 2, ' ', 0)

	if _, err := table.Write(data); err != nil {
		return fmt.Errorf("write result table: %w", err)
	}

	if err := table.Flush(); err != nil {
		return fmt.Errorf("flush result table: %w", err)
	}

	return nil
}
