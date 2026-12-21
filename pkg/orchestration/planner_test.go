package orchestration

import (
	"strings"
	"testing"
)

func TestBuildPlanReportsTaskTypeNotReason(t *testing.T) {
	plan, err := BuildPlan(PlanRequest{Prompt: "fix the bug", TaskType: "coding"})
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	if plan.TaskType != "coding" {
		t.Fatalf("TaskType = %q, want %q (route reason must not leak into TaskType)", plan.TaskType, "coding")
	}
	if plan.ProviderRoute.Reason == "" {
		t.Fatal("ProviderRoute.Reason is empty, want the selected route reason")
	}
	if strings.Contains(plan.FormatPlan(), "Task Type: "+plan.ProviderRoute.Reason) {
		t.Fatal("FormatPlan prints the route reason as the task type")
	}
}

func TestBuildPlanNormalizesTaskType(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty defaults to coding", in: "", want: "coding"},
		{name: "unknown falls back to coding", in: "unknown-task", want: "coding"},
		{name: "analysis kept", in: "analysis", want: "analysis"},
		{name: "chat kept", in: "chat", want: "chat"},
		{name: "spaced uppercase analysis normalized", in: " Analysis ", want: "analysis"},
		{name: "uppercase chat normalized", in: "CHAT", want: "chat"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := BuildPlan(PlanRequest{Prompt: "hello", TaskType: tc.in})
			if err != nil {
				t.Fatalf("BuildPlan: %v", err)
			}
			if plan.TaskType != tc.want {
				t.Fatalf("TaskType = %q, want %q", plan.TaskType, tc.want)
			}
		})
	}
}

func TestBuildPlanNormalizedTaskTypeRoutesAsAnalysis(t *testing.T) {
	plan, err := BuildPlan(PlanRequest{Prompt: "analyze this", TaskType: " Analysis ", Cost: "budget"})
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	if plan.TaskType != "analysis" {
		t.Fatalf("TaskType = %q, want %q", plan.TaskType, "analysis")
	}
	if plan.ProviderRoute.Provider != "google" || plan.ProviderRoute.Cost != "budget" {
		t.Fatalf("route = %+v, want google budget analysis route", plan.ProviderRoute)
	}
	if !strings.Contains(strings.Join(plan.Steps, "\n"), "Synthesize findings") {
		t.Fatalf("steps missing synthesis step: %v", plan.Steps)
	}
}

func TestShouldIncludeRepoMapWordBoundaries(t *testing.T) {
	cases := []struct {
		prompt string
		want   bool
	}{
		{prompt: "search the codebase for the handler", want: true},
		{prompt: "list files in this repo", want: true},
		{prompt: "look in the repository", want: true},
		{prompt: "check both repositories", want: true},
		{prompt: "searching for files to refactor", want: true},
		{prompt: "write a report on my profile", want: false},
		{prompt: "research quantum computing", want: false},
		{prompt: "update my profile picture and report the results", want: false},
		{prompt: "hello there", want: false},
	}
	for _, tc := range cases {
		if got := shouldIncludeRepoMap(tc.prompt); got != tc.want {
			t.Fatalf("shouldIncludeRepoMap(%q) = %v, want %v", tc.prompt, got, tc.want)
		}
	}
}

func TestBuildPlanDoesNotIncludeRepoMapForReportPrompt(t *testing.T) {
	plan, err := BuildPlan(PlanRequest{Prompt: "write a report on my profile", TaskType: "chat"})
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	if plan.RepoMapIncluded || plan.RepoMap != "" {
		t.Fatalf("RepoMapIncluded = %v, RepoMap = %q, want no repo map", plan.RepoMapIncluded, plan.RepoMap)
	}
}

func TestBuildPlanDerivesStepsFromTaskType(t *testing.T) {
	analysis, err := BuildPlan(PlanRequest{Prompt: "analyze this", TaskType: "analysis"})
	if err != nil {
		t.Fatalf("BuildPlan analysis: %v", err)
	}
	joined := strings.Join(analysis.Steps, "\n")
	if !strings.Contains(joined, "Synthesize findings") {
		t.Fatalf("analysis steps missing synthesis step: %v", analysis.Steps)
	}

	coding, err := BuildPlan(PlanRequest{Prompt: "change code", TaskType: "coding"})
	if err != nil {
		t.Fatalf("BuildPlan coding: %v", err)
	}
	joined = strings.Join(coding.Steps, "\n")
	if !strings.Contains(joined, "Apply or propose the required code changes") {
		t.Fatalf("coding steps missing change step: %v", coding.Steps)
	}
}
