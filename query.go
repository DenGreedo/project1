package main

import (
	"fmt"
	"strings"
)

var allowedSortFields = map[string]bool{
	"id": true, "title": true, "due_date": true,
	"priority": true, "status": true, "created_at": true, "updated_at": true,
}

func buildTaskFilters(filters map[string]string) (string, []interface{}) {
	var conditions []string
	var args []interface{}
	argIndex := 1

	if status := filters["status"]; status != "" {
		conditions = append(conditions, fmt.Sprintf("t.status = $%d", argIndex))
		args = append(args, status)
		argIndex++
	}
	if priority := filters["priority"]; priority != "" {
		conditions = append(conditions, fmt.Sprintf("t.priority = $%d", argIndex))
		args = append(args, priority)
		argIndex++
	}
	if tag := filters["tag"]; tag != "" {
		conditions = append(conditions, fmt.Sprintf(
			"EXISTS (SELECT 1 FROM task_tags tt2 JOIN tags tg2 ON tt2.tag_id = tg2.id WHERE tt2.task_id = t.id AND tg2.name = $%d)",
			argIndex))
		args = append(args, tag)
		argIndex++
	}
	if search := filters["search"]; search != "" {
		conditions = append(conditions, fmt.Sprintf("(t.title ILIKE $%d OR t.description ILIKE $%d)", argIndex, argIndex+1))
		args = append(args, "%"+search+"%", "%"+search+"%")
		argIndex += 2
	}

	if len(conditions) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}

func buildTasksQuery(filters map[string]string) (string, []interface{}) {
	where, args := buildTaskFilters(filters)

	query := `
        SELECT t.id, t.title, t.description, t.due_date, t.priority, t.status, t.created_at, t.updated_at,
               COALESCE(array_agg(tags.name) FILTER (WHERE tags.name IS NOT NULL), '{}') as tags
        FROM tasks t
        LEFT JOIN task_tags tt ON t.id = tt.task_id
        LEFT JOIN tags ON tt.tag_id = tags.id` + where + `
        GROUP BY t.id`

	sortBy := resolveSortField(filters["sort_by"])
	order := resolveSortOrder(filters["order"])
	query += fmt.Sprintf(" ORDER BY %s %s", sortBy, order)

	limit := resolveLimit(filters["limit"])
	offset := resolveOffset(filters["offset"])
	query += fmt.Sprintf(" LIMIT %d OFFSET %d", limit, offset)

	return query, args
}

func buildTasksCountQuery(filters map[string]string) (string, []interface{}) {
	where, args := buildTaskFilters(filters)
	query := `SELECT COUNT(DISTINCT t.id) FROM tasks t
        LEFT JOIN task_tags tt ON t.id = tt.task_id
        LEFT JOIN tags ON tt.tag_id = tags.id` + where
	return query, args
}

func resolveSortField(field string) string {
	if field == "" || !allowedSortFields[field] {
		return "created_at"
	}
	return field
}

func resolveSortOrder(order string) string {
	order = strings.ToUpper(order)
	if order != "ASC" && order != "DESC" {
		return "DESC"
	}
	return order
}

func resolveLimit(raw string) int {
	limit := 10
	if raw != "" {
		fmt.Sscanf(raw, "%d", &limit)
	}
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	return limit
}

func resolveOffset(raw string) int {
	offset := 0
	if raw != "" {
		fmt.Sscanf(raw, "%d", &offset)
	}
	if offset < 0 {
		offset = 0
	}
	return offset
}
