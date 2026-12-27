// Package api contains the CupThread API client and the response types it
// consumes. Field names mirror the server's JSON (see the SaaS monorepo's
// packages/shared/src/schemas/ directory, the single source of truth).
package api

import "encoding/json"

// Workspace is a tenant boundary; every developer request is scoped to one.
type Workspace struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type WorkspaceMember struct {
	ID          string  `json:"id"`
	WorkspaceID string  `json:"workspaceId"`
	ClerkUserID string  `json:"clerkUserId"`
	Role        string  `json:"role"`
	DisplayName *string `json:"displayName"`
	Email       *string `json:"email"`
	CreatedAt   string  `json:"createdAt"`
	UpdatedAt   string  `json:"updatedAt"`
}

type Subscription struct {
	ID               string  `json:"id"`
	WorkspaceID      string  `json:"workspaceId"`
	Tier             string  `json:"tier"`
	Status           string  `json:"status"`
	ExtraApps        int     `json:"extraApps"`
	ExtraMembers     int     `json:"extraMembers"`
	CurrentPeriodEnd *string `json:"currentPeriodEnd"`
	CreatedAt        string  `json:"createdAt"`
	UpdatedAt        string  `json:"updatedAt"`
}

type MeWorkspaceEntry struct {
	Workspace    Workspace       `json:"workspace"`
	Membership   WorkspaceMember `json:"membership"`
	Subscription *Subscription   `json:"subscription"`
}

type RemovalConflict struct {
	WorkspaceID  string `json:"workspaceId"`
	InvitationID string `json:"invitationId"`
}

// SessionNotices is shared by console/me and console/bootstrap. Preserve an
// explicit empty array on me while omitting absent fields on bootstrap.
type SessionNotices struct {
	RemovalConflicts      []RemovalConflict `json:"removalConflicts,omitzero"`
	RemovalConflictNotice string            `json:"removalConflictNotice,omitempty"`
}

type MeResponse struct {
	SessionNotices
	ClerkUserID string  `json:"clerkUserId"`
	Email       *string `json:"email"`
	// EmailVerified reports whether the identity has at least one
	// server-verified email (SEC-08); invitation claiming fails closed
	// without one. Always present on the wire.
	EmailVerified bool `json:"emailVerified"`
	// MaxWorkspaces, when present, is the per-developer cap on owned
	// workspaces enforced by POST /api/v1/console/workspaces (BILL-02).
	// It is additive and optional; only owner-role memberships count.
	MaxWorkspaces *int               `json:"maxWorkspaces,omitempty"`
	Workspaces    []MeWorkspaceEntry `json:"workspaces"`
}

// ─── Apps ────────────────────────────────────────────────────────────────────

type AppRecord struct {
	AppID              string   `json:"appId"`
	AppKey             string   `json:"appKey"`
	Slug               string   `json:"slug"`
	Name               string   `json:"name"`
	StoreURL           *string  `json:"storeUrl"`
	StoreKind          *string  `json:"storeKind"`
	AppStoreURL        *string  `json:"appStoreUrl"`
	GooglePlayURL      *string  `json:"googlePlayUrl"`
	IconURL            *string  `json:"iconUrl"`
	AllowPublic        bool     `json:"allowPublic"`
	AllowedPlatforms   []string `json:"allowedPlatforms"`
	MaxAttachmentBytes int      `json:"maxAttachmentBytes"`
	GithubOwner        *string  `json:"githubOwner"`
	GithubRepo         *string  `json:"githubRepo"`
	GithubRepositoryID *string  `json:"githubRepositoryId"`
	GithubCategoryID   *string  `json:"githubDiscussionCategoryId"`
	GithubCategoryName *string  `json:"githubDiscussionCategoryName"`
	GithubCategorySlug *string  `json:"githubDiscussionCategorySlug"`
	GithubSyncEnabled  bool     `json:"githubSyncEnabled"`
	GithubSyncStatus   bool     `json:"githubSyncStatusEnabled"`
	GithubSyncComments bool     `json:"githubSyncCommentsEnabled"`
	CreatedAt          string   `json:"createdAt"`
	UpdatedAt          string   `json:"updatedAt"`
}

type ListAppsResponse struct {
	Apps  []AppRecord `json:"apps"`
	Total int         `json:"total"`
}

type AppSettings struct {
	AppID                   string          `json:"appId"`
	AllowAnonymousRoadmap   bool            `json:"allowAnonymousRoadmap"`
	AllowAnonymousVote      bool            `json:"allowAnonymousVote"`
	AllowAnonymousFeedback  bool            `json:"allowAnonymousFeedback"`
	AllowAnonymousChangelog bool            `json:"allowAnonymousChangelog"`
	SDK                     json.RawMessage `json:"sdk"`
	UpdatedAt               string          `json:"updatedAt"`
}

