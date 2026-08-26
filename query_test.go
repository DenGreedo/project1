package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestResolveSortField(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{"empty defaults to created_at", "", "created_at"},
		{"unknown field defaults to created_at", "'; DROP TABLE tasks; --", "created_at"},
		{"allowed field is kept as-is", "priority", "priority"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveSortField(tc.input)
			if got != tc.want {
				t.Errorf("resolveSortField(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestResolveSortOrder(t *testing.T) {
	cases := []struct{ input, want string }{
		{"", "DESC"},
		{"asc", "ASC"},
		{"ASC", "ASC"},
		{"sideways", "DESC"},
	}
	for _, tc := range cases {
		got := resolveSortOrder(tc.input)
		if got != tc.want {
			t.Errorf("resolveSortOrder(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestResolveLimit(t *testing.T) {
	cases := []struct {
		input string
		want  int
	}{
		{"", 10},
		{"25", 25},
		{"0", 10},
		{"-5", 10},
		{"1000", 10},
		{"100", 100},
	}
	for _, tc := range cases {
		got := resolveLimit(tc.input)
		if got != tc.want {
			t.Errorf("resolveLimit(%q) = %d, want %d", tc.input, got, tc.want)
		}
	}
}

func TestResolveOffset(t *testing.T) {
	cases := []struct {
		input string
		want  int
	}{
		{"", 0},
		{"5", 5},
		{"-1", 0},
	}
	for _, tc := range cases {
		got := resolveOffset(tc.input)
		if got != tc.want {
			t.Errorf("resolveOffset(%q) = %d, want %d", tc.input, got, tc.want)
		}
	}
}

func TestBuildTasksQuery_NoFilters(t *testing.T) {
	query, args := buildTasksQuery(map[string]string{})
	if len(args) != 0 {
		t.Errorf("expected no args, got %v", args)
	}
	if !strings.Contains(query, "LIMIT 10 OFFSET 0") {
		t.Errorf("expected default LIMIT/OFFSET, got query: %s", query)
	}
}

func TestBuildTaskFilters_NoFilters(t *testing.T) {
	where, args := buildTaskFilters(map[string]string{})
	if where != "" {
		t.Errorf("expected empty WHERE fragment when no filters given, got %q", where)
	}
	if len(args) != 0 {
		t.Errorf("expected no args, got %v", args)
	}
}

func TestBuildTasksQuery_WithFilters(t *testing.T) {
	filters := map[string]string{
		"status":   "done",
		"priority": "high",
		"tag":      "urgent",
		"search":   "invoice",
		"sort_by":  "title",
		"order":    "asc",
		"limit":    "5",
		"offset":   "10",
	}
	query, args := buildTasksQuery(filters)

	wantArgs := []interface{}{"done", "high", "urgent", "%invoice%", "%invoice%"}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Errorf("args = %v, want %v", args, wantArgs)
	}
	if !strings.Contains(query, "t.status = $1") {
		t.Error("expected status condition with correct placeholder")
	}
	if !strings.Contains(query, "ORDER BY title ASC") {
		t.Errorf("expected ORDER BY title ASC, got: %s", query)
	}
	if !strings.Contains(query, "LIMIT 5 OFFSET 10") {
		t.Errorf("expected LIMIT 5 OFFSET 10, got: %s", query)
	}
}

func TestBuildTasksQuery_RejectsInvalidSortField(t *testing.T) {
	query, _ := buildTasksQuery(map[string]string{"sort_by": "1; DROP TABLE tasks;"})
	if strings.Contains(query, "DROP TABLE") {
		t.Fatal("buildTasksQuery must never let an unvalidated sort field reach the query")
	}
	if !strings.Contains(query, "ORDER BY created_at") {
		t.Errorf("expected fallback to created_at, got: %s", query)
	}
}

func TestBuildTasksCountQuery_MatchesFilters(t *testing.T) {
	query, args := buildTasksCountQuery(map[string]string{"status": "done"})
	if !strings.Contains(query, "COUNT(DISTINCT t.id)") {
		t.Errorf("expected a COUNT query, got: %s", query)
	}
	if !strings.Contains(query, "t.status = $1") {
		t.Errorf("expected the same status filter as the list query, got: %s", query)
	}
	if len(args) != 1 || args[0] != "done" {
		t.Errorf("args = %v, want [done]", args)
	}
}
