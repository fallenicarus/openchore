package api

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/liftedkilt/openchore/internal/calendar"
	"github.com/liftedkilt/openchore/internal/discord"
	"github.com/liftedkilt/openchore/internal/friends"
	"github.com/liftedkilt/openchore/internal/mcp"
	"github.com/liftedkilt/openchore/internal/store"
	"github.com/liftedkilt/openchore/internal/wallpaper"
	"github.com/liftedkilt/openchore/internal/webhook"
)

// Auth bundles the authentication services the router needs.
type Auth struct {
	Sessions *SessionManager
	OIDC     *OIDCService
	// Friends is the friend-families service; nil makes one (the caller
	// that wants its background sync passes its own and starts it).
	Friends *friends.Service
	// Wallpapers is the Bing picture cache; nil makes one that is never
	// refreshed (the caller that wants fetching passes its own and starts it).
	Wallpapers *wallpaper.Bing
	// Calendar keeps the calendar feeds fresh; one is made when nil.
	Calendar *calendar.Service
}

func NewRouter(s *store.Store, dispatcher *webhook.Dispatcher, auth Auth) (*chi.Mux, *ChoreHandler, *ReportsHandler) {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	discordNotifier := discord.NewNotifier(s)

	pins := newPinGuard(s, dispatcher)
	users := NewUserHandler(s, dispatcher, pins)
	aiSvc := NewAIServices(s)
	chores := NewChoreHandler(s, dispatcher, discordNotifier, aiSvc)
	admin := NewAdminHandler(s, dispatcher)
	points := NewPointsHandler(s)
	pets := NewPetHandler(s, pins)
	rewards := NewRewardHandler(s, dispatcher, pets, pins, auth.OIDC)
	streaks := NewStreakHandler(s)
	behaviours := NewBehaviourHandler(s)
	if auth.Friends == nil {
		auth.Friends = friends.New(s)
	}
	friendsH := NewFriendsHandler(s, auth.Friends)
	if auth.Wallpapers == nil {
		auth.Wallpapers = NewBingWallpapers(s)
	}
	wallpapers := &WallpaperHandler{store: s, bing: auth.Wallpapers}
	admin.wallChanged = auth.Wallpapers.Kick
	if auth.Calendar == nil {
		auth.Calendar = calendar.New(s)
	}
	calendarH := &CalendarHandler{store: s, calendar: auth.Calendar}
	wallPrefsH := &WallPrefsHandler{store: s}
	behaviourGoalsH := NewBehaviourGoalHandler(s)
	wallAI := NewWallAIHandler(s, aiSvc, auth.Calendar)
	chores.friends = auth.Friends
	pets.Ribbons = friendsH.Ribbons // last week's leaderboard winner wears a ribbon on the farm
	pets.Friends = auth.Friends     // gifts and playdates to linked families
	webhooks := NewWebhookHandler(s)
	triggers := NewTriggerHandler(s)
	tokens := NewTokenHandler(s)
	setup := NewSetupHandler(s, auth.Sessions)
	reports := NewReportsHandler(s, dispatcher, discordNotifier, aiSvc)
	reports.wallAI = wallAI
	authH := NewAuthHandler(s, auth.Sessions, dispatcher, auth.OIDC, pins)
	oidcH := auth.OIDC
	// The MCP endpoint runs each tool through this same router, so it gets
	// the REST API's validation and permissions for free.
	mcpH := mcp.NewHandler(r, "/api")

	// Serve uploaded photos
	_ = os.MkdirAll("data/uploads", 0750)
	r.Handle("/uploads/*", http.StripPrefix("/uploads/", http.FileServer(http.Dir("data/uploads"))))

	// Serve read-aloud chore audio
	r.Handle("/tts/*", ttsFileServer())

	r.Route("/api", func(r chi.Router) {
		r.Use(CheckOrigin(auth.OIDC.publicURL))

		// Public: list users (for profile selection screen)
		r.Get("/users", users.List)
		r.Get("/users/{id}", users.Get)

		// Public, read-only: per-user chores, points and streak. The wall
		// display (/ambient) shows these without anyone signing in.
		r.Get("/users/{id}/chores", users.GetChores)
		// Balance for everyone; the history's notes (behaviour names, reasons)
		// only for that person and parents.
		r.With(OptionalUserOrToken(s, auth.Sessions)).Get("/users/{id}/points", points.GetUserPoints)
		r.Get("/users/{id}/streak", streaks.GetUserStreak)
		// A kid's card on the profile screen: their rewards, and getting one
		// (it asks for their PIN itself).
		r.Get("/users/{id}/rewards", rewards.ListForProfile)
		r.Post("/users/{id}/rewards/{rewardID}/redeem", rewards.RedeemFromProfile)
		// The farm is on the wall display (no sign-in), like chores and points.
		r.Get("/pets", pets.Farm)
		r.Get("/pets/characters/{id:[a-z]+}.png", pets.CharacterPicture)
		// This household's own leaderboard, for the same reason. The one
		// with friend families' kids on it needs a sign-in (below).
		r.Get("/leaderboard/household", friendsH.HouseholdLeaderboard)
		// The wall display's style and background pictures.
		r.Get("/wallpapers", wallpapers.List)
		r.Get("/wallpapers/{id}", wallpapers.Picture)
		// This week's events on the wall display.
		r.Get("/calendar", calendarH.Wall)
		// The day's summary, word and joke or riddle on the wall display.
		// "New one" is limited per day when no parent asks.
		r.Get("/wall-ai", wallAI.Get)
		r.Post("/wall-ai/new", wallAI.NewOne)
		r.Post("/wall-ai/summary/regenerate", wallAI.RegenerateSummary)

		// Sign-in: tap a profile (PIN when set) or continue with an OIDC provider
		r.Post("/auth/login", authH.Login)
		r.Post("/auth/logout", authH.Logout)
		r.Get("/auth/providers", oidcH.Providers)
		r.Get("/auth/options", oidcH.SignInOptions)
		r.Get("/auth/oidc/{provider}/start", oidcH.Start)
		r.Get("/auth/oidc/{provider}/callback", oidcH.Callback)

		// Public: chore trigger webhook (UUID is the auth)
		r.Post("/hooks/trigger/{uuid}", triggers.FireTrigger)

		// Initial setup (only works when no users exist)
		r.Post("/setup", setup.Setup)

		// Authenticated routes (session cookie, session bearer, or API token)
		r.Group(func(r chi.Router) {
			r.Use(RequireUserOrToken(s, auth.Sessions))

			r.Get("/auth/me", authH.Me)
			// Family-wide display choices the person screens follow.
			r.Get("/display-settings", admin.DisplaySettings)
			r.Post("/auth/logout-everywhere", authH.LogoutEverywhere)
			r.Post("/auth/upload-link", authH.UploadLink)
			r.Get("/users/{id}/identities", oidcH.ListIdentities)
			r.Delete("/users/{id}/identities/{identityID}", oidcH.UnlinkIdentity)

			r.Get("/users/{id}/redemptions", rewards.ListRedemptions)

			// Any user can update their own profile preferences
			r.Put("/users/{id}/theme", users.UpdateTheme)
			r.Put("/users/{id}/avatar", users.UpdateAvatar)
			r.Put("/users/{id}/line-color", users.UpdateLineColor)
			r.Put("/users/{id}/color", users.UpdateColor)
			r.Put("/users/{id}/pin", users.SetPin)
			r.Delete("/users/{id}/pin", users.ClearPin)

			// Any user can complete/uncomplete chores
			r.Post("/schedules/{scheduleID}/complete", chores.Complete)
			r.Delete("/schedules/{scheduleID}/complete", chores.Uncomplete)
			r.Post("/upload", chores.UploadPhoto)
			r.Put("/completions/{id}/photo", chores.AttachPhoto)

			// Behaviours as a person sees them (when switched on for them),
			// and their requests for one
			r.Get("/me/behaviours", behaviours.ListMine)
			r.Get("/me/behaviours/today", behaviourGoalsH.Today)
			r.Get("/me/behaviour-requests", behaviours.ListMyRequests)
			r.Post("/me/behaviour-requests", behaviours.CreateMyRequest)
			r.Delete("/me/behaviour-requests/{id}", behaviours.CancelMyRequest)

			// The calendar on a person's own screen (when switched on for them)
			r.Get("/me/calendar", calendarH.Mine)
			r.Get("/me/wall-prefs", wallPrefsH.Mine)
			// Their coach note for today.
			r.Get("/me/coach", wallAI.Coach)

			// Anyone can add Optional, 0-point tasks to their own list
			r.Get("/me/chores", chores.ListOwn)
			r.Post("/me/chores", chores.CreateOwn)
			r.Put("/me/chores/{id}", chores.UpdateOwn)
			r.Delete("/me/chores/{id}", chores.DeleteOwn)

			// Any user can view and redeem rewards
			r.Get("/me/pet", pets.Mine)
			r.Post("/me/pet", pets.Adopt)
			r.Patch("/me/pet", pets.Update)
			r.Post("/me/pet/joy-pick", pets.JoyPick)
			r.Post("/me/pet/treats-seen", pets.TreatsSeen)

			// The weekly leaderboard and friend families' farms. Signed-in
			// only: they show other families' kids.
			r.Get("/leaderboard", friendsH.Leaderboard)
			r.Get("/friends/farms", friendsH.Farms)
			r.Get("/friends/visitors", friendsH.Visitors)

			r.Get("/rewards", rewards.List)
			r.Post("/rewards/{id}/redeem", rewards.Redeem)

			// Reward commitments — kids commit points toward a chosen reward
			// and watch progress instead of being tempted to drain spendable.
			r.Get("/users/{id}/commitments", rewards.ListCommitments)
			r.Post("/rewards/{id}/commit", rewards.Commit)
			r.Post("/commitments/{id}/contribute", rewards.Contribute)
			r.Put("/commitments/{id}/auto-contribute", rewards.SetAutoContribute)
			r.Delete("/commitments/{id}", rewards.BreakCommitment)
			r.Get("/pools/{id}", rewards.GetSharedPool)

			// Admin-only routes
			r.Group(func(r chi.Router) {
				r.Use(RequireAdmin)

				r.Post("/users", users.Create)
				r.Put("/users/{id}", users.Update)
				r.Delete("/users/{id}", users.DeleteUser)
				r.Put("/users/{id}/photo", users.SetPhoto)
				r.Delete("/users/{id}/photo", users.RemovePhoto)
				r.Put("/users/{id}/pause", users.Pause)
				r.Put("/users/{id}/unpause", users.Unpause)

				r.Get("/admin/wall-ai", wallAI.Status)
				r.Post("/admin/wall-ai/write", wallAI.WriteNow)
				r.Put("/admin/wall-ai/open-today", wallAI.OpenToday)
				r.Post("/admin/wall-ai/new", wallAI.NewOneParent)
				r.Post("/admin/wall-ai/summary/regenerate", wallAI.RegenerateSummary)

				r.Get("/admin/calendars", calendarH.List)
				r.Post("/admin/calendars", calendarH.Create)
				r.Put("/admin/calendars/{id}", calendarH.Update)
				r.Delete("/admin/calendars/{id}", calendarH.Delete)
				r.Post("/admin/calendars/refresh", calendarH.Refresh)
				r.Get("/admin/calendar-viewers", calendarH.Viewers)
				r.Put("/users/{id}/calendar", calendarH.SetViewer)
				r.Get("/admin/wall-prefs", wallPrefsH.List)
				r.Put("/users/{id}/wall-prefs", wallPrefsH.Set)
				r.Get("/admin/behaviour-goals", behaviourGoalsH.List)
				r.Put("/users/{id}/behaviour-goal", behaviourGoalsH.Set)
				r.Get("/users/{id}/bonus-status", behaviourGoalsH.BonusStatus)

				r.Get("/chores", chores.List)
				r.Post("/chores", chores.Create)
				r.Get("/chores/{id}", chores.Get)
				r.Put("/chores/{id}", chores.Update)
				r.Delete("/chores/{id}", chores.Delete)

				r.Get("/chores/{id}/schedules", chores.ListSchedules)
				r.Post("/chores/{id}/schedules", chores.CreateSchedule)
				r.Delete("/chores/{id}/schedules/{scheduleID}", chores.DeleteSchedule)
				r.Get("/schedules", chores.ListAllSchedules)

				// Holidays: weekend chores on weekdays for a while
				r.Get("/holidays", chores.ListHolidays)
				r.Post("/holidays", chores.CreateHoliday)
				r.Put("/holidays/{id}", chores.UpdateHoliday)
				r.Delete("/holidays/{id}", chores.EndHoliday)

				r.Get("/chores/possible-points", chores.PossiblePoints)
				r.Put("/schedules/{scheduleID}", chores.UpdateSchedule)
				r.Post("/schedules/{scheduleID}/excuse", chores.Excuse)

				// Chore triggers
				r.Get("/chores/{id}/triggers", triggers.ListForChore)
				r.Post("/chores/{id}/triggers", triggers.Create)
				r.Put("/triggers/{id}", triggers.Update)
				r.Delete("/triggers/{id}", triggers.Delete)

				// Settings
				r.Get("/admin/settings/{key}", admin.GetSetting)
				r.Put("/admin/settings/{key}", admin.SetSetting)

				// Approvals
				r.Get("/completions/pending", chores.ListPending)
				r.Post("/completions/{id}/approve", chores.Approve)
				r.Post("/completions/{id}/reject", chores.Reject)

				// Points management
				r.Get("/points/balances", points.GetAllBalances)
				r.Post("/points/adjust", points.Adjust)
				r.Post("/points/transactions/{id}/undo", chores.UndoPointsEntry)
				r.Get("/admin/users/{id}/decay", points.GetDecayConfig)
				r.Put("/admin/users/{id}/decay", points.SetDecayConfig)

				// Behaviours: a fixed list of good and bad behaviours with
				// point values, applied to a person in one tap
				r.Get("/behaviours", behaviours.List)
				r.Post("/behaviours", behaviours.Create)
				r.Put("/behaviours/{id}", behaviours.Update)
				r.Delete("/behaviours/{id}", behaviours.Delete)
				r.Post("/behaviours/{id}/apply", behaviours.Apply)

				r.Get("/behaviour-requests/pending", behaviours.ListPendingRequests)
				r.Post("/behaviour-requests/{id}/approve", behaviours.ApproveRequest)
				r.Post("/behaviour-requests/{id}/decline", behaviours.DeclineRequest)

				// Rewards management
				r.Get("/rewards/all", rewards.ListAll)
				r.Post("/rewards", rewards.Create)
				r.Put("/rewards/{id}", rewards.Update)
				r.Put("/rewards/{id}/assignments", rewards.SetAssignments)
				r.Delete("/rewards/{id}", rewards.Delete)
				r.Delete("/redemptions/{redemptionID}", rewards.UndoRedemption)

				// Streak rewards management
				r.Put("/admin/pets", pets.SetEnabled)
				r.Delete("/admin/pets/graves/{id}", pets.RemoveGrave)
				r.Delete("/admin/users/{id}/pet", pets.Remove)
				r.Post("/admin/users/{id}/pet/reset", pets.Reset)
				r.Delete("/admin/users/{id}/pet/picture", pets.RemovePicture)
				r.Put("/admin/users/{id}/pet/picture", pets.ApprovePicture)

				// Leaderboard and friend families
				r.Get("/admin/friends", friendsH.AdminGet)
				r.Put("/admin/friends", friendsH.AdminUpdate)
				r.Post("/admin/friends/invites", friendsH.CreateInvite)
				r.Post("/admin/friends/join", friendsH.Join)
				r.Post("/admin/friends/{id}/confirm", friendsH.ConfirmLink)
				r.Put("/admin/friends/{id}", friendsH.UpdateLink)
				r.Post("/admin/friends/{id}/sync", friendsH.SyncNow)
				r.Delete("/admin/friends/{id}", friendsH.Unlink)

				r.Get("/admin/streak-rewards", streaks.ListRewards)
				r.Post("/admin/streak-rewards", streaks.CreateReward)
				r.Delete("/admin/streak-rewards/{id}", streaks.DeleteReward)

				// Config export
				r.Get("/admin/export-config", admin.ExportConfig)

				// Reports
				r.Get("/admin/reports", reports.GetReports)

				// Webhooks management
				r.Get("/admin/webhooks", webhooks.List)
				r.Post("/admin/webhooks", webhooks.Create)
				r.Put("/admin/webhooks/{id}", webhooks.Update)
				r.Delete("/admin/webhooks/{id}", webhooks.Delete)
				r.Get("/admin/webhooks/{id}/deliveries", webhooks.ListDeliveries)

				// API token management
				r.Get("/admin/tokens", tokens.List)
				r.Post("/admin/tokens", tokens.Create)
				r.Delete("/admin/tokens/{id}", tokens.Revoke)

				// Sign-in settings
				r.Get("/admin/auth/config", oidcH.AdminConfig)
				r.Put("/admin/auth/sessions", oidcH.UpdateSessionTTLs)
				r.Put("/admin/auth/options", oidcH.UpdateSignInOptions)
				r.Post("/admin/auth/providers", oidcH.CreateProvider)
				r.Put("/admin/auth/providers/{id}", oidcH.UpdateProvider)
				r.Delete("/admin/auth/providers/{id}", oidcH.DeleteProvider)
				r.Post("/admin/auth/providers/{id}/test", oidcH.TestProvider)

				// Optional AI and read-aloud audio
				r.Get("/admin/ai/status", chores.AIStatus)
				r.Get("/admin/ai/config", aiSvc.GetConfig)
				r.Put("/admin/ai/config", aiSvc.UpdateConfig)
				r.Post("/admin/ai/test", chores.TestAIReview)
				r.Post("/admin/ai/generate-description", chores.GenerateDescription)
				r.Get("/admin/reports/ai-summary", reports.GetAISummary)
				r.Post("/admin/tts/regenerate", chores.RegenerateAllTTS)
				r.Post("/chores/{id}/tts/regenerate", chores.RegenerateChoreTTS)

				// Integration discovery: chores with triggers
				r.Get("/chores/triggerable", triggers.ListTriggerable)

				// Model Context Protocol endpoint for AI assistants (docs/mcp.md)
				r.Handle("/mcp", mcpH)
			})
		})
	})

	return r, chores, reports
}