type WorkspaceSettingsResponse struct {
	Workspace Workspace         `json:"workspace"`
	Apps      []AppWithSettings `json:"apps"`
}

type AppWithSettings struct {
	AppID    string       `json:"appId"`
	Name     string       `json:"name"`
	Settings *AppSettings `json:"settings"`
}

// ─── Inbox (feedback submissions) ────────────────────────────────────────────

type SubmissionRecord struct {
	SubmissionID        string  `json:"submissionId"`
	AppID               *string `json:"appId"`
	AppKey              *string `json:"appKey"`
	WorkspaceSlug       string  `json:"workspaceSlug"`
	Title               string  `json:"title"`
	Description         string  `json:"description"`
	ReporterName        *string `json:"reporterName"`
	ReporterEmail       *string `json:"reporterEmail"`
	Platform            string  `json:"platform"`
	AppVersion          *string `json:"appVersion"`
	BuildNumber         *string `json:"buildNumber"`
	Priority            string  `json:"priority"`
	Status              string  `json:"status"`
	TriageStatus        string  `json:"triageStatus"`
	AssignedTo          *string `json:"assignedTo"`
	FirstTriagedAt      *string `json:"firstTriagedAt"`
	ResolvedAt          *string `json:"resolvedAt"`
	GithubDiscussionID  *string `json:"githubDiscussionId"`
	GithubDiscussionURL *string `json:"githubDiscussionUrl"`
	GithubError         *string `json:"githubError"`
	CreatedAt           string  `json:"createdAt"`
	UpdatedAt           string  `json:"updatedAt"`
}

type ListSubmissionsResponse struct {
	Submissions []SubmissionRecord `json:"submissions"`
	Total       int                `json:"total"`
}

// SubmissionEvent is one activity-log entry on a submission's triage detail
// (kinds: priority_changed, triage_status_changed, assigned, unassigned,
// delivery_retried).
type SubmissionEvent struct {
	ID           string         `json:"id"`
	SubmissionID string         `json:"submissionId"`
	WorkspaceID  string         `json:"workspaceId"`
	ActorID      string         `json:"actorId"`
	ActorType    string         `json:"actorType"`
	Kind         string         `json:"kind"`
	Payload      map[string]any `json:"payload"`
	CreatedAt    string         `json:"createdAt"`
}

type SubmissionAppRef struct {
	AppID string `json:"appId"`
	Name  string `json:"name"`
	Slug  string `json:"slug"`
}

// SubmissionMetadataEntry is one sanitized reporter-metadata entry; values are
// pre-rendered strings, redacted/truncated server-side.
type SubmissionMetadataEntry struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	Redacted  bool   `json:"redacted"`
	Truncated bool   `json:"truncated"`
}

type SubmissionAttachment struct {
	AttachmentID string  `json:"attachmentId"`
	Kind         string  `json:"kind"`
	Filename     *string `json:"filename"`
	MimeType     *string `json:"mimeType"`
	SizeBytes    *int64  `json:"sizeBytes"`
	CreatedAt    string  `json:"createdAt"`
}

type SubmissionDeliveryAttempt struct {
	AttemptID           string  `json:"attemptId"`
	SubmissionID        string  `json:"submissionId"`
	AttemptedAt         string  `json:"attemptedAt"`
	Status              string  `json:"status"`
	GithubDiscussionID  *string `json:"githubDiscussionId"`
	GithubDiscussionURL *string `json:"githubDiscussionUrl"`
	ErrorMessage        *string `json:"errorMessage"`
}

// SubmissionDetail is the triage detail payload returned by
// GET /console/workspaces/{id}/submissions/{submissionId}.
type SubmissionDetail struct {
	Submission       SubmissionRecord            `json:"submission"`
	App              *SubmissionAppRef           `json:"app"`
	Metadata         []SubmissionMetadataEntry   `json:"metadata"`
	Attachments      []SubmissionAttachment      `json:"attachments"`
	DeliveryAttempts []SubmissionDeliveryAttempt `json:"deliveryAttempts"`
	Activity         []SubmissionEvent           `json:"activity"`
}

// BulkSubmissionTriageResponse reports which submissions a bulk operation
// actually touched (IDs outside the workspace are skipped by the API).
type BulkSubmissionTriageResponse struct {
	UpdatedCount int      `json:"updatedCount"`
	UpdatedIds   []string `json:"updatedIds"`
}

