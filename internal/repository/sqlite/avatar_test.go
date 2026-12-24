package sqlite

import (
	"context"
	"testing"
)

func TestUserAvatarRoundTripAndDisplayQueries(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if avatar, err := store.UserAvatar(ctx, 2); err != nil || avatar != "" {
		t.Fatalf("initial UserAvatar() = %q, %v, want empty", avatar, err)
	}

	const path = "avatars/user-2-123456.png"
	if err := store.UpdateUserAvatar(ctx, 2, path); err != nil {
		t.Fatalf("UpdateUserAvatar() = %v", err)
	}

	avatar, err := store.UserAvatar(ctx, 2)
	if err != nil || avatar != path {
		t.Fatalf("UserAvatar() = %q, %v, want %q", avatar, err, path)
	}

	user, err := store.UserByID(ctx, 2)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}
	if user.AvatarImage != path {
		t.Errorf("UserByID().AvatarImage = %q, want %q", user.AvatarImage, path)
	}

	entries, _, _, _, err := store.Directory(ctx, 1, "")
	if err != nil {
		t.Fatalf("Directory() = %v", err)
	}
	foundDirectory := false
	for _, entry := range entries {
		if entry.Employee.ID == 2 {
			foundDirectory = true
			if entry.User.AvatarImage != path {
				t.Errorf("directory AvatarImage = %q, want %q", entry.User.AvatarImage, path)
			}
		}
	}
	if !foundDirectory {
		t.Fatal("employee 2 was not found in the directory")
	}

	entry, err := store.Employee(ctx, 1, 2)
	if err != nil {
		t.Fatalf("Employee() = %v", err)
	}
	if entry.User.AvatarImage != path {
		t.Errorf("Employee() AvatarImage = %q, want %q", entry.User.AvatarImage, path)
	}

	card, err := store.EmployeeCard(ctx, 1, 2)
	if err != nil {
		t.Fatalf("EmployeeCard() = %v", err)
	}
	if card.User.AvatarImage != path {
		t.Errorf("EmployeeCard() AvatarImage = %q, want %q", card.User.AvatarImage, path)
	}

	accounts, err := store.Accounts(ctx, 1)
	if err != nil {
		t.Fatalf("Accounts() = %v", err)
	}
	foundAccount := false
	for _, account := range accounts {
		if account.UserID == 2 {
			foundAccount = true
			if account.AvatarImage != path {
				t.Errorf("Accounts() AvatarImage = %q, want %q", account.AvatarImage, path)
			}
		}
	}
	if !foundAccount {
		t.Fatal("user 2 was not found in accounts")
	}

	if err := store.UpdateUserAvatar(ctx, 2, ""); err != nil {
		t.Fatalf("clear UpdateUserAvatar() = %v", err)
	}
	if avatar, err := store.UserAvatar(ctx, 2); err != nil || avatar != "" {
		t.Fatalf("cleared UserAvatar() = %q, %v, want empty", avatar, err)
	}
	if err := store.UpdateUserAvatar(ctx, 99999, path); err == nil {
		t.Fatal("UpdateUserAvatar() for missing user = nil, want error")
	}
}
