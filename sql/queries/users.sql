-- name: CreateUser :one
INSERT INTO users (id, created_at, updated_at, email, password_hash, is_chirpy_red)
VALUES (
    gen_random_uuid (),
    NOW(),
    NOW(),
    $1,
    $2,
    $3
)
RETURNING *;

-- name: GetUsersByEmail :one
SELECT * FROM users
WHERE email = $1;


-- name: UpdateUser :one
UPDATE users
SET updated_at = NOW(), email = $2, password_hash = $3
WHERE id = $1
RETURNING *;

-- name: UpdateRedChirpyOfUserID :one
UPDATE users
SET updated_at = NOW(), is_chirpy_red = $2
WHERE id = $1
RETURNING *;


-- name: DeleteUser :one
DELETE FROM users
WHERE id = $1
RETURNING *;

-- name: DeleteAllUsers :execrows
DELETE FROM users;