type RetrySubmissionResponse struct {
	SubmissionID        string  `json:"submissionId"`
	ForwardedToGithub   bool    `json:"forwardedToGithub"`
	GithubDiscussionID  *string `json:"githubDiscussionId"`
	GithubDiscussionURL *string `json:"githubDiscussionUrl"`
	Error               *string `json:"error"`
}

type DeliveryJob struct {
	ID            string  `json:"id"`
	SubmissionID  string  `json:"submissionId"`
	WorkspaceID   *string `json:"workspaceId"`
	Status        string  `json:"status"`
	Attempts      int     `json:"attempts"`
	MaxAttempts   int     `json:"maxAttempts"`
	NextAttemptAt string  `json:"nextAttemptAt"`
	LastError     *string `json:"lastError"`
	CreatedAt     string  `json:"createdAt"`
	UpdatedAt     string  `json:"updatedAt"`
}

type ListDeliveryJobsResponse struct {
	Jobs []DeliveryJob `json:"jobs"`
	// Total is absent from today's route (issue #352); the pointer keeps
	// decoding and structured output byte-faithful until the SaaS side adds
	// it, at which point the CLI prints the sibling (N shown, M total) footer.
	Total *int `json:"total,omitempty"`
}

// ─── Feature requests ────────────────────────────────────────────────────────

type AdminFeatureRequest struct {
	ID                  string            `json:"id"`
	AppID               string            `json:"appId"`
	Title               string            `json:"title"`
	Description         string            `json:"description"`
	Status              string            `json:"status"`
	ColumnID            *string           `json:"columnId"`
	ColumnSlug          *string           `json:"columnSlug"`
	ColumnName          *string           `json:"columnName"`
	ColumnColor         *string           `json:"columnColor"`
	VersionID           *string           `json:"versionId"`
	VersionLabel        *string           `json:"versionLabel"`
	ReleasedVersion     *string           `json:"releasedVersion"`
	RequesterName       *string           `json:"requesterName"`
	RequesterEmail      *string           `json:"requesterEmail"`
	RequesterAvatarUrl  *string           `json:"requesterAvatarUrl"`
	RequesterClerkId    *string           `json:"requesterClerkId"`
	RecentCommenters    []RecentCommenter `json:"recentCommenters"`
	Approved            bool              `json:"approved"`
	ApprovedAt          *string           `json:"approvedAt"`
	CreatedByAdmin      bool              `json:"createdByAdmin"`
	VoteCount           int               `json:"voteCount"`
	ImportedVotes       *int              `json:"importedVotes,omitempty"`
	RevenueTotal        float64           `json:"revenueTotal"`
	PayingVoters        int               `json:"payingVoters"`
	SubmitterIsPaying   bool              `json:"submitterIsPaying"`
	GithubIssueURL      *string           `json:"githubIssueUrl"`
	GithubDiscussionURL *string           `json:"githubDiscussionUrl"`
	CreatedAt           string            `json:"createdAt"`
	UpdatedAt           string            `json:"updatedAt"`
}

type AdminListFeatureRequestsResponse struct {
	Requests []AdminFeatureRequest `json:"requests"`
	Total    int                   `json:"total"`
	// UnassignedTotal counts requests with no version assigned
	// (version_id IS NULL); it feeds the Console triage backlog badge
	// (QUAL-03). Always present on the wire.
	UnassignedTotal int `json:"unassignedTotal"`
}

type RecentCommenter struct {
	AuthorName  *string `json:"authorName"`
	ClerkUserID *string `json:"clerkUserId"`
	AvatarURL   *string `json:"avatarUrl"`
}

// PublicFeatureRequest is one row of the unauthenticated public
// feature-request feed served by GET /api/v1/feature-requests (a subset of
// the documented public FeatureRequest wire record; the decoder ignores the
// remaining documented fields). Per SaaS #1320 (PR #1323), ten undocumented
// tenant-internal keys are no longer served on GET /api/v1/feature-requests or
// GET /api/v1/feature-requests/{id}: importSource, importRef, githubIssueId,
// githubIssueNumber, githubIssueUrl, githubDiscussionId,
// githubDiscussionNumber, githubDiscussionUrl, githubLastSyncedAt, and
// githubSyncStatus (importedVotes remains part of the public schema).
type PublicFeatureRequest struct {
	ID            string  `json:"id"`
	Title         string  `json:"title"`
	Description   string  `json:"description"`
	Status        string  `json:"status"`
	ColumnName    *string `json:"columnName"`
	VersionLabel  *string `json:"versionLabel"`
	VoteCount     int     `json:"voteCount"`
	ImportedVotes *int    `json:"importedVotes,omitempty"`
	HasVoted      bool    `json:"hasVoted"`
	CommentCount  int     `json:"commentCount"`
	CreatedAt     string  `json:"createdAt"`
	UpdatedAt     string  `json:"updatedAt"`
}

