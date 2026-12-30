package server

// 019c: the run's shared threat model, as three tools.
//
// The rules live in agent/threat_model_tools.go and agent/target_key.go; this
// file is the thin tool surface over them: resolve the run, normalise the target
// key, call the store, render. Keeping the decisions in agent/ is what lets them
// be tested without a server, and it is why nothing here decides what a model
// must contain.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/db"
)

// threatModelTargetKey resolves the run and the target key for a threat-model
// tool call. Both tools and the spawn gate use the same normalisation, so a
// model saved as "ACME.example" is found by a hunter spawned with "acme.example".
func (s *Server) threatModelTargetKey(ctx context.Context, raw string) (int64, string, error) {
	ri := agent.RunInfoFrom(ctx)
	if ri.TaskID <= 0 {
		return 0, "", fmt.Errorf("threat model tools require a task run")
	}
	root := s.workspaceRootFor(strconv.FormatInt(ri.TaskID, 10)).Path
	key, err := agent.NormaliseTargetKey(raw, root)
	if err != nil {
		return 0, "", err
	}
	return ri.TaskID, key, nil
}

func (s *Server) toolGetThreatModel() actool.CoreTool {
	return wrTool("get_threat_model",
		"Read the run's shared threat model for a target: the body, every amendment and how many are still unfolded. A target with no model comes back as a named not_found - this tool never creates one; use save_threat_model for that.",
		objSchema(map[string]any{
			"target": strParam("the target the model is about: a host, a URL, or a path inside the workspace"),
		}, "target"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Target string `json:"target"`
			}
			_ = json.Unmarshal(in, &a)
			taskID, key, err := s.threatModelTargetKey(ctx, a.Target)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			model, err := s.m.pg.GetThreatModel(ctx, taskID, key)
			if errors.Is(err, db.ErrThreatModelNotFound) {
				model = nil
			} else if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			var amendments []*db.ThreatModelAmendment
			if model != nil {
				if amendments, err = s.m.pg.ListAmendments(ctx, model.ID); err != nil {
					return actool.Errorf(err.Error()), nil
				}
			}
			view, err := agent.BuildThreatModelView(model, amendments, key)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return actool.Text(agent.RenderThreatModelText(view)), nil
		})
}

func (s *Server) toolSaveThreatModel() actool.CoreTool {
	return wrTool("save_threat_model",
		"Write the run's shared threat model for a target: the full Markdown body, replacing any previous body. It must carry these H2 sections: "+joinSections()+". The refusal names the sections that are missing. Amendments already recorded are kept; only an explicit fold clears them.",
		objSchema(map[string]any{
			"target":  strParam("the target the model is about: a host, a URL, or a path inside the workspace"),
			"content": strParam("the full model body in Markdown, with the required H2 sections"),
			"mode":    strParam("optional scan mode this model was written for (quick/standard/deep/diff); omit to leave it unset"),
		}, "target", "content"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Target  string `json:"target"`
				Content string `json:"content"`
				Mode    string `json:"mode"`
			}
			_ = json.Unmarshal(in, &a)
			taskID, key, err := s.threatModelTargetKey(ctx, a.Target)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if err := agent.ValidateThreatModelBody(a.Content); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			mode := ""
			if a.Mode != "" {
				parsed, err := agent.ParseScanMode(a.Mode)
				if err != nil {
					return actool.Errorf(err.Error()), nil
				}
				mode = string(parsed)
			}
			model, err := s.m.pg.SaveThreatModel(ctx, db.ThreatModel{TaskID: taskID, TargetKey: key, Body: a.Content, Mode: mode})
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return actool.Text(fmt.Sprintf("threat model saved for %q (id %d, mode %s). Amendments recorded before this save are still attached; fold them before finish_scan.", model.TargetKey, model.ID, orUnset(model.Mode))), nil
		})
}

func (s *Server) toolAmendThreatModel() actool.CoreTool {
	return wrTool("amend_threat_model",
		"Append an attributed addendum to the run's shared threat model: a boundary, asset or surface you discovered that the model does not cover. The original body is never changed, and the addendum carries your agent id. The root folds or accepts amendments before finish_scan.",
		objSchema(map[string]any{
			"target":   strParam("the target whose model you are amending"),
			"addendum": strParam("what the model does not cover: one boundary, asset or surface, and why it matters"),
		}, "target", "addendum"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Target   string `json:"target"`
				Addendum string `json:"addendum"`
			}
			_ = json.Unmarshal(in, &a)
			taskID, key, err := s.threatModelTargetKey(ctx, a.Target)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			model, err := s.m.pg.GetThreatModel(ctx, taskID, key)
			if errors.Is(err, db.ErrThreatModelNotFound) {
				model = nil
			} else if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			// The addendum is attributed to the calling agent vertex, which is what
			// the fold and the finish gate name when they ask who added it.
			agentID := ""
			if node, _, err := s.callerSquadNode(ctx); err == nil && node != nil {
				agentID = node.ID
			}
			amendment, err := agent.AmendThreatModel(ctx, s.m.pg, model, agentID, a.Addendum, key)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return actool.Text(fmt.Sprintf("amendment %d recorded on the model for %q by %s; it is unfolded until the root folds or accepts it", amendment.ID, key, amendment.AgentID)), nil
		})
}

// joinSections names the required sections in the tool description, from the one
// list the validator uses.
func joinSections() string {
	out := ""
	for i, s := range agent.RequiredThreatModelSections {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

func orUnset(s string) string {
	if s == "" {
		return "(unset)"
	}
	return s
}
