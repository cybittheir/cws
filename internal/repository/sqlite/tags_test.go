package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"corporate-workspace/internal/repository"
)

func TestTagLifecycleAndAssignments(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })

	topID, err := s.CreateTag(ctx, 1, 1, "  Топ   менеджеры ")
	if err != nil {
		t.Fatal(err)
	}
	otherID, err := s.CreateTag(ctx, 1, 1, "Руководство")
	if err != nil {
		t.Fatal(err)
	}

	if _, err = s.CreateTag(ctx, 1, 1, "топ менеджеры"); !errors.Is(err, repository.ErrTagNameTaken) {
		t.Fatalf("case-insensitive duplicate: got %v", err)
	}
	if _, err = s.CreateTag(ctx, 1, 1, "   "); !errors.Is(err, repository.ErrTagNameInvalid) {
		t.Fatalf("empty tag name: got %v", err)
	}
	if _, err = s.CreateTag(ctx, 1, 2, "Топ менеджеры"); err != nil {
		t.Fatalf("same tag name in another company: %v", err)
	}

	tags, err := s.Tags(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 {
		t.Fatalf("tags = %+v, want 2", tags)
	}
	if tags[0].Name != "Руководство" || tags[1].Name != "Топ менеджеры" {
		t.Fatalf("tags must be sorted by name: %+v", tags)
	}

	if err = s.SetEmployeeTags(ctx, 1, 1, 2, []int{topID, otherID, topID}); err != nil {
		t.Fatal(err)
	}

	employeeTags, err := s.EmployeeTags(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(employeeTags) != 2 {
		t.Fatalf("employee tags = %+v, want 2", employeeTags)
	}

	byEmployee, err := s.EmployeeTagsByCompany(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(byEmployee[2]) != 2 || len(byEmployee[1]) != 0 {
		t.Fatalf("employee tag map = %+v", byEmployee)
	}

	tags, err = s.Tags(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range tags {
		if tag.Employees != 1 {
			t.Fatalf("tag %q employees = %d, want 1", tag.Name, tag.Employees)
		}
	}

	if err = s.SetEmployeeTags(ctx, 1, 1, 2, []int{otherID}); err != nil {
		t.Fatal(err)
	}
	employeeTags, err = s.EmployeeTags(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(employeeTags) != 1 || employeeTags[0].ID != otherID {
		t.Fatalf("replaced employee tags = %+v, want [%d]", employeeTags, otherID)
	}

	foreignTagID, err := s.CreateTag(ctx, 1, 2, "Чужой тег")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetEmployeeTags(ctx, 1, 1, 2, []int{foreignTagID}); !errors.Is(err, repository.ErrTagNotFound) {
		t.Fatalf("foreign tag assignment: got %v", err)
	}
	if err = s.SetEmployeeTags(ctx, 1, 1, 9999, nil); !errors.Is(err, repository.ErrEmployeeNotFound) {
		t.Fatalf("unknown employee assignment: got %v", err)
	}

	if err = s.RenameTag(ctx, 1, 1, topID, "ТОП"); err != nil {
		t.Fatal(err)
	}
	if err = s.RenameTag(ctx, 1, 1, topID, "руководство"); !errors.Is(err, repository.ErrTagNameTaken) {
		t.Fatalf("rename to existing tag: got %v", err)
	}
	if err = s.RenameTag(ctx, 1, 2, topID, "Чужое имя"); !errors.Is(err, repository.ErrTagNotFound) {
		t.Fatalf("foreign company rename: got %v", err)
	}

	if err = s.SetEmployeeTags(ctx, 1, 1, 2, []int{topID, otherID}); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteTag(ctx, 1, 2, topID); !errors.Is(err, repository.ErrTagNotFound) {
		t.Fatalf("foreign company delete: got %v", err)
	}
	if err = s.DeleteTag(ctx, 1, 1, topID); err != nil {
		t.Fatal(err)
	}

	employeeTags, err = s.EmployeeTags(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(employeeTags) != 1 || employeeTags[0].ID != otherID {
		t.Fatalf("deleting a tag must remove only its links: %+v", employeeTags)
	}

	if err = s.SetEmployeeTags(ctx, 1, 1, 2, nil); err != nil {
		t.Fatal(err)
	}
	employeeTags, err = s.EmployeeTags(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(employeeTags) != 0 {
		t.Fatalf("empty assignment must clear tags: %+v", employeeTags)
	}
}