// ListPublicFeatureRequestsResponse is the public feature-request feed
// (DATA-01). hasMore is exact — the server fetches one extra row — and
// NextCursor is nil on the last page; pass it back as the `cursor` query
// parameter. `hasMore`/`nextCursor` are always present on the wire, even
// for plain offset listings.
type ListPublicFeatureRequestsResponse struct {
	Requests   []PublicFeatureRequest `json:"requests"`
	Total      int                    `json:"total"`
	HasMore    bool                   `json:"hasMore"`
	NextCursor *string                `json:"nextCursor"`
}

// ─── Feature request comments ────────────────────────────────────────────────

// FeatureRequestComment is one row of a comments page, shared by the public
// thread listing and the Console moderation listing. It models the exact
// 13-key record the server serves (SaaS mapCommentRow, verified against
// origin/main: both listing queries select every column and the mapper always
// emits all keys, updatedAt falling back to createdAt). Anything unmodeled
// would silently vanish from --json/-o yaml, and anything the server never
// sends would be invented as null — the nested-item residual of the #79
// envelope guard (issue #276), which is why the phantom authorEmail is
// absent. authorClerkId is the app-scoped public pseudonym (u_*), never a raw
// identity-provider id (PRIV-06).
type FeatureRequestComment struct {
	ID                string  `json:"id"`
	FeatureRequestID  string  `json:"featureRequestId"`
	AppID             *string `json:"appId"`
	AuthorClerkID     *string `json:"authorClerkId"`
	AuthorName        *string `json:"authorName"`
	AuthorAvatarURL   *string `json:"authorAvatarUrl"`
	Body              string  `json:"body"`
	ParentID          *string `json:"parentId"`
	ReplyToClerkID    *string `json:"replyToClerkId"`
	ReplyToAuthorName *string `json:"replyToAuthorName"`
	IsHidden          bool    `json:"isHidden"`
	CreatedAt         string  `json:"createdAt"`
	UpdatedAt         string  `json:"updatedAt"`
}

// ListCommentsResponse is the page shape shared by the public thread listing
// (GET /api/v1/feature-requests/{id}/comments) and the Console moderation
// listing; PROD-31 made both keyset-paginated. nextCursor is null when the
// page is the last one.
type ListCommentsResponse struct {
	Comments   []FeatureRequestComment `json:"comments"`
	Total      int                     `json:"total"`
	HasMore    bool                    `json:"hasMore"`
	NextCursor *string                 `json:"nextCursor"`
}

// HideCommentInput is the body of PATCH .../comments/{commentId}/hide.
type HideCommentInput struct {
	IsHidden bool `json:"isHidden"`
}

// SuccessResponse is the body of successful moderation writes (comment
// hide/delete); a missing target answers 404 instead of {"success": false}.
type SuccessResponse struct {
	Success bool `json:"success"`
}

// ─── Columns & versions ──────────────────────────────────────────────────────

