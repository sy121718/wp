package assignment

import (
	"reflect"
	"testing"
)

func TestNormalizeSubjectsDedupesAndValidates(t *testing.T) {
	t.Parallel()
	in := []Subject{
		{Type: SubjectAdmin, Key: "7"},
		{Type: SubjectAdmin, Key: "7"},
		{Type: SubjectAdmin, Key: "abc"},
		{Type: SubjectAdmin, Key: "0"},
		{Type: SubjectRole, Key: " editor "},
		{Type: SubjectRole, Key: ""},
		{Type: "team", Key: "ops"},
	}
	got := normalizeSubjects(in)
	want := []Subject{
		{Type: SubjectAdmin, Key: "7"},
		{Type: SubjectRole, Key: "editor"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizeSubjects = %+v, want %+v", got, want)
	}
}

func TestSubjectConditionGroupsAdminAndRoles(t *testing.T) {
	t.Parallel()
	cond, args := subjectCondition(7, []string{" editor ", "", "viewer"})
	wantCond := "(subject_type = ? AND subject_key = ?) OR (subject_type = ? AND subject_key IN ?)"
	if cond != wantCond {
		t.Fatalf("condition = %q, want %q", cond, wantCond)
	}
	if len(args) != 4 || args[0] != SubjectAdmin || args[1] != "7" || args[2] != SubjectRole {
		t.Fatalf("args = %#v", args)
	}
	roles, ok := args[3].([]string)
	if !ok || !reflect.DeepEqual(roles, []string{"editor", "viewer"}) {
		t.Fatalf("role args = %#v", args[3])
	}
}

func TestSubjectConditionEmptyWhenNoSubject(t *testing.T) {
	t.Parallel()
	cond, args := subjectCondition(0, nil)
	if cond != "" || len(args) != 0 {
		t.Fatalf("no subject should produce empty condition, got %q %#v", cond, args)
	}
}

func TestAdminSubjectRejectsZero(t *testing.T) {
	t.Parallel()
	if _, ok := AdminSubject(0); ok {
		t.Fatal("admin id 0 must not be a subject")
	}
	sub, ok := AdminSubject(9)
	if !ok || sub.Type != SubjectAdmin || sub.Key != "9" {
		t.Fatalf("AdminSubject(9) = %+v ok=%v", sub, ok)
	}
}
