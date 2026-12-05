package repository

import "context"

func (q *Queries) ListPermissionsByDynamicQuery(ctx context.Context, listSQL string, listArgs []any, countSQL string, countArgs []any) ([]*Permission, int64, error) {
	rows, err := q.db.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]*Permission, 0)
	for rows.Next() {
		var item Permission
		if err := rows.Scan(&item.PermissionID, &item.RoleID, &item.ResourceID, &item.ActionID, &item.CreatedAt, &item.CreatedUserID, &item.UpdatedAt, &item.UpdatedUserID, &item.DeletedAt, &item.DeletedUserID); err != nil {
			return nil, 0, err
		}
		items = append(items, &item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var total int64
	if err := q.db.QueryRow(ctx, countSQL, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
