-- name: CreateUser :one
INSERT INTO users (id, created_at, updated_at, email, password_hash)
VALUES (
    gen_random_uuid (),
    NOW(),
    NOW(),
    $1,
    $2
)
RETURNING *;

-- name: GetUsersByEmail :one
SELECT * FROM users
WHERE email = $1;


-- name: DeleteUser :one
DELETE FROM users
WHERE id = $1
RETURNING *;

-- name: DeleteAllUsers :execrows
DELETE FROM users;