package osu

import (
	"slices"
	"time"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/internal/repositories"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

// TODO: Change friend-only DMs

const (
	beatmapInfoMaxItems  = 4500
	beatmapInfoChunkSize = 100
)

func handlePong(_ *server.Context, client *OsuClient, _ any) error {
	client.LastPong = time.Now()
	return nil
}

func handleExit(_ *server.Context, client *OsuClient, updating bool) error {
	if updating {
		client.Close("Updating")
	} else {
		client.Close("Exited")
	}
	return nil
}

func handleErrorReport(_ *server.Context, client *OsuClient, report string) error {
	client.Logger.Warn("Error report", "report", report)
	return nil
}

func handleFriendOnlyDMsToggle(ctx *server.Context, client *OsuClient, enabled bool) error {
	client.Logger.Info("Toggled friend-only DMs", "enabled", enabled)
	client.Info.FriendOnlyDMs = &enabled
	// TODO: Update state in DB
	return nil
}

func handleBeatmapInfo(ctx *server.Context, client *OsuClient, request models.BeatmapInfoRequest) error {
	totalMaps := request.FilenameCount() + request.IdCount()
	if totalMaps <= 0 {
		return nil
	}

	client.Logger.Info(
		"Got beatmap info request",
		"filenames", request.FilenameCount(),
		"ids", request.IdCount(),
	)

	filenames := make([]string, min(request.FilenameCount(), beatmapInfoMaxItems))
	ids := make([]int, min(request.IdCount(), beatmapInfoMaxItems))

	for i := range filenames {
		filenames[i] = request.Filename(i)
	}
	for i := range ids {
		ids[i] = int(request.Id(i))
	}

	var reply []chio.BeatmapInfo

	userId := int(client.Id())
	offset := 0

	/* Filenames */

	for chunk := range slices.Chunk(filenames, beatmapInfoChunkSize) {
		results, err := ctx.State.Beatmaps.FetchInfoByFilenamesOrIds(userId, chunk, nil)
		if err != nil {
			return err
		}

		// Filenames will be returned in a random order
		// Collect them in a map so we can return the sorted result
		byFilename := make(map[string]repositories.BeatmapInfoResult, len(results))
		for _, result := range results {
			byFilename[result.Filename] = result
		}

		for i, filename := range chunk {
			result, ok := byFilename[filename]
			if !ok {
				continue
			}
			// The client will identify the beatmaps by their index
			// in the "beatmapInfoSendList" array for the filenames
			reply = append(reply, toBeatmapInfo(int16(offset+i), result))
		}

		offset += len(chunk)
	}

	/* IDs */

	for chunk := range slices.Chunk(ids, beatmapInfoChunkSize) {
		results, err := ctx.State.Beatmaps.FetchInfoByFilenamesOrIds(userId, nil, chunk)
		if err != nil {
			return err
		}

		for _, result := range results {
			// For the ids, the client doesn't require the index
			// and we can just set it to -1, so that it will lookup
			// the beatmap by its id
			reply = append(reply, toBeatmapInfo(-1, result))
		}
	}

	client.Logger.Info("Sending beatmap info reply", "count", len(reply))
	return client.io.WriteBeatmapInfoReply(client.adapter, chio.NewBeatmapInfoReply(reply...))
}

func init() {
	RegisterHandler(chio.OsuPong, handlePong)
	RegisterHandler(chio.OsuExit, handleExit)
	RegisterHandler(chio.OsuErrorReport, handleErrorReport)
	RegisterHandler(chio.OsuChangeFriendOnlyDMs, handleFriendOnlyDMsToggle)
	RegisterHandler(chio.OsuBeatmapInfoRequest, handleBeatmapInfo)
}

// Helper methods for beatmap info

func toBeatmapRank(grade constants.Grade) int8 {
	if !grade.Valid() {
		return chio.OsuRankN
	}
	return grade.Value()
}

func toBeatmapInfo(index int16, result repositories.BeatmapInfoResult) chio.BeatmapInfo {
	var threadId int32
	if result.TopicId != nil {
		threadId = int32(*result.TopicId)
	}

	return chio.NewBeatmapInfo(
		index,
		int32(result.Id),
		int32(result.SetId),
		threadId,
		toRankedStatus(result.Status),
		toBeatmapRank(result.GradeOsu),
		toBeatmapRank(result.GradeTaiko),
		toBeatmapRank(result.GradeCatch),
		toBeatmapRank(result.GradeMania),
		result.Checksum,
	)
}

func toRankedStatus(status constants.BeatmapStatus) int8 {
	switch status {
	case constants.BeatmapStatusGraveyard, constants.BeatmapStatusWIP, constants.BeatmapStatusPending:
		return chio.RankedStatusPending
	case constants.BeatmapStatusRanked:
		return chio.RankedStatusRanked
	case constants.BeatmapStatusApproved:
		return chio.RankedStatusApproved
	case constants.BeatmapStatusQualified:
		return chio.RankedStatusQualified
	case constants.BeatmapStatusLoved:
		return chio.RankedStatusLoved
	default:
		return chio.RankedStatusNotSubmitted
	}
}
