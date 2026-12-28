package auth

import (
	"slices"

	"github.com/1112145/open-lms/internal/db/store"
)

// Custom roles may add operational permissions. Managing accounts and
// changing site settings remain exclusive to built-in administrators.
func Grantable(p Permission) bool {
	switch p {
	case ManageGroups, EditCourses, EditAnyCourses, ViewReports, ManageAnnouncements:
		return true
	}
	return false
}

func Can(u store.User, p Permission) bool {
	return Role(u.Role).Can(p) || Grantable(p) && slices.Contains(u.Grants, string(p))
}

func Permissions(u store.User) []Permission {
	out := Role(u.Role).Permissions()
	for _, v := range u.Grants {
		p := Permission(v)
		if Grantable(p) && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}
