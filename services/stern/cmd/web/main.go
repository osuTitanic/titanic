package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/osuTitanic/titanic/internal/discord"
	"github.com/osuTitanic/titanic/internal/healthchecks"
	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/stern/internal/routes"
	"github.com/osuTitanic/titanic/services/stern/internal/server"
	"github.com/osuTitanic/titanic/services/stern/internal/templates"
	"github.com/osuTitanic/titanic/services/stern/internal/wiki"
	web "github.com/osuTitanic/titanic/services/stern/web"
)

func InitializeWebRoutes(server *server.Server) {
	server.Handle("GET /a/", routes.DefaultAvatar)
	server.Handle("GET /a/{filename}", routes.Avatar)
	server.Handle("GET /mt/{filename}", routes.BeatmapThumbnail)
	server.Handle("GET /thumb/{filename}", routes.BeatmapThumbnail)
	server.Handle("GET /images/map-thumb/{filename}", routes.BeatmapThumbnail)
	server.Handle("GET /preview/{filename}", routes.BeatmapAudioPreview)
	server.Handle("GET /mp3/preview/{filename}", routes.BeatmapAudioPreview)
	server.Handle("GET /d/{filename}", routes.BeatmapDownload)
	server.Handle("GET /beatmapsets/{filename}/download", routes.BeatmapDownload)
	server.Handle("GET /ss/{id}", routes.ScreenshotRedirect)
	server.Handle("GET /ss/{id}/{checksum}", routes.Screenshot)

	server.Handle("GET /{$}", routes.Home)
	server.Handle("GET /partials/home/news", routes.HomeNewsPartial)
	server.Handle("GET /partials/home/chat", routes.HomeChatPartial)
	server.Handle("GET /partials/home/plays", routes.HomePlaysPartial)
	server.Handle("GET /partials/packs/{id}", routes.BeatmapPackInfo)
	server.Handle("GET /partials/users/{id}/general", routes.UserGeneralPartial)
	server.Handle("GET /partials/users/{id}/activity", routes.UserActivityPartial)
	server.Handle("GET /partials/users/{id}/leader", routes.UserTopPlaysPartial)
	server.Handle("GET /partials/users/{id}/scores", routes.UserScoresPartial)
	server.Handle("GET /partials/users/{id}/history", routes.UserHistoryPartial)
	server.Handle("GET /partials/users/{id}/beatmaps", routes.UserBeatmapsPartial)
	server.Handle("GET /partials/users/{id}/kudosu", routes.UserKudosuPartial)
	server.Handle("GET /partials/users/{id}/achievements", routes.UserAchievementsPartial)
	server.Handle("GET /charts/activity", routes.ActivityChart)
	server.Handle("GET /charts/beatmaps/{id}/fails", routes.BeatmapFailChart)
	server.Handle("GET /charts/beatmapsets/{id}/ratings", routes.BeatmapRatingChart)
	server.Handle("GET /account", routes.AccountOverview)
	server.Handle("GET /account/{$}", routes.AccountOverview)
	server.Handle("GET /account/login", routes.AccountLoginPage)
	server.Handle("POST /account/login", routes.AccountLogin)
	server.Handle("POST /account/logout", routes.AccountLogout)
	server.Handle("GET /account/register", routes.AccountRegisterPage)
	server.Handle("POST /account/register", routes.AccountRegister)
	server.Handle("GET /account/register/check", routes.AccountRegisterCheck)
	server.Handle("GET /account/verification", routes.AccountVerification)
	server.Handle("GET /account/verification/resend", routes.AccountVerificationResend)
	server.Handle("GET /account/reset", routes.PasswordResetPage)
	server.Handle("POST /account/reset", routes.PasswordReset)
	server.Handle("GET /account/profile", routes.AccountProfile)
	server.Handle("POST /account/profile", routes.AccountProfileUpdate)
	server.Handle("POST /account/profile/userpage", routes.AccountProfileUserpage)
	server.Handle("POST /account/profile/signature", routes.AccountProfileSignature)
	server.Handle("GET /account/profile/avatar", routes.AccountAvatarRedirect)
	server.Handle("POST /account/profile/avatar", routes.AccountAvatarUpdate)
	server.Handle("GET /account/security", routes.AccountSecurity)
	server.Handle("POST /account/security", routes.AccountSecurityUpdate)
	server.Handle("GET /account/relationships", routes.AccountFriends)
	server.Handle("GET /account/chat", routes.AccountChat)
	server.Handle("GET /download", routes.Download)
	server.Handle("GET /download/{$}", routes.Download)
	server.Handle("GET /p/doyoureallywanttoaskpeppy", routes.PeppySkillIssue)
	server.Handle("GET /p/doyoureallywanttoaskpeppy/", routes.PeppySkillIssue)
	server.Handle("GET /events", routes.Events)
	server.Handle("GET /p/changelog", routes.OsuChangelog)
	server.Handle("GET /p/{page}", routes.LegacyPageRedirect)
	server.Handle("GET /p/{page}/", routes.LegacyPageRedirect)
	server.Handle("GET /u/{query}", routes.UserProfile)
	server.Handle("GET /users/{query}", routes.UserProfileRedirect)
	server.Handle("GET /g/{id}", routes.Group)
	server.Handle("GET /wiki", routes.WikiRedirect)
	server.Handle("GET /wiki/{$}", routes.WikiRedirect)
	server.Handle("GET /wiki/{language}", routes.WikiLanguageRedirect)
	server.Handle("GET /wiki/{language}/{$}", routes.WikiHome)
	server.Handle("GET /wiki/{language}/search", routes.WikiSearchRedirect)
	server.Handle("GET /wiki/{language}/search/{$}", routes.WikiSearch)
	server.Handle("GET /wiki/{language}/{path...}", routes.WikiArticle)
	server.Handle("GET /forum", routes.ForumHome)
	server.Handle("GET /forum/{$}", routes.ForumHome)
	server.Handle("GET /forum/search", routes.ForumSearch)
	server.Handle("GET /forum/search/{$}", routes.ForumSearch)
	server.Handle("GET /forum/{id}", routes.ForumView)
	server.Handle("GET /forum/{id}/create", routes.ForumCreateTopicView)
	server.Handle("POST /forum/{id}/create", routes.ForumCreateTopicAction)
	server.Handle("GET /forum/{id}/t/{topicId}", routes.ForumTopicView)
	server.Handle("GET /forum/{id}/t/{topicId}/", routes.ForumTopicView)
	server.Handle("GET /forum/{id}/t/{topicId}/post", routes.ForumPostEditorView)
	server.Handle("GET /forum/{id}/t/{topicId}/post/", routes.ForumPostEditorView)
	server.Handle("POST /forum/{id}/t/{topicId}/post", routes.ForumPostAction)
	server.Handle("POST /forum/{id}/t/{topicId}/draft", routes.ForumDraftAction)
	server.Handle("GET /forum/{id}/t/{topicId}/p/{postId}", routes.ForumPostPermalink)
	server.Handle("GET /forum/{id}/t/{topicId}/p/{postId}/", routes.ForumPostPermalink)
	server.Handle("GET /forum/{id}/p/{postId}", routes.ForumPostRedirect)
	server.Handle("GET /forum/{id}/p/{postId}/", routes.ForumPostRedirect)
	server.Handle("GET /forum/{kind}/{rest...}", routes.ForumShortlinkRedirect)
	server.Handle("GET /forum/posting.php", routes.ForumQuickReplyRedirect)
	server.Handle("GET /forum/viewtopic.php", routes.ForumViewTopicRedirect)
	server.Handle("GET /forum/viewforum.php", routes.ForumViewForumRedirect)
	server.Handle("GET /forum/ucp.php", routes.ForumControlPanelRedirect)
	server.Handle("GET /forum/index.php", routes.ForumIndexRedirect)
	server.Handle("GET /s/{id}", routes.BeatmapsetRedirect)
	server.Handle("GET /mp/{id}", routes.Match)
	server.Handle("GET /mp/{id}/{$}", routes.Match)
	server.Handle("GET /b/{id}", routes.Beatmap)
	server.Handle("GET /scores/{id}", routes.Score)
	server.Handle("GET /scores/{id}/{$}", routes.Score)
	server.Handle("GET /scores/{id}/download", routes.ScoreReplayDownload)
	server.Handle("GET /beatmaps/{id}", routes.BeatmapRedirect)
	server.Handle("GET /beatmapsets", routes.Search)
	server.Handle("GET /beatmapsets/", routes.Search)
	server.Handle("GET /beatmapsets/packs", routes.BeatmapPacks)
	server.Handle("GET /beatmapsets/packs/{$}", routes.BeatmapPacks)
	server.Handle("GET /beatmapsets/{id}", routes.RedirectToBeatmapset)
	server.Handle("GET /beatmapsets/{setId}/discussion/", routes.RedirectToDiscussion)
	server.Handle("GET /beatmapsets/{setId}/discussion/{mapId}", routes.RedirectToDiscussion)
	server.Handle("GET /rankings/kudosu", routes.RankingsKudosu)
	server.Handle("GET /rankings/{mode}/country", routes.RankingsCountry)
	server.Handle("GET /rankings/{mode}/{rankingType}", routes.RankingsGlobal)
	server.Handle("GET /", routes.NotFound)
}

