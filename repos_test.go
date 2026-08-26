package main

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"
)

func setupTestDB(t *testing.T) *sql.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set, skipping integration test")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("failed to open test database: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Fatalf("failed to connect to test database: %v", err)
	}
	if _, err := db.Exec(`TRUNCATE TABLE task_tags, tags, tasks RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("failed to clean test database: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	return db
}

func TestCreateAndGetTask(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	task := Task{
		Title:       "Write integration tests",
		Description: "Cover the repository layer",
		Priority:    "high",
		Status:      "pending",
		Tags:        []string{"go", "testing"},
	}

	created, err := CreateTask(ctx, db, task)
	if err != nil {
		t.Fatalf("CreateTask returned error: %v", err)
	}
	if created.ID == 0 {
		t.Fatal("expected CreateTask to assign a non-zero ID")
	}
	if created.CreatedAt.IsZero() {
		t.Fatal("expected CreateTask to set CreatedAt")
	}

	fetched, err := GetTask(ctx, db, created.ID)
	if err != nil {
		t.Fatalf("GetTask returned error: %v", err)
	}
	if fetched.Title != task.Title {
		t.Errorf("Title = %q, want %q", fetched.Title, task.Title)
	}
	if len(fetched.Tags) != 2 {
		t.Errorf("expected 2 tags, got %d (%v)", len(fetched.Tags), fetched.Tags)
	}
}

func TestCreateTask_ReusesExistingTag(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	first, err := CreateTask(ctx, db, Task{Title: "First", Priority: "low", Status: "pending", Tags: []string{"shared"}})
	if err != nil {
		t.Fatalf("CreateTask (first) error: %v", err)
	}
	second, err := CreateTask(ctx, db, Task{Title: "Second", Priority: "low", Status: "pending", Tags: []string{"shared"}})
	if err != nil {
		t.Fatalf("CreateTask (second) error: %v", err)
	}

	var tagCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM tags WHERE name = 'shared'`).Scan(&tagCount); err != nil {
		t.Fatalf("failed to count tags: %v", err)
	}
	if tagCount != 1 {
		t.Errorf("expected the tag 'shared' to be reused, but found %d rows", tagCount)
	}
	if first.ID == second.ID {
		t.Error("expected two distinct task IDs")
	}
}

func TestGetTasks_FiltersByStatus(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	if _, err := CreateTask(ctx, db, Task{Title: "Pending task", Priority: "low", Status: "pending"}); err != nil {
		t.Fatalf("CreateTask error: %v", err)
	}
	if _, err := CreateTask(ctx, db, Task{Title: "Done task", Priority: "low", Status: "done"}); err != nil {
		t.Fatalf("CreateTask error: %v", err)
	}

	tasks, total, err := GetTasks(ctx, db, map[string]string{"status": "done"})
	if err != nil {
		t.Fatalf("GetTasks error: %v", err)
	}
	if total != 1 || len(tasks) != 1 {
		t.Fatalf("expected 1 matching task, got total=%d len=%d", total, len(tasks))
	}
	if tasks[0].Status != "done" {
		t.Errorf("Status = %q, want %q", tasks[0].Status, "done")
	}
}

func TestDeleteTask(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	created, err := CreateTask(ctx, db, Task{Title: "Temp", Priority: "low", Status: "pending"})
	if err != nil {
		t.Fatalf("CreateTask error: %v", err)
	}

	if err := DeleteTask(ctx, db, created.ID); err != nil {
		t.Fatalf("DeleteTask error: %v", err)
	}

	_, err = GetTask(ctx, db, created.ID)
	if err != sql.ErrNoRows {
		t.Errorf("expected sql.ErrNoRows after delete, got %v", err)
	}
}

func TestUpdateTask(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	created, err := CreateTask(ctx, db, Task{Title: "Old title", Priority: "low", Status: "pending"})
	if err != nil {
		t.Fatalf("CreateTask error: %v", err)
	}

	updated, err := UpdateTask(ctx, db, created.ID, Task{Title: "New title", Priority: "high", Status: "in_progress", Tags: []string{"updated"}})
	if err != nil {
		t.Fatalf("UpdateTask error: %v", err)
	}
	if updated.Title != "New title" || updated.Priority != "high" {
		t.Errorf("UpdateTask did not persist changes: %+v", updated)
	}
	if len(updated.Tags) != 1 || updated.Tags[0] != "updated" {
		t.Errorf("expected tags to be replaced with [updated], got %v", updated.Tags)
	}
}
