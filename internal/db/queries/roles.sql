-- name: CustomRoles :many
SELECT id,name,permissions FROM custom_roles WHERE branch_id=@branch_id ORDER BY name;

-- name: AddRole :one
INSERT INTO custom_roles(branch_id,name,permissions) VALUES (@branch_id,@name,@permissions)
ON CONFLICT (branch_id,name) DO NOTHING RETURNING id;

-- name: AssignRole :execrows
UPDATE users u SET custom_role_id=r.id,grants=r.permissions FROM custom_roles r
WHERE u.branch_id=@branch_id AND u.id=@user_id AND r.id=@role_id AND r.branch_id=u.branch_id;

-- name: ClearRole :execrows
UPDATE users SET custom_role_id=NULL,grants='{}' WHERE id=@id AND branch_id=@branch_id;

-- name: ClearAssignments :exec
UPDATE users SET custom_role_id=NULL,grants='{}' WHERE custom_role_id=@id AND branch_id=@branch_id;

-- name: RemoveRole :one
DELETE FROM custom_roles WHERE id=@id AND branch_id=@branch_id RETURNING name;