func InitializeStaticRoutes(server *server.Server) {
	css, err := web.StaticFS("/css")
	if err != nil {
		slog.Error("Failed to initialize static file system", "error", err)
		os.Exit(1)
	}
	js, err := web.StaticFS("/js")
	if err != nil {
		slog.Error("Failed to initialize static file system", "error", err)
		os.Exit(1)
	}
	images, err := web.StaticFS("/images")
	if err != nil {
		slog.Error("Failed to initialize static file system", "error", err)
		os.Exit(1)
	}
	lib, err := web.StaticFS("/lib")
	if err != nil {
		slog.Error("Failed to initialize static file system", "error", err)
		os.Exit(1)
	}
	webfonts, err := web.StaticFS("/webfonts")
	if err != nil {
		slog.Error("Failed to initialize static file system", "error", err)
		os.Exit(1)
	}
	robots, err := web.StaticFS("/robots.txt")
	if err != nil {
		slog.Error("Failed to initialize static file system", "error", err)
		os.Exit(1)
	}
	favicon, err := web.StaticFS("/favicon.ico")
	if err != nil {
		slog.Error("Failed to initialize static file system", "error", err)
		os.Exit(1)
	}

	server.HandleFileSystem("/css/", css)
	server.HandleFileSystem("/js/", js)
	server.HandleFileSystem("/images/", images)
	server.HandleFileSystem("/lib/", lib)
	server.HandleFileSystem("/webfonts/", webfonts)
	server.HandleFileSystem("/favicon.ico", favicon)
	server.HandleFileSystem("/robots.txt", robots)
}

