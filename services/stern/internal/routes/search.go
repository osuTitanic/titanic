package routes

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/internal/repositories"
	"github.com/osuTitanic/titanic/services/stern/internal/server"
	"github.com/osuTitanic/titanic/services/stern/internal/templates"
)

// Some people who like to waste their time decided to overload the search
// system by flooding the server with 150k search requests. Fun.
// Decided to make a search slot system.

var searchSlots = make(chan struct{}, 5)

func Search(ctx *server.Context) {
	query := ctx.Request.URL.Query()
	userId := new(int)
	if ctx.CurrentUser != nil {
		userId = &ctx.CurrentUser.Id
	}

	options, page := buildBeatmapsetSearchOptions(ctx, userId)
	if !acquireSearchSlot() {
		ctx.Response.Header().Set("Cache-Control", "no-store")
		ctx.Response.Header().Set("Retry-After", "1")
		RenderError(ctx, http.StatusServiceUnavailable, "Search Unavailable", "Search is busy. Please try again.")
		return
	}

	result, err := func() (*repositories.BeatmapsetSearchResult, error) {
		defer releaseSearchSlot()
		return ctx.State.Repositories.Beatmapsets.SearchPage(options, ctx.Context(), "Beatmaps")
	}()
	if errors.Is(err, context.Canceled) {
		return
	}
	if err != nil {
		ctx.Logger.Error("Failed to search beatmapsets", "options", options, "error", err)
		InternalServerError(ctx)
		return
	}

	pagination := templates.NewPagination(templates.PaginationOptions{
		Path:        "/beatmapsets",
		Query:       query,
		CurrentPage: page,
		PageSize:    result.Options.Limit,
		Total:       int(result.Total),
	})
	view := templates.BeatmapSearchView{
		DefaultView: buildDefaultView(ctx),
		Beatmapsets: result.Beatmapsets,
		SearchSort:  strconv.Itoa(int(result.Options.Sort)),
		SearchOrder: strconv.Itoa(int(result.Options.Order)),
		Pagination:  pagination,
	}
	ctx.RenderTemplate(http.StatusOK, "pages/public/search", view)
}

func buildBeatmapsetSearchOptions(ctx *server.Context, userId *int) (repositories.BeatmapsetSearchOptions, int) {
	options := repositories.BeatmapsetSearchOptions{
		QueryString: ctx.QueryValue("query"),
		Order:       constants.SearchOrderDescending,
		Category:    constants.BeatmapCategoryLeaderboard,
		Sort:        constants.BeatmapSortRanked,
		Limit:       50,
	}

	if genre, err := ctx.QueryValueEnum[constants.BeatmapGenre]("genre"); err == nil {
		options.Genre = new(genre)
	}
	if language, err := ctx.QueryValueEnum[constants.BeatmapLanguage]("language"); err == nil {
		options.Language = new(language)
	}
	if category, err := ctx.QueryValueEnum[constants.BeatmapCategory]("category"); err == nil {
		options.Category = category
	}
	if sort, err := ctx.QueryValueEnum[constants.BeatmapSort]("sort"); err == nil {
		options.Sort = sort
	}
	if order, err := ctx.QueryValueEnum[constants.SearchOrder]("order"); err == nil {
		options.Order = order
	}
	if mode, err := ctx.QueryValueEnum[constants.Mode]("mode"); err == nil {
		options.Mode = new(mode)
	}

	page := 1
	if parsed, err := ctx.QueryValueInt("page"); err == nil && parsed > 1 {
		page = parsed
	}
	options.Offset = (page - 1) * options.Limit

	options.HasVideo = ctx.QueryValue("video") != ""
	options.HasStoryboard = ctx.QueryValue("storyboard") != ""
	options.TitanicOnly = ctx.QueryValue("titanic") != ""

	if userId != nil {
		options.UserId = userId
		options.Played = ctx.QueryValue("played") != ""
		options.Unplayed = ctx.QueryValue("unplayed") != ""
		options.Cleared = ctx.QueryValue("cleared") != ""
		options.Uncleared = ctx.QueryValue("uncleared") != ""
	}
	return options, page
}

func acquireSearchSlot() bool {
	select {
	case searchSlots <- struct{}{}:
		return true
	default:
		return false
	}
}

func releaseSearchSlot() {
	<-searchSlots
}

func parseInt(value string) (int, bool) {
	if value == "" {
		return 0, false
	}
	parsed, err := strconv.Atoi(value)
	return parsed, err == nil
}
