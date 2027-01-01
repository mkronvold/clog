package store

// SetHidden stores a view-only hide flag. Totals are unchanged.
func (s *Store) SetHidden(id string, hidden bool) error {
	if id == "" {
		return nil
	}
	if !hidden {
		_, err := s.db.Exec(`DELETE FROM hidden_rows WHERE id=?`, id)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO hidden_rows (id, hidden_at) VALUES (?, datetime('now'))
		ON CONFLICT(id) DO NOTHING`, id)
	return err
}

// HiddenIDs returns the set of hidden view keys.
func (s *Store) HiddenIDs() (map[string]bool, error) {
	rows, err := s.db.Query(`SELECT id FROM hidden_rows`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}
