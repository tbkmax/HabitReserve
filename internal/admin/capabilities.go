package admin

// Capability is the single authorization vocabulary for admin routes and UI.
// Planned actions are listed here before routes exist, so they remain denied.
type Capability string

const (
	CapSessionRead         Capability = "session.read"
	CapSessionLogout       Capability = "session.logout"
	CapOverviewRead        Capability = "overview.read"
	CapUsersRead           Capability = "users.read"
	CapUserDetailRead      Capability = "users.detail.read"
	CapDeletionPreview     Capability = "users.deletion_preview.read"
	CapUsersDelete         Capability = "users.delete"
	CapAnnouncementsRead   Capability = "announcements.read"
	CapAnnouncementsManage Capability = "announcements.manage"
	CapPolicyRead          Capability = "policy.read"
	CapPolicyManage        Capability = "policy.manage"
	CapWhitelistRead       Capability = "whitelist.read"
	CapWhitelistManage     Capability = "whitelist.manage"
	CapCleanupPreview      Capability = "cleanup.preview.read"
	CapJobsRead            Capability = "jobs.read"
	CapAuditRead           Capability = "audit.read"
	CapUsersSuspend        Capability = "users.suspend"
	CapUsersRestore        Capability = "users.restore"
	CapSelfDeletionManage  Capability = "users.self_deletion.manage"
	CapJobsRetry           Capability = "jobs.retry"
	CapJobsCancel          Capability = "jobs.cancel"
	CapIntegrityRead       Capability = "integrity.read"
	CapIntegrityRun        Capability = "integrity.run"
)

var roleCapabilities = map[string][]Capability{
	"support":   {CapSessionRead, CapSessionLogout, CapOverviewRead, CapUsersRead, CapUserDetailRead, CapAnnouncementsRead, CapPolicyRead, CapWhitelistRead, CapCleanupPreview, CapJobsRead, CapAuditRead},
	"moderator": {CapSessionRead, CapSessionLogout, CapOverviewRead, CapUsersRead, CapUserDetailRead, CapUsersSuspend, CapUsersRestore, CapAnnouncementsRead, CapAnnouncementsManage, CapPolicyRead, CapWhitelistRead, CapCleanupPreview, CapJobsRead, CapAuditRead},
	"owner":     {CapSessionRead, CapSessionLogout, CapOverviewRead, CapUsersRead, CapUserDetailRead, CapUsersSuspend, CapUsersRestore, CapSelfDeletionManage, CapDeletionPreview, CapUsersDelete, CapAnnouncementsRead, CapAnnouncementsManage, CapPolicyRead, CapPolicyManage, CapWhitelistRead, CapWhitelistManage, CapCleanupPreview, CapJobsRead, CapAuditRead},
}

func Can(role string, capability Capability) bool {
	for _, allowed := range roleCapabilities[role] {
		if allowed == capability {
			return true
		}
	}
	return false
}

func permissions(role string) map[Capability]bool {
	result := make(map[Capability]bool)
	for _, capability := range roleCapabilities[role] {
		result[capability] = true
	}
	return result
}