func PanicHandler(ctx *server.Context, recovered any) {
	stack := debug.Stack()

	ctx.Logger.Error(
		"Panic!",
		"panic", recovered,
		"stack", string(stack),
		"method", ctx.Request.Method,
		"path", ctx.Request.URL.Path,
	)
	ctx.State.Officer.CallPanic(
		recovered,
		discord.Field{Name: "Service", Value: "stern"},
		discord.Field{Name: "Method", Value: ctx.Request.Method, Inline: true},
		discord.Field{Name: "Path", Value: ctx.Request.URL.Path, Inline: true},
	)

	if ctx.StatusExists() {
		// Status was already set :/
		// We can't respond with 500 anymore
		panic(http.ErrAbortHandler)
	}
	routes.InternalServerError(ctx)
}

func main() {
	// Run a healthcheck if passed as an argument, e.g. for docker
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthchecks.RunHttp(os.Args[2:]))
	}

	app, err := state.NewState(".env")
	if err != nil {
		slog.Error("Failed to initialize application", "error", err)
		os.Exit(1)
	}
	defer app.Close()

	engine, err := templates.NewEngine(app.Config, app.Users.GetUserIdCaseInsensitive)
	if err != nil {
		slog.Error("Failed to initialize templates", "error", err)
		os.Exit(1)
	}

	wikiService := wiki.NewService(app.Config, app.Repositories, slog.Default().With("component", "wiki"))
	stern := server.NewServer(app.Config.FrontendHost, app.Config.FrontendPort, "stern", app, engine, wikiService)
	stern.OnPanic(PanicHandler)
	InitializeWebRoutes(stern)
	InitializeStaticRoutes(stern)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := stern.Serve(ctx); err != nil {
		slog.Error("HTTP server stopped unexpectedly", "error", err)
	}
}
