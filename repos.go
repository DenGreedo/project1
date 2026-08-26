package main

import (
	"context"
	"database/sql"
)

func CreateTask(ctx context.Context, db *sql.DB, task Task) (Task, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback()

	var taskID int
	err = tx.QueryRowContext(ctx, `
        INSERT INTO tasks (title, description, due_date, priority, status)
        VALUES ($1, $2, $3, $4, $5)
        RETURNING id, created_at, updated_at`,
		task.Title, task.Description, task.DueDate, task.Priority, task.Status,
	).Scan(&taskID, &task.CreatedAt, &task.UpdatedAt)
	if err != nil {
		return Task{}, err
	}
	task.ID = taskID

	for _, tagName := range task.Tags {
		var tagID int
		err = tx.QueryRowContext(ctx, `SELECT id FROM tags WHERE name = $1`, tagName).Scan(&tagID)
		if err == sql.ErrNoRows {
			err = tx.QueryRowContext(ctx, `INSERT INTO tags (name) VALUES ($1) RETURNING id`, tagName).Scan(&tagID)
			if err != nil {
				return Task{}, err
			}
		} else if err != nil {
			return Task{}, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO task_tags (task_id, tag_id) VALUES ($1, $2)`, task.ID, tagID)
		if err != nil {
			return Task{}, err
		}
	}

	if err = tx.Commit(); err != nil {
		return Task{}, err
	}
	return task, nil
}

func GetTasks(ctx context.Context, db *sql.DB, filters map[string]string) ([]Task, int, error) {
	countQuery, countArgs := buildTasksCountQuery(filters)
	var total int
	if err := db.QueryRowContext(ctx, countQuery, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query, args := buildTasksQuery(filters)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var tasks []Task
	for rows.Next() {
		var task Task
		var dueDate sql.NullTime
		var tags []string
		err := rows.Scan(&task.ID, &task.Title, &task.Description, &dueDate,
			&task.Priority, &task.Status, &task.CreatedAt, &task.UpdatedAt, &tags)
		if err != nil {
			return nil, 0, err
		}
		if dueDate.Valid {
			task.DueDate = &dueDate.Time
		}
		task.Tags = tags
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return tasks, total, nil
}

func GetTask(ctx context.Context, db *sql.DB, id int) (Task, error) {
	var task Task
	var dueDate sql.NullTime
	var tags []string
	err := db.QueryRowContext(ctx, `
        SELECT t.id, t.title, t.description, t.due_date, t.priority, t.status, t.created_at, t.updated_at,
               COALESCE(array_agg(tags.name) FILTER (WHERE tags.name IS NOT NULL), '{}') as tags
        FROM tasks t
        LEFT JOIN task_tags tt ON t.id = tt.task_id
        LEFT JOIN tags ON tt.tag_id = tags.id
        WHERE t.id = $1
        GROUP BY t.id`, id,
	).Scan(&task.ID, &task.Title, &task.Description, &dueDate,
		&task.Priority, &task.Status, &task.CreatedAt, &task.UpdatedAt, &tags)
	if err != nil {
		return Task{}, err
	}
	if dueDate.Valid {
		task.DueDate = &dueDate.Time
	}
	task.Tags = tags
	return task, nil
}

func UpdateTask(ctx context.Context, db *sql.DB, id int, task Task) (Task, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, `
        UPDATE tasks SET title=$1, description=$2, due_date=$3, priority=$4, status=$5, updated_at=NOW()
        WHERE id=$6`,
		task.Title, task.Description, task.DueDate, task.Priority, task.Status, id)
	if err != nil {
		return Task{}, err
	}

	_, err = tx.ExecContext(ctx, `DELETE FROM task_tags WHERE task_id=$1`, id)
	if err != nil {
		return Task{}, err
	}
	for _, tagName := range task.Tags {
		var tagID int
		err = tx.QueryRowContext(ctx, `SELECT id FROM tags WHERE name = $1`, tagName).Scan(&tagID)
		if err == sql.ErrNoRows {
			err = tx.QueryRowContext(ctx, `INSERT INTO tags (name) VALUES ($1) RETURNING id`, tagName).Scan(&tagID)
			if err != nil {
				return Task{}, err
			}
		} else if err != nil {
			return Task{}, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO task_tags (task_id, tag_id) VALUES ($1, $2)`, id, tagID)
		if err != nil {
			return Task{}, err
		}
	}

	if err = tx.Commit(); err != nil {
		return Task{}, err
	}

	return GetTask(ctx, db, id)
}

func DeleteTask(ctx context.Context, db *sql.DB, id int) error {
	_, err := db.ExecContext(ctx, `DELETE FROM tasks WHERE id=$1`, id)
	return err
}

func CreateTag(ctx context.Context, db *sql.DB, name string) (Tag, error) {
	var tag Tag
	err := db.QueryRowContext(ctx, `INSERT INTO tags (name) VALUES ($1) RETURNING id, name`, name).Scan(&tag.ID, &tag.Name)
	if err != nil {
		return Tag{}, err
	}
	return tag, nil
}

func GetTags(ctx context.Context, db *sql.DB) ([]Tag, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, name FROM tags ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tags []Tag
	for rows.Next() {
		var tag Tag
		if err := rows.Scan(&tag.ID, &tag.Name); err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return tags, nil
}

func GetStats(ctx context.Context, db *sql.DB) (Stats, error) {
	stats := Stats{ByStatus: make(map[string]int)}

	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tasks`).Scan(&stats.TotalTasks)
	if err != nil {
		return stats, err
	}

	rows, err := db.QueryContext(ctx, `SELECT status, COUNT(*) FROM tasks GROUP BY status`)
	if err != nil {
		return stats, err
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return stats, err
		}
		stats.ByStatus[status] = count
	}
	if err := rows.Err(); err != nil {
		return stats, err
	}

	err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tasks WHERE due_date IS NOT NULL AND due_date < NOW() AND status != 'done'`).Scan(&stats.OverdueTasks)
	if err != nil {
		return stats, err
	}
	err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tasks WHERE due_date IS NOT NULL AND due_date >= NOW() AND status != 'done'`).Scan(&stats.UpcomingTasks)
	if err != nil {
		return stats, err
	}

	return stats, nil
}
