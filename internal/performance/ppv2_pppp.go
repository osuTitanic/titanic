//go:build pppp

package performance

import (
	"context"
	"encoding/gob"
	"fmt"
	"io"
	"math"

	pppp "github.com/7mochi/pppp/go"
	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/internal/resources"
	"github.com/osuTitanic/titanic/internal/schemas"
)

type PPv2ServicePPPP struct {
	provider resources.BeatmapResourceProvider
	cache    PPv2CacheLayer
}

func NewPPv2Service(provider resources.BeatmapResourceProvider) IPPv2Service {
	return &PPv2ServicePPPP{provider: provider}
}

func (service *PPv2ServicePPPP) Available() bool {
	return true
}

func (service *PPv2ServicePPPP) SetCacheLayer(cache PPv2CacheLayer) {
	service.cache = cache
}

func (service *PPv2ServicePPPP) CalculatePerformance(score *schemas.Score) (float64, error) {
	if score == nil {
		return 0, nil
	}
	if score.Relaxing() {
		return 0, nil
	}
	adjustedMods := score.Mods

	// NoVideo has the same value as TouchDevice, so in return, pp systems
	// might interpret NoVideo as being TouchDevice which we don't want.
	if adjustedMods.Has(constants.NoVideo) && score.ClientVersion < 20140000 {
		adjustedMods &^= constants.NoVideo
	}
	// We have our own server-side algorithm to determine if a score was using a touchscreen.
	if score.Touchscreen {
		adjustedMods |= constants.TouchDevice
	}
	adjustedMods = adjustedMods.Normalize()

	beatmap, err := service.LoadBeatmap(score.BeatmapId)
	if err != nil {
		return 0, err
	}
	defer beatmap.Close()

	mods, err := pppp.NewModsFromLegacy(uint32(adjustedMods), pppp.RulesetID(score.Mode))
	if err != nil {
		return 0, fmt.Errorf("create mods for beatmap %d: %w", score.BeatmapId, err)
	}
	defer mods.Close()

	ruleset := pppp.RulesetID(score.Mode)

	// Attempt to resolve difficulty attributes from cache layer, if we have set one
	difficulty, err := service.FromCacheOrCompute(PPv2CacheKey{
		BeatmapId: score.BeatmapId,
		Mode:      score.Mode,
		Mods:      adjustedMods,
	}, func() (pppp.DifficultyAttributes, error) {
		difficulty := pppp.Difficulty{Mods: mods, Ruleset: &ruleset, Classic: true}
		attributes, err := difficulty.Calculate(beatmap)
		if err != nil {
			return nil, fmt.Errorf("calculate difficulty for beatmap %d: %w", score.BeatmapId, err)
		}
		return attributes, nil
	})
	if err != nil {
		return 0, err
	}

	calculator := newPPPPPerformance(score)
	calculator.Mods = mods
	attributes, err := calculator.Calculate(beatmap, difficulty)
	if err != nil {
		return 0, fmt.Errorf("calculate performance for beatmap %d: %w", score.BeatmapId, err)
	}

	var total float64
	switch value := attributes.(type) {
	case *pppp.OsuPerformanceAttributes:
		total = value.Total
	case *pppp.TaikoPerformanceAttributes:
		total = value.Total
	case *pppp.CatchPerformanceAttributes:
		total = value.Total
	case *pppp.ManiaPerformanceAttributes:
		total = value.Total
	default:
		return 0, fmt.Errorf("unexpected performance attributes %T", attributes)
	}
	if !isFinite(total) {
		return 0, nil
	}
	return total, nil
}

func (service *PPv2ServicePPPP) CalculateDifficulty(beatmapId int, mode constants.Mode, mods constants.Mods) (*DifficultyAttributes, error) {
	beatmap, err := service.LoadBeatmap(beatmapId)
	if err != nil {
		return nil, err
	}
	defer beatmap.Close()

	adjustedMods := mods.Normalize()
	ruleset := pppp.RulesetID(mode)

	// Attempt to resolve difficulty attributes from cache layer, if we have set one
	attributes, err := service.FromCacheOrCompute(PPv2CacheKey{
		BeatmapId: beatmapId,
		Mode:      mode,
		Mods:      adjustedMods,
	}, func() (pppp.DifficultyAttributes, error) {
		ppppMods, err := pppp.NewModsFromLegacy(uint32(adjustedMods), ruleset)
		if err != nil {
			return nil, fmt.Errorf("create mods for beatmap %d: %w", beatmapId, err)
		}
		defer ppppMods.Close()

		difficulty := pppp.Difficulty{Mods: ppppMods, Ruleset: &ruleset, Classic: true}
		attributes, err := difficulty.Calculate(beatmap)
		if err != nil {
			return nil, fmt.Errorf("calculate difficulty for beatmap %d: %w", beatmapId, err)
		}
		return attributes, nil
	})
	if err != nil {
		return nil, err
	}

	return newPPPPDifficultyAttributes(attributes, beatmap.Mode()), nil
}