type Column struct {
	ID        string `json:"id"`
	AppID     string `json:"appId"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	Position  int    `json:"position"`
	IsVisible bool   `json:"isVisible"`
	IsSystem  bool   `json:"isSystem"`
	Kind      string `json:"kind"`
	Color     string `json:"color"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type ListColumnsResponse struct {
	Columns []Column `json:"columns"`
}

type Version struct {
	ID          string  `json:"id"`
	AppID       string  `json:"appId"`
	Label       string  `json:"label"`
	Position    int     `json:"position"`
	Released    bool    `json:"released"`
	ReleasedAt  *string `json:"releasedAt"`
	Description *string `json:"description"`
	CreatedAt   string  `json:"createdAt"`
	UpdatedAt   string  `json:"updatedAt"`
}

type ListVersionsResponse struct {
	Versions []Version `json:"versions"`
}

// ─── Changelog ───────────────────────────────────────────────────────────────

type LinkedRequest struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type ChangelogEntry struct {
	ID              string          `json:"id"`
	AppID           string          `json:"appId"`
	Title           string          `json:"title"`
	Body            string          `json:"body"`
	VersionLabel    *string         `json:"versionLabel"`
	VersionID       *string         `json:"versionId"`
	PublishedAt     *string         `json:"publishedAt"`
	ScheduledAt     *string         `json:"scheduledAt"`
	NotifiedAt      *string         `json:"notifiedAt"`
	LinkedRequests  []LinkedRequest `json:"linkedRequests"`
	SubscriberCount int             `json:"subscriberCount"`
	CreatedAt       string          `json:"createdAt"`
	UpdatedAt       string          `json:"updatedAt"`
}

type ListChangelogResponse struct {
	Entries []ChangelogEntry `json:"entries"`
	Total   int              `json:"total"`
	HasMore bool             `json:"hasMore"`
}

// PublicChangelogEntry is one published entry of the public changelog feed
// (GET /api/v1/public/apps/{appKey}/changelog), mirroring the OpenAPI
// ChangelogEntry component as corrected by SaaS#1226/#1273: the feed never
// serves the workspace-internal `appId`, the version field is the operator's
// free-form `versionLabel` (nullable, never a `versionNumber`), and
// `linkedRequests` is always present — empty for callers who fail the roadmap
// visibility gate.
type PublicChangelogEntry struct {
	ID             string          `json:"id"`
	Title          string          `json:"title"`
	Body           string          `json:"body"`
	VersionLabel   *string         `json:"versionLabel"`
	PublishedAt    string          `json:"publishedAt"`
	LinkedRequests []LinkedRequest `json:"linkedRequests"`
}

// ListPublicChangelogResponse is the cursor-paginated public changelog feed
// (PROD-28). The envelope always emits all three keys (issue #259):
// NextCursor is nil on the last page; pass it back as the `cursor` query
// parameter to fetch the next page.
type ListPublicChangelogResponse struct {
	Entries    []PublicChangelogEntry `json:"entries"`
	HasMore    bool                   `json:"hasMore"`
	NextCursor *string                `json:"nextCursor"`
}

// ─── Imports ─────────────────────────────────────────────────────────────────

type ImportJob struct {
	ID          string          `json:"id"`
	WorkspaceID string          `json:"workspaceId"`
	AppID       string          `json:"appId"`
	Source      string          `json:"source"`
	Mode        string          `json:"mode"`
	Status      string          `json:"status"`
	Options     json.RawMessage `json:"options"`
	Candidates  json.RawMessage `json:"candidates"`
	Stats       json.RawMessage `json:"stats"`
	Attempts    int             `json:"attempts"`
	LastError   *string         `json:"lastError"`
	CreatedAt   string          `json:"createdAt"`
	UpdatedAt   string          `json:"updatedAt"`
}

type ListImportJobsResponse struct {
	Jobs []ImportJob `json:"jobs"`
	// Total is absent from today's routes (issue #346); the pointer keeps
	// decoding and structured output byte-faithful until the SaaS side adds
	// it, at which point the CLI prints the sibling (N shown, M total) footer.
	Total *int `json:"total,omitempty"`
}

type GetImportJobResponse struct {
	Job ImportJob `json:"job"`
}

type CreateImportJobResponse struct {
	Job   ImportJob `json:"job"`
	Drain struct {
		Processed int `json:"processed"`
		Succeeded int `json:"succeeded"`
		Failed    int `json:"failed"`
	} `json:"drain"`
}

// ─── Integrations ────────────────────────────────────────────────────────────

type WorkspaceIntegration struct {
	ID               string  `json:"id"`
	WorkspaceID      string  `json:"workspaceId"`
	Provider         string  `json:"provider"`
	AccountID        *string `json:"accountId"`
	AccountLogin     *string `json:"accountLogin"`
	AccountName      *string `json:"accountName"`
	AccountAvatarURL *string `json:"accountAvatarUrl"`
	AccountType      *string `json:"accountType"`
	Scopes           *string `json:"scopes"`
	CreatedAt        string  `json:"createdAt"`
	UpdatedAt        string  `json:"updatedAt"`
}

type GitHubIntegrationResponse struct {
	Integration *WorkspaceIntegration `json:"integration"`
}

type ImportIntegrationResponse struct {
	Integration     *WorkspaceIntegration `json:"integration"`
	OAuthConfigured bool                  `json:"oauthConfigured"`
}

type AuthorizeURLResponse struct {
	URL   string `json:"url"`
	State string `json:"state"`
}

type GitHubReposResponse struct {
	Repos []GitHubRepo `json:"repos"`
	// Truncated is the server's disclosure that the connected account sees
	// more repositories than the route serves: the server pages GitHub at
	// 100 per page up to USER_REPOS_MAX_PAGES = 10 (1,000 repos) and sets
	// truncated when the final page is still full (SaaS #694), precisely so
	// the console can signpost the manual --owner/--repo fallback instead
	// of silently hiding the rest (issue #412). Dropped by the decoder
	// until the field existed — both output modes then rendered a capped
	// page indistinguishable from the full list.
	Truncated bool `json:"truncated"`
}

type GitHubRepo struct {
	ID             any    `json:"id"`
	Owner          string `json:"owner"`
	Name           string `json:"name"`
	FullName       string `json:"fullName"`
	IsPrivate      bool   `json:"isPrivate"`
	HasDiscussions bool   `json:"hasDiscussions"`
	HasIssues      bool   `json:"hasIssues"`
	HTMLURL        string `json:"htmlUrl"`
}

type GitHubCategoriesResponse struct {
	RepositoryID string           `json:"repositoryId"`
	Categories   []GitHubCategory `json:"categories"`
}

type GitHubCategory struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type ForwardToGitHubResponse struct {
	Success    bool   `json:"success"`
	TargetType string `json:"targetType"`
	ID         string `json:"id"`
	URL        string `json:"url"`
	Number     *int   `json:"number"`
}

type GitHubSyncResponse struct {
	SyncedCount     int      `json:"syncedCount"`
	UpdatedRequests []string `json:"updatedRequests"`
	Errors          []string `json:"errors"`
}

// ─── Notifications ───────────────────────────────────────────────────────────

type Notification struct {
	ID          string          `json:"id"`
	WorkspaceID string          `json:"workspaceId"`
	Type        string          `json:"type"`
	Title       string          `json:"title"`
	Body        *string         `json:"body"`
	Payload     json.RawMessage `json:"payload"`
	ReadAt      *string         `json:"readAt"`
	CreatedAt   string          `json:"createdAt"`
}

type ListNotificationsResponse struct {
	Notifications []Notification `json:"notifications"`
	Total         int            `json:"total"`
	UnreadCount   int            `json:"unreadCount"`
}

type NotificationPref struct {
	WorkspaceID string   `json:"workspaceId"`
	Channel     string   `json:"channel"`
	EventMask   []string `json:"eventMask"`
	Enabled     bool     `json:"enabled"`
	UpdatedAt   string   `json:"updatedAt"`
}

type ListNotificationPrefsResponse struct {
	Prefs []NotificationPref `json:"prefs"`
}

// ─── Billing ─────────────────────────────────────────────────────────────────

type TierLimits struct {
	Apps                int `json:"apps"`
	SubmissionsPerMonth int `json:"submissionsPerMonth"`
	Members             int `json:"members"`
}

type SubscriptionUsage struct {
	Tier         string     `json:"tier"`
	Status       string     `json:"status"`
	Limits       TierLimits `json:"limits"`
	ExtraApps    int        `json:"extraApps"`
	ExtraMembers int        `json:"extraMembers"`
	MonthlyPrice float64    `json:"monthlyPrice"`
	Usage        struct {
		Apps                 int `json:"apps"`
		SubmissionsThisMonth int `json:"submissionsThisMonth"`
		Members              int `json:"members"`
	} `json:"usage"`
}

type CheckoutSession struct {
	ID              string  `json:"id"`
	WorkspaceID     string  `json:"workspaceId"`
	Tier            string  `json:"tier"`
	Status          string  `json:"status"`
	CheckoutURL     *string `json:"checkoutUrl"`
	PolarConfigured bool    `json:"polarConfigured"`
	Message         *string `json:"message"`
	CreatedAt       string  `json:"createdAt"`
}

type BillingPortalResponse struct {
	PortalURL       *string `json:"portalUrl"`
	PolarConfigured bool    `json:"polarConfigured"`
	Message         *string `json:"message"`
}

// IntakeLedgerStatus is the current UTC month's BILL-25 intake ledger
// (GET /api/v1/console/workspaces/{id}/intake-ledger): the durable accepted
// intake count (feedback submissions plus user-created feature requests —
// deleting rows never refunds it), the tier cap it is enforced against, and
// the audited per-month operator reset budget.
type IntakeLedgerStatus struct {
	UTCMonth        string `json:"utcMonth"`
	AcceptedCount   int    `json:"acceptedCount"`
	Cap             int    `json:"cap"`
	ResetsUsed      int    `json:"resetsUsed"`
	ResetsRemaining int    `json:"resetsRemaining"`
}

// ─── Search ──────────────────────────────────────────────────────────────────

type SearchResultItem struct {
	ID            string  `json:"id"`
	Type          string  `json:"type"`
	Title         string  `json:"title"`
	Snippet       *string `json:"snippet"`
	WorkspaceID   string  `json:"workspaceId"`
	WorkspaceName string  `json:"workspaceName"`
	AppID         *string `json:"appId"`
	AppName       *string `json:"appName"`
	Status        *string `json:"status"`
}

type SearchResponse struct {
	Query   string             `json:"query"`
	Results []SearchResultItem `json:"results"`
	Total   int                `json:"total"`
}

// ─── Workspaces: members & invitations ───────────────────────────────────────

type ListMembersResponse struct {
	Members []WorkspaceMember `json:"members"`
	Total   int               `json:"total"`
}

type Invitation struct {
	ID                   string `json:"id"`
	WorkspaceID          string `json:"workspaceId"`
	Email                string `json:"email"`
	Role                 string `json:"role"`
	InvitedByClerkUserID string `json:"invitedByClerkUserId"`
	CreatedAt            string `json:"createdAt"`
	UpdatedAt            string `json:"updatedAt"`
}

type ListInvitationsResponse struct {
	Invitations []Invitation `json:"invitations"`
	Total       int          `json:"total"`
}

type AddMemberResponse struct {
	Member     *WorkspaceMember `json:"member"`
	Invitation *Invitation      `json:"invitation"`
	Status     string           `json:"status"`
}

type CreateWorkspaceResponse struct {
	Workspace  Workspace       `json:"workspace"`
	Membership WorkspaceMember `json:"membership"`
}

// ─── Public user profiles ────────────────────────────────────────────────────

// UserProfile is the profile sub-object of the public profile response
// (OpenAPI component UserProfile, SaaS #1190). Publication is opt-in
// (PRIV-06): users without a public profile resolve to null display fields
// with the requested identifier echoed back. All six keys are always emitted;
// the server never emits hideComments (comment visibility is applied
// server-side) or updatedAt.
type UserProfile struct {
	ClerkUserID string  `json:"clerkUserId"`
	DisplayName *string `json:"displayName"`
	AvatarURL   *string `json:"avatarUrl"`
	Bio         *string `json:"bio"`
	WebsiteURL  *string `json:"websiteUrl"`
	CreatedAt   string  `json:"createdAt"`
}

// PublicUserProfileApp is one entry of the publicApps list (OpenAPI component
// PublicUserProfileApp, SaaS #1190 — the workspace-owner member-of shape, not
// the showcase PublicAppSummary shape). PRIV-06 restricts it to public apps of
// workspaces where the user is an owner; all seven keys are required (nullable
// only on description and iconUrl).
type PublicUserProfileApp struct {
	ID            string  `json:"id"`
	WorkspaceSlug string  `json:"workspaceSlug"`
	WorkspaceName string  `json:"workspaceName"`
	AppSlug       string  `json:"appSlug"`
	Name          string  `json:"name"`
	Description   *string `json:"description"`
	IconURL       *string `json:"iconUrl"`
}

// UserProfileComment is one entry of recentComments on
// PublicUserProfileResponse (SaaS #1190). All eight keys are required;
// attribution uses workspaceSlug, appSlug, and appName (appId is never
// emitted).
type UserProfileComment struct {
	ID                  string `json:"id"`
	Body                string `json:"body"`
	CreatedAt           string `json:"createdAt"`
	FeatureRequestID    string `json:"featureRequestId"`
	FeatureRequestTitle string `json:"featureRequestTitle"`
	WorkspaceSlug       string `json:"workspaceSlug"`
	AppSlug             string `json:"appSlug"`
	AppName             string `json:"appName"`
}

// PublicUserProfileResponse is the GET /api/v1/users/{userId}/profile envelope
// (OpenAPI component PublicUserProfileResponse, SaaS #1190). All three
// top-level keys are required: recentComments is always emitted (an empty
// array when comments are hidden or absent), and neither apps nor a top-level
// hideComments key is ever sent.
type PublicUserProfileResponse struct {
	Profile        UserProfile            `json:"profile"`
	PublicApps     []PublicUserProfileApp `json:"publicApps"`
	RecentComments []UserProfileComment   `json:"recentComments"`
}

// ─── Public app config ───────────────────────────────────────────────────────

// PublicAppConfig is the portal configuration served by the unauthenticated
// public config endpoints (GET /api/v1/public/config/{appKey} and
// GET /api/v1/public/workspaces/{workspaceSlug}/apps/{appSlug}/config). It
// mirrors the OpenAPI PublicAppConfig schema. A 200 body is only returned
// for public apps; private apps fail closed with the same 404 ErrorResponse
// as unknown app keys (SEC-37).
type PublicAppConfig struct {
	AppID                   string   `json:"appId"`
	AppKey                  string   `json:"appKey"`
	WorkspaceSlug           string   `json:"workspaceSlug"`
	Slug                    string   `json:"slug"`
	Name                    string   `json:"name"`
	StoreURL                *string  `json:"storeUrl"`
	StoreKind               *string  `json:"storeKind"`
	AppStoreURL             *string  `json:"appStoreUrl"`
	GooglePlayURL           *string  `json:"googlePlayUrl"`
	WebsiteURL              *string  `json:"websiteUrl"`
	IconURL                 *string  `json:"iconUrl"`
	AllowPublic             bool     `json:"allowPublic"`
	HideSiteBranding        bool     `json:"hideSiteBranding"`
	AllowedPlatforms        []string `json:"allowedPlatforms"`
	MaxAttachmentBytes      int      `json:"maxAttachmentBytes"`
	AllowAnonymousRoadmap   bool     `json:"allowAnonymousRoadmap"`
	AllowAnonymousVote      bool     `json:"allowAnonymousVote"`
	AllowAnonymousFeedback  bool     `json:"allowAnonymousFeedback"`
	AllowAnonymousChangelog bool     `json:"allowAnonymousChangelog"`
	// RequireAnonymousVoteTurnstile mirrors the SEC-846 vote gate: when the
	// tenant turns it on, an anonymous voter must supply a verified Turnstile
	// token on POST /api/v1/feature-requests/{id}/vote or the endpoint answers
	// 403 and the vote is not recorded. Always served (settings default
	// false); signed-in voters are exempt.
	RequireAnonymousVoteTurnstile bool `json:"requireAnonymousVoteTurnstile"`
	// AllowedEmbedOrigins lists the external https origins permitted to
	// embed the app's public portal in an iframe (frame-ancestors). The
	// server sends the field only when at least one origin is configured —
	// never an empty array — so omitempty keeps --json/-o yaml round-trips
	// lossless (SEC-518).
	AllowedEmbedOrigins []string `json:"allowedEmbedOrigins,omitempty"`
	// Turnstile mirrors the optional turnstile object (SaaS #1086): the
	// server sends { "siteKey": "0x…" } only when the deployment publishes
	// a Turnstile site key — absent (never null) otherwise, meaning the
	// hosted WebView challenge page cannot mint tokens for that app and
	// gated intake needs a host-supplied token. omitempty keeps --json/-o
	// yaml round-trips lossless.
	Turnstile *TurnstileConfig `json:"turnstile,omitempty"`
	// Sdk mirrors the SdkAppearance object the portal and SDKs read for
	// theming (SaaS #1235). Always served from app settings — tenants that
	// never touched the theme editor get the defaults (theme "system", all
	// four features on, the "What's New" overlay) — so it is a value, not a
	// pointer.
	Sdk SdkAppearance `json:"sdk"`
}

// TurnstileConfig is the optional turnstile object inside PublicAppConfig.
// SiteKey is the deployment's public Cloudflare Turnstile site key — public
// by design (the web bundle already ships one).
type TurnstileConfig struct {
	SiteKey string `json:"siteKey"`
}

// SdkAppearance is the theme bundle inside PublicAppConfig.sdk.
type SdkAppearance struct {
	// Theme is one of system/light/dark/midnight/ocean/forest/sunset/candy
	// (settings default system).
	Theme            string                 `json:"theme"`
	Features         SdkFeatures            `json:"features"`
	ChangelogOverlay ChangelogOverlayConfig `json:"changelogOverlay"`
}

// SdkFeatures toggles which public surfaces the embedded SDK exposes.
// All four default to true.
type SdkFeatures struct {
	Feedback        bool `json:"feedback"`
	FeatureRequests bool `json:"featureRequests"`
	Roadmap         bool `json:"roadmap"`
	Changelog       bool `json:"changelog"`
}

// ChangelogOverlayConfig customizes the hosted "What's New" overlay:
// title (1–80), subtitle (≤240), entryCount (1–10), primaryButton and
// closeButton (1–40 each). Defaults: "What's New", "", 3, "Continue",
// "Close".
type ChangelogOverlayConfig struct {
	Title         string `json:"title"`
	Subtitle      string `json:"subtitle"`
	EntryCount    int    `json:"entryCount"`
	PrimaryButton string `json:"primaryButton"`
	CloseButton   string `json:"closeButton"`
}

// ─── Generic envelopes ───────────────────────────────────────────────────────
