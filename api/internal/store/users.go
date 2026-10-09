package store

type User struct {
	ID           int64
	Email        string
	PasswordHash string
	Role         string
}

func (s *Store) UserByEmail(email string) (User, error) {
	var u User
	err := s.DB.QueryRow(
		`SELECT id, email, password_hash, role FROM users WHERE email = $1`, email,
	).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role)
	return u, err
}

// UpsertUser creates the user or resets their password hash.
func (s *Store) UpsertUser(email, hash, role string) error {
	_, err := s.DB.Exec(
		`INSERT INTO users (email, password_hash, role) VALUES ($1, $2, $3)
		 ON CONFLICT(email) DO UPDATE SET password_hash = excluded.password_hash`,
		email, hash, role,
	)
	return err
}