func (service *PPv2ServicePPPP) CalculateDifficultyFromBytes(data []byte, mode constants.Mode, mods constants.Mods) (*DifficultyAttributes, error) {
	beatmap, err := pppp.NewBeatmapFromBytes(data, pppp.ClientStable)
	if err != nil {
		return nil, fmt.Errorf("parse submitted beatmap: %w", err)
	}
	defer beatmap.Close()

	ruleset := pppp.RulesetID(mode)
	ppppMods, err := pppp.NewModsFromLegacy(uint32(mods.Normalize()), ruleset)
	if err != nil {
		return nil, fmt.Errorf("create mods for submitted beatmap: %w", err)
	}
	defer ppppMods.Close()

	difficulty := pppp.Difficulty{Mods: ppppMods, Ruleset: &ruleset, Classic: true}
	attributes, err := difficulty.Calculate(beatmap)
	if err != nil {
		return nil, fmt.Errorf("calculate submitted beatmap difficulty: %w", err)
	}
	return newPPPPDifficultyAttributes(attributes, beatmap.Mode()), nil
}

func (service *PPv2ServicePPPP) FromCacheOrCompute(key PPv2CacheKey, calculator func() (pppp.DifficultyAttributes, error)) (pppp.DifficultyAttributes, error) {
	if service.cache == nil {
		// No caching layer added for this service
		return calculator()
	}

	if cached, ok := service.cache.FromCache(key); ok {
		if attributes, ok := cached.(pppp.DifficultyAttributes); ok && attributes != nil {
			// Difficulty attributes were cached
			return attributes, nil
		}
	}

	attributes, err := calculator()
	if err != nil {
		return nil, err
	}

	service.cache.ToCache(key, attributes)
	return attributes, nil
}

func (service *PPv2ServicePPPP) LoadBeatmap(beatmapId int) (*pppp.Beatmap, error) {
	if service == nil || service.provider == nil {
		return nil, fmt.Errorf("load beatmap %d: beatmap resource provider is nil", beatmapId)
	}

	stream, err := service.provider.Osu(context.Background(), beatmapId)
	if err != nil {
		return nil, fmt.Errorf("load beatmap %d: %w", beatmapId, err)
	}
	if stream == nil {
		return nil, fmt.Errorf("load beatmap %d: resource provider returned a nil stream", beatmapId)
	}
	defer stream.Close()

	data, err := io.ReadAll(stream)
	if err != nil {
		return nil, fmt.Errorf("read beatmap %d: %w", beatmapId, err)
	}
	beatmap, err := pppp.NewBeatmapFromBytes(data, pppp.ClientStable)
	if err != nil {
		return nil, fmt.Errorf("parse beatmap %d: %w", beatmapId, err)
	}
	return beatmap, nil
}

func newPPPPPerformance(score *schemas.Score) pppp.Performance {
	statistics := map[pppp.HitResult]int32{
		pppp.HitResultMiss:  ppppInt(score.CountMiss),
		pppp.HitResultGreat: ppppInt(score.Count300),
	}

	switch score.Mode {
	case constants.ModeCatch:
		statistics[pppp.HitResultLargeTickHit] = ppppInt(score.Count100)
		statistics[pppp.HitResultSmallTickHit] = ppppInt(score.Count50)
		statistics[pppp.HitResultSmallTickMiss] = ppppInt(score.CountKatu)
	case constants.ModeMania:
		statistics[pppp.HitResultPerfect] = ppppInt(score.CountGeki)
		statistics[pppp.HitResultGood] = ppppInt(score.CountKatu)
		statistics[pppp.HitResultOk] = ppppInt(score.Count100)
		statistics[pppp.HitResultMeh] = ppppInt(score.Count50)
	default:
		statistics[pppp.HitResultOk] = ppppInt(score.Count100)
		statistics[pppp.HitResultMeh] = ppppInt(score.Count50)
	}

	return pppp.Performance{
		Classic:          true,
		MaxCombo:         ppppInt(score.MaxCombo),
		Accuracy:         score.ComputeAccuracy(),
		Statistics:       statistics,
		LegacyTotalScore: new(score.TotalScore),
	}
}

func newPPPPDifficultyAttributes(attributes pppp.DifficultyAttributes, beatmapMode pppp.RulesetID) *DifficultyAttributes {
	result := &DifficultyAttributes{
		Mode:      constants.Mode(attributes.Ruleset()),
		IsConvert: attributes.Ruleset() != beatmapMode,
	}
	var base pppp.BaseDifficultyAttributes

	switch value := attributes.(type) {
	case *pppp.OsuDifficultyAttributes:
		base = value.BaseDifficultyAttributes
		result.Aim = value.AimDifficulty
		result.Speed = value.SpeedDifficulty
		result.Reading = value.ReadingDifficulty
		result.Flashlight = value.FlashlightDifficulty
	case *pppp.TaikoDifficultyAttributes:
		base = value.BaseDifficultyAttributes
		result.Stamina = value.StaminaDifficulty
		result.Rhythm = value.RhythmDifficulty
		result.Color = value.ColourDifficulty
		result.Reading = value.ReadingDifficulty
	case *pppp.CatchDifficultyAttributes:
		base = value.BaseDifficultyAttributes
	case *pppp.ManiaDifficultyAttributes:
		base = value.BaseDifficultyAttributes
	}

	result.StarRating = base.StarRating
	result.MaxCombo = uint32(max(0, base.MaxCombo))
	return result
}

func ppppInt(value int) int32 {
	return int32(max(0, min(value, math.MaxInt32)))
}

func init() {
	// Register structs in gob for cache layer
	gob.Register(&pppp.OsuDifficultyAttributes{})
	gob.Register(&pppp.TaikoDifficultyAttributes{})
	gob.Register(&pppp.CatchDifficultyAttributes{})
	gob.Register(&pppp.ManiaDifficultyAttributes{})
}
